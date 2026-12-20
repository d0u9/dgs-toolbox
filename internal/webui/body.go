package webui

import (
	"io"
	"net/http"
)

// MaxBytesReader passes the original server writer to net/http so it can
// close a connection whose request body exceeds the limit.
func MaxBytesReader(w http.ResponseWriter, body io.ReadCloser, limit int64) io.ReadCloser {
	for {
		wrapper, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return http.MaxBytesReader(w, body, limit)
		}
		w = wrapper.Unwrap()
	}
}
