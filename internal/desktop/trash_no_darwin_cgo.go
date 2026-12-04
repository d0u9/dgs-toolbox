//go:build !darwin || !cgo

package desktop

import "errors"

func trashMac(string) (string, error) {
	return "", errors.New("the macOS system Trash requires a cgo build")
}
