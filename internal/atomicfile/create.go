package atomicfile

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Create writes data to path, which must not exist, without a reader ever
// seeing it half written: stage it beside the destination, then publish with
// Move, including its fallback on filesystems without exclusive publication. An existing path is
// fs.ErrExist. A Truth file is read back and compared before it is named.
// Missing parent directories are created with dirMode; zero requires them.
func Create(path string, data []byte, dirMode fs.FileMode, options Options) error {
	return create(path, data, dirMode, options, Move)
}

func create(path string, data []byte, dirMode fs.FileMode, options Options, publish func(string, string) error) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%s: %w", path, fs.ErrExist)
	}
	dir := filepath.Dir(path)
	if dirMode != 0 {
		if err := os.MkdirAll(dir, dirMode); err != nil {
			return err
		}
	}
	return WithStaged(dir, data, options.named(path), func(staged string) error {
		if options.Durability == Truth {
			back, err := os.ReadFile(staged)
			if err != nil {
				return err
			}
			same := bytes.Equal(back, data)
			clear(back)
			if !same {
				return fmt.Errorf("%s read back differently from what was written", path)
			}
		}
		if err := publish(staged, path); err != nil && !errors.Is(err, ErrSourceLeft) {
			return err
		}
		return options.Published(dir)
	})
}

// ModeOf is the permission bits of path, or fallback where it does not exist:
// a file replaced in place keeps the mode it had.
func ModeOf(path string, fallback fs.FileMode) fs.FileMode {
	if info, err := os.Stat(path); err == nil {
		return info.Mode().Perm()
	}
	return fallback
}

// named gives options the usual hidden staging pattern for path when it has
// none: .<name>.*.dgs-part beside it.
func (o Options) named(path string) Options {
	if o.Pattern == "" {
		o.Pattern = "." + filepath.Base(path) + ".*.dgs-part"
	}
	return o
}
