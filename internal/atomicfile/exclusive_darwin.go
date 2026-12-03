//go:build darwin

package atomicfile

import (
	"os"

	"golang.org/x/sys/unix"
)

// RenameExclusive moves a file without replacing an existing destination.
func RenameExclusive(from, to string) error {
	if err := unix.RenamexNp(from, to, unix.RENAME_EXCL); err != nil {
		return &os.LinkError{Op: "renamex_np", Old: from, New: to, Err: err}
	}
	return nil
}
