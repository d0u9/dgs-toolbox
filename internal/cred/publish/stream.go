// Package publish writes a large file that must not already exist, streamed
// through a synced temporary file and read back before it is named.
package publish

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"dgs-toolbox/internal/atomicfile"
	"dgs-toolbox/internal/verifiedcopy"
)

// Stream creates path without replacement using bounded-memory readback.
// write must finish successfully before verify is called on the synced part.
// verify may perform additional checks before publication; nil skips it.
// Only the temporary inode created by this operation is cleaned up.
func Stream(ctx context.Context, path string, perm, dirPerm fs.FileMode, write func(io.Writer) error, verify func(string) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%s: %w", path, fs.ErrExist)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return err
	}
	files := partFiles{os.OpenFile, os.Open, os.Lstat, os.Remove}
	return stream(ctx, files, path, perm, write, verify, func(part string) error {
		if err := verifiedcopy.Publish(part, path); err != nil {
			if errors.Is(err, fs.ErrExist) {
				return fmt.Errorf("%s: %w", path, fs.ErrExist)
			}
			return err
		}
		return atomicfile.SyncDirectory(dir)
	})
}

// InDirectory publishes a single file under a pinned directory. Link creates
// the final name exclusively, even if another writer raced the readback.
func InDirectory(dir *os.Root, name string, perm fs.FileMode, write func(io.Writer) error, verify func(io.Reader) error) error {
	if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." {
		return fmt.Errorf("expected a file name: %q", name)
	}
	var check func(string) error
	if verify != nil {
		check = func(part string) error {
			file, err := dir.Open(part)
			if err != nil {
				return err
			}
			defer file.Close()
			return verify(file)
		}
	}
	files := partFiles{dir.OpenFile, dir.Open, dir.Lstat, dir.Remove}
	return stream(context.Background(), files, name, perm, write, check, func(part string) error {
		parent, err := dir.Open(".")
		if err != nil {
			return err
		}
		defer parent.Close()
		if err := dir.Link(part, name); err != nil {
			return err
		}
		return atomicfile.SyncOpenDirectory(parent)
	})
}

// partFiles binds all temporary file operations to the same filesystem scope.
type partFiles struct {
	OpenFile func(string, int, fs.FileMode) (*os.File, error)
	Open     func(string) (*os.File, error)
	Lstat    func(string) (fs.FileInfo, error)
	Remove   func(string) error
}

func stream(ctx context.Context, dir partFiles, path string, perm fs.FileMode, write func(io.Writer) error, verify, publish func(string) error) error {
	part := path + ".dgs-part"
	file, err := dir.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	defer file.Close()
	written, err := file.Stat()
	if err != nil {
		return err
	}
	defer func() {
		if current, err := dir.Lstat(part); err == nil && os.SameFile(current, written) {
			_ = dir.Remove(part)
		}
	}()
	hash := sha256.New()
	err = write(&contextWriter{ctx: ctx, dst: io.MultiWriter(file, hash)})
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		err = file.Sync()
	}
	if err == nil {
		written, err = file.Stat()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	back, err := dir.Open(part)
	if err != nil {
		return err
	}
	opened, statErr := back.Stat()
	if statErr != nil || !verifiedcopy.SameVersion(opened, written) {
		back.Close()
		if statErr != nil {
			return statErr
		}
		return fmt.Errorf("temporary file was replaced before readback")
	}
	digest := sha256.New()
	_, err = io.Copy(&contextWriter{ctx: ctx, dst: digest}, back)
	if closeErr := back.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if !bytes.Equal(hash.Sum(nil), digest.Sum(nil)) {
		return fmt.Errorf("%s read back differently from what was written", path)
	}
	if verify != nil {
		if err := verify(part); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := dir.Lstat(part)
	if err != nil {
		return err
	}
	if !verifiedcopy.SameVersion(current, written) {
		return fmt.Errorf("temporary file was replaced or changed before publication")
	}
	return publish(part)
}

type contextWriter struct {
	ctx context.Context
	dst io.Writer
}

func (w *contextWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.dst.Write(p)
}
