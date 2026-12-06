//go:build !unix

package blockstore

import "errors"

func diskSpace(string) (availBytes, totalBytes int64, err error) {
	return 0, 0, errors.New("disk space lookup unsupported on this platform")
}
