package webui

import (
	"dgs-toolbox/internal/logging"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"runtime"
	"strings"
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
			w.log(r, logger, "HTTP request failed", logging.SafeError(w.err), nil)
		}
		if failure != nil {
			panic(http.ErrAbortHandler)
		}
		return
	}
	w.log(r, logger, "HTTP handler panic", fmt.Sprintf("%T", failure), panicFrames())
	panic(http.ErrAbortHandler)
}

func (w *responseLog) log(r *http.Request, logger *slog.Logger, message, detail string, stack []string) {
	fields := []any{"method", r.Method, "path", r.URL.Path}
	if w.status != 0 {
		fields = append(fields, "status", w.status)
	}
	if detail != "" {
		fields = append(fields, "error", detail)
	}
	if len(stack) > 0 {
		fields = append(fields, "stack", stack)
	}
	level := slog.LevelError
	if w.status == http.StatusNotImplemented {
		level = slog.LevelWarn // unsupported here, not failed
	}
	logger.Log(r.Context(), level, message, fields...)
}

// maxPanicFrames includes the few runtime frames of the panic itself.
const maxPanicFrames = 24

// panicFrames names the functions and source lines that led to a panic. It
// holds no argument values and no directories of the building machine.
func panicFrames() []string {
	counters := make([]uintptr, maxPanicFrames)
	frames := runtime.CallersFrames(counters[:runtime.Callers(1, counters)])
	var stack []string
	panicking := false
	for {
		frame, more := frames.Next()
		if panicking && !strings.HasPrefix(frame.Function, "runtime.") {
			stack = append(stack, fmt.Sprintf("%s %s:%d", frame.Function, path.Base(frame.File), frame.Line))
		}
		panicking = panicking || frame.Function == "runtime.gopanic"
		if !more {
			return stack
		}
	}
}
