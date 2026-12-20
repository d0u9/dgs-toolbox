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

func TestLogRejectsHardLinkedFile(t *testing.T) {
	settings := Defaults()
	settings.File = filepath.Join(t.TempDir(), "log")
	_, file, err := Open(settings)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(settings.File, settings.File+".link"); err != nil {
		t.Skip(err)
	}
	if _, _, err := Open(settings); !errors.Is(err, errUnsafeFile) {
		t.Fatalf("linked file = %v", err)
	}
}

func TestActiveWriterTracksCurrentFileAfterRotation(t *testing.T) {
	settings := Defaults()
	settings.File = filepath.Join(t.TempDir(), "log")
	settings.MaxBytes = 1
	first, one, err := Open(settings)
	if err != nil {
		t.Fatal(err)
	}
	defer one.Close()
	first.Info("before rotation")
	second, two, err := Open(settings)
	if err != nil {
		t.Fatal(err)
	}
	defer two.Close()
	first.Info("first after rotation")
	second.Info("second after rotation")
	current, err := os.ReadFile(settings.File)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(current, []byte("first after rotation")) || !bytes.Contains(current, []byte("second after rotation")) || bytes.Contains(current, []byte("before rotation")) {
		t.Fatalf("current = %s", current)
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

func TestLogWriteFailureIsReportedAtClose(t *testing.T) {
	settings := Defaults()
	settings.File = filepath.Join(t.TempDir(), "log")
	logger, session, err := Open(settings)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(settings.File); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings.File, []byte("unrelated"), 0o600); err != nil {
		t.Fatal(err)
	}
	logger.Warn("cannot append")
	logger.Error("second failure")
	err = session.Close()
	if err == nil || strings.Count(err.Error(), "diagnostic log write failed") != 1 {
		t.Fatalf("close=%v", err)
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
