// Package atomicfile stages bytes and publishes file names in one filesystem.
package atomicfile

import (
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// ModeTiming selects when to set permissions on the temporary file. The zero
// value keeps the private mode used by CreateTemp.
type ModeTiming uint8

const (
	BeforeWrite ModeTiming = iota + 1
	AfterWrite
	AfterClose
	// AtCreate applies the process umask to the requested mode.
	AtCreate
)

type Options struct {
	Pattern  string
	Mode     fs.FileMode
	ModeAt   ModeTiming
	SyncFile bool
}

type stagedFile interface {
	io.WriteCloser
	Name() string
	Chmod(fs.FileMode) error
	Sync() error
}

// openStageFile also lets tests inject errors on the staged write or close.
var openStageFile = createTemporary

func createTemporary(dir string, options Options) (stagedFile, error) {
	if options.ModeAt != AtCreate {
		return os.CreateTemp(dir, options.Pattern)
	}
	if dir == "" {
		dir = os.TempDir()
	}
	pattern := options.Pattern
	if pattern != "" && filepath.Base(pattern) != pattern {
		return nil, &os.PathError{Op: "createtemp", Path: pattern, Err: os.ErrInvalid}
	}
	random := rand.Text()
	name := pattern + random
	if star := strings.LastIndexByte(pattern, '*'); star >= 0 {
		name = pattern[:star] + random + pattern[star+1:]
	}
	return os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, options.Mode)
}

// Stage writes and closes a new temporary file. On success the caller owns
// its name. On failure the temporary name is removed if it was created.
func Stage(dir string, data []byte, options Options) (string, error) {
	file, err := openStageFile(dir, options)
	if err != nil {
		return "", err
	}
	name := file.Name()
	if err := write(file, data, options); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	if options.ModeAt == AfterClose {
		if err := os.Chmod(name, options.Mode); err != nil {
			_ = os.Remove(name)
			return "", err
		}
	}
	return name, nil
}

func write(file stagedFile, data []byte, options Options) error {
	var err error
	if options.ModeAt == BeforeWrite {
		err = file.Chmod(options.Mode)
	}
	if err == nil {
		_, err = file.Write(data)
	}
	if err == nil && options.ModeAt == AfterWrite {
		err = file.Chmod(options.Mode)
	}
	if err == nil && options.SyncFile {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

// WithStaged keeps a closed temporary file for use, then removes its name if
// use did not consume it.
func WithStaged(dir string, data []byte, options Options, use func(string) error) error {
	name, err := Stage(dir, data, options)
	if err != nil {
		return err
	}
	defer os.Remove(name)
	return use(name)
}

// Write stages bytes beside path and then atomically replaces its name.
func Write(path string, data []byte, options Options) error {
	return WithStaged(filepath.Dir(path), data, options, func(staged string) error {
		return Replace(staged, path)
	})
}

// Replace publishes a staged file by renaming it over path if it exists.
func Replace(staged, path string) error { return os.Rename(staged, path) }

// LinkExclusive publishes another name for a staged file, refusing an existing
// path. The caller still owns the staged name.
func LinkExclusive(staged, path string) error { return os.Link(staged, path) }

// ErrNoExclusiveRename reports that native exclusive rename is unavailable.
var ErrNoExclusiveRename = errors.New("exclusive rename is not available on this platform")

// SyncDirectory flushes a directory entry. A filesystem that does not support
// this operation may return EINVAL or ENOTSUP.
func SyncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	if err := directory.Sync(); err != nil && !errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.ENOTSUP) {
		return err
	}
	return nil
}
