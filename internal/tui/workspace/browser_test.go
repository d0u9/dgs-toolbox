package workspace

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestOpenPageLogsBeforeReturningFailure(t *testing.T) {
	var records bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&records, nil))
	failure := errors.New("browser unavailable")
	err := openPage("http://example.test", logger, func(string) error { return failure })
	if !errors.Is(err, failure) || strings.Count(records.String(), "Open web page failed") != 1 {
		t.Fatalf("error = %v, log = %s", err, records.String())
	}
}
