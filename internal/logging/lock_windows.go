package logging

import (
	"golang.org/x/sys/windows"
	"os"
)

// Lock an unused byte well beyond the marker so opening and checking the
// lock file remains possible while a writer owns the lock.
func lockFile(file *os.File) error {
	position := windows.Overlapped{Offset: 0xffffffff}
	return windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &position)
}
func unlockFile(file *os.File) error {
	position := windows.Overlapped{Offset: 0xffffffff}
	return windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, &position)
}
