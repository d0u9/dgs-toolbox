//go:build darwin || linux

package logging

import (
	"errors"
	"golang.org/x/sys/unix"
	"os"
)

func lockFile(file *os.File) error   { return flock(file, unix.LOCK_EX) }
func unlockFile(file *os.File) error { return flock(file, unix.LOCK_UN) }
func flock(file *os.File, operation int) error {
	for {
		err := unix.Flock(int(file.Fd()), operation)
		if !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}
