package main

import (
	"bytes"
	"dgs-toolbox/internal/logging"
	"log/slog"
	"strings"
	"testing"
)

func TestOpenLoggerFallsBackWhenFileCannotOpen(t *testing.T) {
	settings := logging.Defaults()
	settings.File = t.TempDir()
	var warnings bytes.Buffer
	logger, closeLog := openLogger(settings, &warnings)
	defer closeLog()
	if logger.Enabled(t.Context(), slog.LevelError) {
		t.Fatal("logger did not fall back to discard")
	}
	if strings.Count(warnings.String(), "\n") != 1 {
		t.Fatalf("warnings = %q", warnings.String())
	}
}
