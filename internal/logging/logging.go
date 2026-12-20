// Package logging owns the process's discardable diagnostic file and handler.
package logging

import (
	"context"
	"dgs-toolbox/internal/diagnostic"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"syscall"
)

const DefaultMaxBytes = 10485760

// Settings is the authored log configuration. Empty File uses the user cache.
type Settings struct {
	File     string `json:"file"`
	Level    string `json:"level"`
	MaxBytes int64  `json:"max_bytes"`
}

func Defaults() Settings { return Settings{Level: "info", MaxBytes: DefaultMaxBytes} }

func (s Settings) Validate() error {
	switch s.Level {
	case "debug", "info", "warn", "error":
	default:
		return errors.New("log.level must be debug, info, warn or error")
	}
	if s.MaxBytes <= 0 {
		return errors.New("log.max_bytes must be positive")
	}
	return nil
}

func (s Settings) Path() (string, error) {
	if s.File != "" {
		return s.File, nil
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "dgs", "log", "dgs.log"), nil
}

// Open starts an append-only JSON log, rotating a full discardable log once.
// The caller closes the returned session when the process exits.
func Open(s Settings) (*slog.Logger, *Log, error) {
	if err := s.Validate(); err != nil {
		return nil, nil, err
	}
	path, err := s.Path()
	if err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, nil, err
	}
	session, err := openSession(path, s.MaxBytes)
	if err != nil {
		return nil, nil, err
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(s.Level)); err != nil {
		return nil, nil, errors.Join(err, session.Close())
	}
	return slog.New(slog.NewJSONHandler(session, &slog.HandlerOptions{Level: level})), session, nil
}

func openLog(path string, limit int64) (*os.File, error) {
	file, created, err := openOwned(path, logMarker, true)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}
	if created || info.Size() <= limit {
		return file, nil
	}
	if err := rotateOwned(path, file); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	file, _, err = openOwned(path, logMarker, true)
	return file, err
}

// OrDiscard supplies the silent logger for callers without an injection.
func OrDiscard(logger *slog.Logger) *slog.Logger {
	if logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return logger
}

// SafeError describes arbitrary errors without copying potentially sensitive
// file paths, URLs, request values or document contents into diagnostics.
func SafeError(err error) string {
	if err == nil {
		return ""
	}
	if reason, ok := diagnostic.Reason(err); ok {
		return reason
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno.Error()
	}
	switch {
	case errors.Is(err, errUnowned):
		return errUnowned.Error()
	case errors.Is(err, errUnsafeFile):
		return errUnsafeFile.Error()
	case errors.Is(err, context.DeadlineExceeded):
		return "operation timed out"
	case errors.Is(err, context.Canceled):
		return "operation canceled"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "unexpected end of input"
	case errors.Is(err, io.EOF):
		return "end of input"
	case errors.Is(err, io.ErrClosedPipe):
		return "closed pipe"
	case errors.Is(err, fs.ErrPermission):
		return "permission denied"
	case errors.Is(err, fs.ErrNotExist):
		return "file does not exist"
	case errors.Is(err, fs.ErrExist):
		return "file already exists"
	default:
		return safeErrorType(err)
	}
}

func safeErrorType(err error) string {
	var syntax *json.SyntaxError
	var unsupported *json.UnsupportedTypeError
	var mismatch *json.UnmarshalTypeError
	var dns *net.DNSError
	var network *net.OpError
	var file *fs.PathError
	switch {
	case errors.As(err, &syntax):
		return "invalid JSON syntax"
	case errors.As(err, &unsupported):
		return "unsupported JSON value type"
	case errors.As(err, &mismatch):
		return "JSON value has the wrong type"
	case errors.As(err, &dns):
		return "DNS lookup failed"
	case errors.As(err, &network):
		return "network operation failed"
	case errors.As(err, &file):
		return "filesystem operation failed"
	default:
		return fmt.Sprintf("unclassified failure (%T)", err)
	}
}
