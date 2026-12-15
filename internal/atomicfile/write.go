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

// Options say how a staged file is created.
type Options struct {
	// Pattern names the temporary file, as for os.CreateTemp. Write and
	// Create default it to .<name>.*.dgs-part beside the file.
	Pattern string
	// Mode is the published file's permissions. Zero keeps the private 0600
	// os.CreateTemp gives.
	Mode fs.FileMode
	// Umask filters Mode through the process umask, as for a file created
	// directly; otherwise Mode is set exactly.
	Umask bool
	// Durability is what survives a crash once the write has returned.
	Durability Durability
}

// Durability is what a write promises across a crash or power loss.
type Durability uint8

const (
	// Cache promises only that a reader sees the old bytes or the new ones.
	// A crash may lose the write; the reader rebuilds what it caches.
	Cache Durability = iota
	// Truth is for a file nothing can rebuild: an original, a sidecar, a
	// state file. Its bytes are flushed before it is published, and its
	// directory after, so a returned write survives a power loss.
	Truth
)

// Published flushes dir after a file was published in it, for Truth.
func (o Options) Published(dir string) error {
	if o.Durability != Truth {
		return nil
	}
	if err := SyncDirectory(dir); err != nil {
		return publicationError{err}
	}
	return nil
}

// WasPublished reports a write that reached its final name before its
// directory flush returned an error.
func WasPublished(err error) bool {
	var published publicationError
	return errors.As(err, &published)
}

type publicationError struct{ error }

func (e publicationError) Unwrap() error { return e.error }

type stagedFile interface {
	io.WriteCloser
	Name() string
	Chmod(fs.FileMode) error
	Sync() error
}

// openStageFile also lets tests inject errors on the staged write or close.
var openStageFile = createTemporary

func createTemporary(dir string, options Options) (stagedFile, error) {
	if options.Umask && options.Mode == 0 {
		return nil, errors.New("atomicfile: Umask needs a Mode to filter")
	}
	if !options.Umask {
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
	return name, nil
}

func write(file stagedFile, data []byte, options Options) error {
	_, err := file.Write(data)
	if err == nil && options.Mode != 0 && !options.Umask {
		err = file.Chmod(options.Mode)
	}
	if err == nil && options.Durability == Truth {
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

// Write stages bytes beside path and then atomically replaces its name, as
// durably as options say.
func Write(path string, data []byte, options Options) error {
	return WithStaged(filepath.Dir(path), data, options.named(path), func(staged string) error {
		if err := Replace(staged, path); err != nil {
			return err
		}
		return options.Published(filepath.Dir(path))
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
	return SyncOpenDirectory(directory)
}

// SyncOpenDirectory flushes a pinned directory without resolving its path again.
func SyncOpenDirectory(directory *os.File) error {
	if err := directory.Sync(); err != nil && !errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.ENOTSUP) {
		return err
	}
	return nil
}
