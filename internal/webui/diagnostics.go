package webui

import (
	"bytes"
	"dgs-toolbox/internal/logging"
	"fmt"
	"log/slog"
	"net/http"
)

// responseLog tracks the final status and an error supplied by WriteError.
// Unwrap allows http.ResponseController to reach the underlying writer.
type responseLog struct {
	http.ResponseWriter
	status int
	err    error
}

func (w *responseLog) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *responseLog) WriteHeader(status int) {
	if w.status == 0 && (status >= 200 || status == http.StatusSwitchingProtocols) {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseLog) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(data)
}

// FlushError preserves the status committed by a response controller flush.
func (w *responseLog) FlushError() error {
	err := http.NewResponseController(w.ResponseWriter).Flush()
	if err == nil && w.status == 0 {
		w.status = http.StatusOK
	}
	return err
}

func (w *responseLog) recordError(err error) {
	if w.status == 0 {
		w.err = err
	}
}

func logResponses(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := &responseLog{ResponseWriter: w}
		defer response.finish(r, logger)
		next.ServeHTTP(response, r)
	})
}

// finish records an aborted request without copying the panic's value. The
// server still closes the affected connection or stream, as for a normal panic.
func (w *responseLog) finish(r *http.Request, logger *slog.Logger) {
	failure := recover()
	if failure == nil || failure == http.ErrAbortHandler {
		if w.status >= 500 {
			w.log(r, logger, "HTTP request failed", logging.SafeError(w.err))
		}
		if failure != nil {
			panic(http.ErrAbortHandler)
		}
		return
	}
	w.log(r, logger, "HTTP handler panic", fmt.Sprintf("%T", failure))
	panic(http.ErrAbortHandler)
}

func (w *responseLog) log(r *http.Request, logger *slog.Logger, message, detail string) {
	fields := []any{"method", r.Method, "path", r.URL.Path}
	if w.status != 0 {
		fields = append(fields, "status", w.status)
	}
	if detail != "" {
		fields = append(fields, "error", detail)
	}
	logger.Error(message, fields...)
}

// serverDiagnostics receives net/http's unstructured diagnostics, which can
// include arbitrary panic values, request data and stack arguments. Record
// the event without copying that content to the diagnostic file.
type serverDiagnostics struct{ logger *slog.Logger }

func (s serverDiagnostics) Write(data []byte) (int, error) {
	if bytes.Contains(data, []byte("http: panic serving")) {
		s.logger.Error("HTTP handler panic")
	} else {
		s.logger.Error("HTTP server diagnostic")
	}
	return len(data), nil
}
