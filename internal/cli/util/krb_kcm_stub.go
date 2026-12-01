//go:build !linux || !cgo || !kcm

package util

import "fmt"

func ExportKCMCache(string) (string, func(), error) {
	return "", nil, fmt.Errorf("KCM support requires Linux, cgo and a build with -tags kcm")
}
