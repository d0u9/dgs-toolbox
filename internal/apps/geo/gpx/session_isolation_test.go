package gpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestHandlersIsolateDrafts(t *testing.T) {
	first, second := Handler(Settings{}), Handler(Settings{})
	r := httptest.NewRequest(http.MethodPost, "/api/draft", strings.NewReader(`{"name":"draft-one"}`))
	r.Host, r.RemoteAddr = "127.0.0.1", "127.0.0.1:5000"
	w := httptest.NewRecorder()
	first.ServeHTTP(w, r)
	var draft struct{ Path string }
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &draft) != nil || draft.Path == "" {
		t.Fatalf("create draft: %d %s", w.Code, w.Body)
	}
	for _, test := range []struct {
		handler http.Handler
		want    int
	}{{first, http.StatusOK}, {second, http.StatusNotFound}} {
		r := httptest.NewRequest(http.MethodGet, "/api/track?path="+url.QueryEscape(draft.Path), nil)
		r.Host, r.RemoteAddr = "127.0.0.1", "127.0.0.1:5000"
		w := httptest.NewRecorder()
		test.handler.ServeHTTP(w, r)
		if w.Code != test.want {
			t.Fatalf("read draft: status %d, want %d, %s", w.Code, test.want, w.Body)
		}
	}
}
