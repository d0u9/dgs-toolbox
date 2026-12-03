//go:build linux

package atomicfile

import (
	"os"

	"golang.org/x/sys/unix"
)

// RenameExclusive moves a file without replacing an existing destination.
func RenameExclusive(from, to string) error {
	if err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE); err != nil {
		return &os.LinkError{Op: "renameat2", Old: from, New: to, Err: err}
	}
	return nil
}
