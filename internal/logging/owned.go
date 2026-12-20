package logging

import (
	"bytes"
	"dgs-toolbox/internal/atomicfile"
	"errors"
	"io/fs"
	"os"
)

const logMarker = "{\"level\":\"INFO\",\"msg\":\"DGS diagnostic log\",\"dgs_log\":1}\n"

var errUnowned = errors.New("log file has no dgs ownership marker")
var errUnsafeFile = errors.New("log file is not a private regular file owned by the current user")

// openOwned never modifies an existing file before validating ownership.
func openOwned(path, marker string, create bool) (*os.File, bool, error) {
	file, err := openPrivate(path, false)
	if errors.Is(err, fs.ErrNotExist) && create {
		file, err = openPrivate(path, true)
		if err == nil {
			if _, err = file.WriteString(marker); err != nil {
				return nil, false, errors.Join(err, file.Close())
			}
			return file, true, nil
		}
		if errors.Is(err, fs.ErrExist) {
			file, err = openPrivate(path, false)
		}
	}
	if err != nil {
		return nil, false, err
	}
	prefix := make([]byte, len(marker))
	if _, err := file.ReadAt(prefix, 0); err != nil || !bytes.Equal(prefix, []byte(marker)) {
		return nil, false, errors.Join(errUnowned, file.Close())
	}
	return file, false, nil
}

func checkIdentity(path string, file *os.File) error {
	actual, err := file.Stat()
	if err != nil {
		return err
	}
	current, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !current.Mode().IsRegular() || !os.SameFile(actual, current) {
		return errUnsafeFile
	}
	return nil
}

func rotateOwned(path string, current *os.File) error {
	if err := checkIdentity(path, current); err != nil {
		return err
	}
	previous, _, err := openOwned(path+".1", logMarker, false)
	if errors.Is(err, fs.ErrNotExist) {
		return atomicfile.MoveExclusive(path, path+".1")
	}
	if err != nil {
		return err
	}
	if err := checkIdentity(path+".1", previous); err != nil {
		return errors.Join(err, previous.Close())
	}
	if err := previous.Close(); err != nil {
		return err
	}
	return atomicfile.Replace(path, path+".1")
}
