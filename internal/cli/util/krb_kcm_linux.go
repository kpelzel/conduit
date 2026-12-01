//go:build linux && cgo && kcm

package util

/*
#cgo LDFLAGS: -lkrb5
#include <krb5.h>
#include <stdlib.h>

static krb5_error_code conduit_copy_cache(const char *source, const char *destination) {
    krb5_context ctx = NULL;
    krb5_ccache src = NULL, dst = NULL;
    krb5_principal principal = NULL;
    krb5_error_code err = krb5_init_context(&ctx);
    if (err != 0) return err;

    err = krb5_cc_resolve(ctx, source, &src);
    if (err != 0) goto done;
    err = krb5_cc_get_principal(ctx, src, &principal);
    if (err != 0) goto done;
    err = krb5_cc_resolve(ctx, destination, &dst);
    if (err != 0) goto done;
    err = krb5_cc_initialize(ctx, dst, principal);
    if (err != 0) goto done;
    err = krb5_cc_copy_creds(ctx, src, dst);

done:
    if (principal != NULL) krb5_free_principal(ctx, principal);
    if (dst != NULL) krb5_cc_close(ctx, dst);
    if (src != NULL) krb5_cc_close(ctx, src);
    krb5_free_context(ctx);
    return err;
}
*/
import "C"

import (
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/unix"
)

// ExportKCMCache copies the selected KCM cache into a short-lived private
// FILE cache on tmpfs. The caller must call cleanup before returning.
func ExportKCMCache(source string) (path string, cleanup func(), err error) {
	// Do not persist Kerberos tickets to a filesystem that may be on disk.
	var fs unix.Statfs_t
	if err := unix.Statfs("/dev/shm", &fs); err != nil {
		return "", nil, fmt.Errorf("cannot inspect /dev/shm: %w", err)
	}
	if int64(fs.Type) != int64(unix.TMPFS_MAGIC) {
		return "", nil, fmt.Errorf("/dev/shm is not tmpfs; refusing to export Kerberos tickets")
	}

	dir, err := os.MkdirTemp("/dev/shm", "conduit-kcm-") // 0700
	if err != nil {
		return "", nil, err
	}
	remove := func() { _ = os.RemoveAll(dir) }
	path = filepath.Join(dir, "ccache")

	// Create it exclusively with mode 0600 before passing it to libkrb5.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		remove()
		return "", nil, err
	}
	if err := file.Close(); err != nil {
		remove()
		return "", nil, err
	}

	from := C.CString(source)
	to := C.CString("FILE:" + path)
	defer C.free(unsafe.Pointer(from))
	defer C.free(unsafe.Pointer(to))

	if rc := C.conduit_copy_cache(from, to); rc != 0 {
		remove()
		return "", nil, fmt.Errorf("libkrb5 cache copy failed (code %d)", int(rc))
	}
	return path, remove, nil
}
