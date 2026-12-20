package logging

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"sync"

	"dgs-toolbox/internal/atomicfile"
)

const logMarker = "{\"level\":\"INFO\",\"msg\":\"DGS diagnostic log\",\"dgs_log\":1}\n"

var errUnowned = errors.New("log file has no dgs ownership marker")

// Log is the open log file. It keeps the first write failure for Close,
// because slog drops the errors of its handler.
type Log struct {
	mu      sync.Mutex
	file    *os.File
	failure error
}

func (l *Log) Write(data []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, err := l.file.Write(data)
	if l.failure == nil {
		l.failure = err
	}
	return n, err
}

func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return errors.Join(l.failure, l.file.Close())
}

// openLog opens the log for appending, after rotating one above limit.
// ponytail: no lock between processes. One that is running keeps appending to
// the file another rotated; lock each write if that ever matters.
func openLog(path string, limit int64) (*os.File, error) {
	file, err := openOwned(path, os.O_RDWR|os.O_APPEND|os.O_CREATE)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}
	if info.Size() <= max(limit, int64(len(logMarker))) {
		return file, nil
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	previous, err := openOwned(path+".1", os.O_RDWR|os.O_APPEND)
	if err == nil {
		err = previous.Close()
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := atomicfile.Replace(path, path+".1"); err != nil {
		return nil, err
	}
	return openOwned(path, os.O_RDWR|os.O_APPEND|os.O_CREATE)
}

// openOwned refuses a file that does not start with the marker, unchanged. An
// empty file, or one holding only the start of the marker, is a new one or an
// interrupted creation: the rest is written.
func openOwned(path string, flags int) (*os.File, error) {
	file, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return nil, err
	}
	prefix := make([]byte, len(logMarker))
	n, err := file.ReadAt(prefix, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, errors.Join(err, file.Close())
	}
	if string(prefix[:n]) != logMarker[:n] {
		return nil, errors.Join(errUnowned, file.Close())
	}
	if n < len(logMarker) {
		if _, err := file.WriteString(logMarker[n:]); err != nil {
			return nil, errors.Join(err, file.Close())
		}
	}
	return file, nil
}
