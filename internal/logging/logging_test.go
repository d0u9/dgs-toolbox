package logging

import (
	"bytes"
	"dgs-toolbox/internal/diagnostic"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestLogLevelModeAndRotation(t *testing.T) {
	settings := Defaults()
	settings.File = filepath.Join(t.TempDir(), "logs", "dgs.log")
	settings.MaxBytes = 1
	logger, file, err := Open(settings)
	if err != nil {
		t.Fatal(err)
	}
	logger.Debug("filtered")
	logger.Info("first")
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(settings.File)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
	first, err := os.ReadFile(settings.File)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(first, []byte("filtered")) || !bytes.Contains(first, []byte(`"msg":"first"`)) {
		t.Fatalf("records = %s", first)
	}
	for _, message := range []string{"second", "third"} {
		logger, file, err := Open(settings)
		if err != nil {
			t.Fatal(err)
		}
		logger.Warn(message)
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
	previous, err := os.ReadFile(settings.File + ".1")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(previous, []byte(`"msg":"second"`)) || bytes.Contains(previous, []byte("first")) {
		t.Fatalf("rotated records = %s", previous)
	}
}

func TestLogSettingsRejectInvalidValues(t *testing.T) {
	for _, settings := range []Settings{{Level: "verbose", MaxBytes: 1}, {Level: "info", MaxBytes: 0}} {
		if err := settings.Validate(); err == nil {
			t.Fatalf("accepted %+v", settings)
		}
	}
}

func TestStandardLogDoesNotRetainUntrustedText(t *testing.T) {
	var records bytes.Buffer
	writer := StandardLogWriter(slog.NewJSONHandler(&records, nil))
	if _, err := io.WriteString(writer, "request /api?token=synthetic-secret"); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(records.Bytes(), []byte("synthetic-secret")) || !bytes.Contains(records.Bytes(), []byte("Standard library diagnostic")) {
		t.Fatalf("records = %s", records.Bytes())
	}
}

func TestLogRejectsUnownedExistingFiles(t *testing.T) {
	settings := Defaults()
	settings.File = filepath.Join(t.TempDir(), "other.json")
	original := []byte(`{"authored":true}`)
	if err := os.WriteFile(settings.File, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Open(settings); err == nil {
		t.Fatal("accepted unrelated file")
	}
	data, err := os.ReadFile(settings.File)
	if err != nil || !bytes.Equal(data, original) {
		t.Fatal("unrelated file changed")
	}
}

func TestLogRejectsUnownedRotation(t *testing.T) {
	settings := Defaults()
	settings.File = filepath.Join(t.TempDir(), "log")
	settings.MaxBytes = 1
	logger, file, err := Open(settings)
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("first")
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	previous := []byte("unrelated")
	if err := os.WriteFile(settings.File+".1", previous, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Open(settings); err == nil {
		t.Fatal("accepted unrelated rotation")
	}
	data, err := os.ReadFile(settings.File + ".1")
	if err != nil || !bytes.Equal(data, previous) {
		t.Fatal("rotation changed unrelated data")
	}
}

func TestConcurrentLogStarts(t *testing.T) {
	settings := Defaults()
	settings.File = filepath.Join(t.TempDir(), "log")
	const workers = 8
	var wait sync.WaitGroup
	for range workers {
		wait.Go(func() {
			logger, session, err := Open(settings)
			if err != nil {
				t.Error(err)
				return
			}
			logger.Info("concurrent record")
			if err := session.Close(); err != nil {
				t.Error(err)
			}
		})
	}
	wait.Wait()
	data, err := os.ReadFile(settings.File)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(data, []byte("concurrent record")) != workers {
		t.Fatalf("records = %s", data)
	}
}

func TestSafeErrorKeepsOnlyDeclaredReason(t *testing.T) {
	cause := errors.New("synthetic-secret")
	err := fmt.Errorf("wrapper: %w", diagnostic.WithReason(cause, "Route request rejected"))
	if SafeError(err) != "Route request rejected" || !errors.Is(err, cause) {
		t.Fatalf("reason=%q", SafeError(err))
	}
	if strings.Contains(SafeError(cause), "synthetic-secret") {
		t.Fatal("unclassified text leaked")
	}
	if SafeError(errUnowned) != errUnowned.Error() {
		t.Fatal("ownership reason lost")
	}
	if SafeError(&json.SyntaxError{}) != "invalid JSON syntax" {
		t.Fatal("JSON reason lost")
	}
}

func TestSafeErrorAddsRecognizedCause(t *testing.T) {
	err := diagnostic.WithReason(&os.PathError{Op: "open", Path: "private", Err: os.ErrPermission}, "Templates cannot be read")
	if got := SafeError(err); got != "Templates cannot be read: permission denied" {
		t.Fatalf("SafeError = %q", got)
	}
	if diagnostic.WithReason(nil, "unused") != nil {
		t.Fatal("a nil error gained a reason")
	}
}

func TestLogWriteFailureIsReportedAtClose(t *testing.T) {
	settings := Defaults()
	settings.File = filepath.Join(t.TempDir(), "log")
	logger, session, err := Open(settings)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.file.Close(); err != nil {
		t.Fatal(err)
	}
	logger.Warn("cannot append")
	if session.failure == nil || !errors.Is(session.Close(), session.failure) {
		t.Fatal("write failure was lost")
	}
}

func TestLogCompletesInterruptedCreation(t *testing.T) {
	for _, held := range []string{"", logMarker[:5]} {
		settings := Defaults()
		settings.File = filepath.Join(t.TempDir(), "log")
		if err := os.WriteFile(settings.File, []byte(held), 0o600); err != nil {
			t.Fatal(err)
		}
		_, session, err := Open(settings)
		if err != nil {
			t.Fatalf("holding %q: %v", held, err)
		}
		if err := session.Close(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(settings.File)
		if err != nil || string(data) != logMarker {
			t.Fatalf("log = %q, %v", data, err)
		}
	}
}
