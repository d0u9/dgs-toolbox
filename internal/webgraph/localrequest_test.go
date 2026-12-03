package webgraph

import (
	"io"
	"net/http"
	"net/http/httptest"
)

// localRequest is a request as a browser on this machine sends it to a dgs
// page: at a loopback address, from a loopback address.
func localRequest(method, target string, body io.Reader) *http.Request {
	r := httptest.NewRequest(method, target, body)
	r.Host, r.RemoteAddr = "127.0.0.1", "127.0.0.1:50000"
	return r
}
