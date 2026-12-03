// Package publish writes a file that must not already exist, without a reader
// ever seeing it half written: through a temporary file in the same directory,
// synced, read back and compared, then linked to its name.
package publish

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"dgs-toolbox/internal/atomicfile"
)

// ErrExists is returned for a path that already exists.
var ErrExists = errors.New("already exists")

// Create writes data to path with perm, creating missing parent directories
// with dirPerm. It refuses a path that exists, even one appearing while it
// writes.
func Create(path string, data []byte, perm, dirPerm fs.FileMode) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%s %w", path, ErrExists)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return err
	}
	options := atomicfile.Options{
		Pattern: "." + filepath.Base(path) + ".*.dgs-part", Mode: perm, ModeAt: atomicfile.BeforeWrite, SyncFile: true,
	}
	return atomicfile.WithStaged(dir, data, options, func(tempPath string) error {
		back, err := os.ReadFile(tempPath)
		if err != nil {
			return err
		}
		same := sha256.Sum256(back) == sha256.Sum256(data) && bytes.Equal(back, data)
		clear(back)
		if !same {
			return fmt.Errorf("%s read back differently from what was written", path)
		}
		if err := atomicfile.LinkExclusive(tempPath, path); err != nil {
			if errors.Is(err, fs.ErrExist) {
				return fmt.Errorf("%s %w", path, ErrExists)
			}
			return err
		}
		_ = atomicfile.SyncDirectory(dir)
		return nil
	})
}

// Replace writes data over path, which may exist, keeping its mode when it
// does and using perm when it does not. It is for a file edited in place, such
// as a configuration file gaining a line.
func Replace(path string, data []byte, perm fs.FileMode) error {
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	return atomicfile.Write(path, data, atomicfile.Options{
		Pattern: "." + filepath.Base(path) + ".*.dgs-part", Mode: perm, ModeAt: atomicfile.BeforeWrite, SyncFile: true,
	})
}
