//go:build darwin && cgo

package desktop

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Foundation
#include <stdlib.h>
char *dgs_trash(const char *path, char **failure);
*/
import "C"

import (
	"errors"
	"os"
	"path/filepath"
	"unsafe"
)

func trashMac(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(absolute); err != nil {
		return "", err
	}
	source := C.CString(absolute)
	defer C.free(unsafe.Pointer(source))
	var failure *C.char
	destination := C.dgs_trash(source, &failure)
	if destination == nil {
		defer C.free(unsafe.Pointer(failure))
		return "", errors.New(C.GoString(failure))
	}
	defer C.free(unsafe.Pointer(destination))
	return C.GoString(destination), nil
}
