package logging

import (
	"io"
	"log/slog"
)

// StandardLogWriter forwards unstructured diagnostics without retaining their
// arbitrary text, which may contain headers, credentials or request bodies.
func StandardLogWriter(handler slog.Handler) io.Writer {
	return standardLogWriter{slog.NewLogLogger(handler, slog.LevelError).Writer()}
}

type standardLogWriter struct{ writer io.Writer }

func (w standardLogWriter) Write(data []byte) (int, error) {
	if _, err := io.WriteString(w.writer, "Standard library diagnostic\n"); err != nil {
		return 0, err
	}
	return len(data), nil
}
