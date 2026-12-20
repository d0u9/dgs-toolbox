//go:build darwin || linux

package logging

import (
	"errors"
	"golang.org/x/sys/unix"
	"os"
)

func openPrivate(path string, create bool) (*os.File, error) {
	flags := unix.O_RDWR | unix.O_APPEND | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NONBLOCK
	if create {
		flags |= unix.O_CREAT | unix.O_EXCL
	}
	fd, err := unix.Open(path, flags, 0o600)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), path)
	if create {
		if err := file.Chmod(0o600); err != nil {
			return nil, errors.Join(err, file.Close())
		}
	}
	if err := verifyPrivate(file); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}

func verifyPrivate(file *os.File) error {
	var stat unix.Stat_t
	if err := unix.Fstat(int(file.Fd()), &stat); err != nil {
		return err
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Mode&0o777 != 0o600 || stat.Nlink != 1 || stat.Uid != uint32(os.Geteuid()) {
		return errUnsafeFile
	}
	return nil
}
