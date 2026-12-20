package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResponsesLogEachServerErrorOnce(t *testing.T) {
	for _, tc := range []struct {
		name     string
		handler  http.HandlerFunc
		status   int
		hasError bool
	}{
		{"WriteError", func(w http.ResponseWriter, _ *http.Request) { WriteError(w, 500, errors.New("private query secret")) }, 500, true},
		{"WriteJSON", func(w http.ResponseWriter, _ *http.Request) { WriteJSON(w, 503, nil) }, 503, false},
		{"WritePlainError", func(w http.ResponseWriter, _ *http.Request) { WritePlainError(w, 500, errors.New("private body")) }, 500, true},
		{"http.Error", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "private body", 502) }, 502, false},
		{"encoding", func(w http.ResponseWriter, _ *http.Request) { WriteJSON(w, 200, make(chan int)) }, 500, true},
		{"client", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "bad request", 400) }, 400, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var records bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&records, nil))
			w := httptest.NewRecorder()
			logResponses(tc.handler, logger).ServeHTTP(w, httptest.NewRequest("GET", "/test?token=secret", nil))
			if w.Code != tc.status {
				t.Fatalf("status = %d", w.Code)
			}
			if tc.status < 500 {
				if records.Len() != 0 {
					t.Fatal("4xx logged")
				}
				return
			}
			if strings.Count(records.String(), "\n") != 1 || strings.Contains(records.String(), "secret") || strings.Contains(records.String(), "private") {
				t.Fatalf("records = %s", records.String())
			}
			var record map[string]any
			if err := json.Unmarshal(records.Bytes(), &record); err != nil {
				t.Fatal(err)
			}
			_, hasError := record["error"]
			if record["method"] != "GET" || record["path"] != "/test" || record["status"] != float64(tc.status) || hasError != tc.hasError {
				t.Fatalf("record = %v", record)
			}
		})
	}
}

func TestHTTPPanicEntersLog(t *testing.T) {
	var records bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&records, nil))
	server := httptest.NewUnstartedServer(logResponses(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		panic("private panic value")
	}), logger))
	server.Config.ErrorLog = log.New(serverDiagnostics{logger: logger}, "", 0)
	server.Start()
	defer server.Close()
	response, err := server.Client().Get(server.URL)
	if err == nil {
		response.Body.Close()
		if response.StatusCode != http.StatusInternalServerError {
			t.Fatalf("status = %d", response.StatusCode)
		}
	}
	server.Close()
	if !strings.Contains(records.String(), "HTTP handler panic") || strings.Contains(records.String(), "private panic value") || strings.Count(records.String(), "\n") != 1 {
		t.Fatalf("records = %s", records.String())
	}
}

func TestResponseLoggingPreservesRequestBodyLimit(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	server := httptest.NewServer(logResponses(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(MaxBytesReader(w, r.Body, 4))
		if err != nil {
			WriteError(w, http.StatusRequestEntityTooLarge, err)
			return
		}
		w.WriteHeader(http.StatusOK)
	}), logger))
	defer server.Close()
	response, err := server.Client().Post(server.URL, "text/plain", strings.NewReader("12345"))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 413 || !response.Close {
		t.Fatalf("status=%d close=%t", response.StatusCode, response.Close)
	}
}

func TestFlushCommitsImplicitSuccess(t *testing.T) {
	var records bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&records, nil))
	logResponses(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Fatal(err)
		}
		w.WriteHeader(500)
	}), logger).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/test", nil))
	if records.Len() != 0 {
		t.Fatalf("false 500: %s", records.String())
	}
}
