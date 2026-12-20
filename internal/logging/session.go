package logging

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"time"
)

const lockMarker = "DGS diagnostic log lock 1\n"
const lockInitializationTimeout = 500 * time.Millisecond
const lockInitializationRetry = 10 * time.Millisecond

// Log coordinates every append and startup rotation on a stable sibling lock.
// Each write opens the current name under the lock, so no active writer keeps
// writing an inode that another process has rotated or removed.
type Log struct {
	mu           sync.Mutex
	path         string
	lock         *os.File
	closed       bool
	writeFailure error
}

func openSession(path string, limit int64) (*Log, error) {
	lock, err := openLock(path + ".lock")
	if err != nil {
		return nil, err
	}
	session := &Log{path: path, lock: lock}
	err = session.withLock(func() error {
		file, err := openLog(path, limit)
		if err != nil {
			return err
		}
		return file.Close()
	})
	if err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	return session, nil
}

// An exclusive creator may not yet have written the lock's ownership marker.
// Wait briefly for that publication; an unrelated file stays untouched.
func openLock(path string) (*os.File, error) {
	deadline := time.Now().Add(lockInitializationTimeout)
	for {
		file, _, err := openOwned(path, lockMarker, true)
		if !errors.Is(err, errUnowned) || !time.Now().Before(deadline) {
			return file, err
		}
		time.Sleep(lockInitializationRetry)
	}
}

func (s *Log) withLock(action func() error) (err error) {
	if s.closed {
		return fs.ErrClosed
	}
	if err := checkIdentity(s.path+".lock", s.lock); err != nil {
		return err
	}
	if err := lockFile(s.lock); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlockFile(s.lock)) }()
	if err := checkIdentity(s.path+".lock", s.lock); err != nil {
		return err
	}
	return action()
}

func (s *Log) Write(data []byte) (n int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	err = s.withLock(func() error {
		file, _, err := openOwned(s.path, logMarker, true)
		if err != nil {
			return err
		}
		n, err = file.Write(data)
		return errors.Join(err, file.Close())
	})
	if err != nil && s.writeFailure == nil {
		s.writeFailure = fmt.Errorf("diagnostic log write failed: %w", err)
	}
	return n, err
}

func (s *Log) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return fs.ErrClosed
	}
	s.closed = true
	return errors.Join(s.writeFailure, s.lock.Close())
}
