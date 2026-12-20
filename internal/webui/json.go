package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// WriteJSON encodes before sending headers so encoding errors are reported as HTTP errors.
func WriteJSON(w http.ResponseWriter, status int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, fmt.Errorf("encode response: %w", err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(append(data, '\n'))
}

func WriteError(w http.ResponseWriter, status int, err error) {
	recordError(w, err)
	WriteJSON(w, status, map[string]string{"error": err.Error()})
}

// WritePlainError preserves HTTP's plain-text error response and records its cause.
func WritePlainError(w http.ResponseWriter, status int, err error) {
	recordError(w, err)
	http.Error(w, err.Error(), status)
}

func recordError(w http.ResponseWriter, err error) {
	if response, ok := w.(interface{ recordError(error) }); ok {
		response.recordError(err)
	}
}
