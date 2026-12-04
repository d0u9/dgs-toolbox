package gpx

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestGPXRemotePreviewStaysInsideRoot(t *testing.T) {
	root, elsewhere := t.TempDir(), t.TempDir()
	inside := filepath.Join(root, "inside.txt")
	outside := filepath.Join(elsewhere, "outside.txt")
	for path, text := range map[string]string{inside: "inside", outside: "outside"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	handler := testHandler(t, Settings{Root: root})
	for _, test := range []struct {
		path, peer string
		status     int
		body       string
	}{
		{inside, "192.0.2.20:5000", http.StatusOK, "inside"},
		{outside, "192.0.2.20:5000", http.StatusForbidden, ""},
		{link, "192.0.2.20:5000", http.StatusForbidden, ""},
		{outside, "127.0.0.1:5000", http.StatusOK, "outside"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/ui/files/preview?path="+url.QueryEscape(test.path), nil)
		r.Host, r.RemoteAddr = "192.0.2.10:8765", test.peer
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != test.status || test.body != "" && w.Body.String() != test.body {
			t.Errorf("%s from %s: status %d, body %q", filepath.Base(test.path), test.peer, w.Code, w.Body.String())
		}
	}
}
