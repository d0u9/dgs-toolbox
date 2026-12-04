package gpx

import (
	"net/http"
	"sync"
	"testing"
)

var sessionsByTest sync.Map

func testSession(t *testing.T) *session {
	t.Helper()
	if state, ok := sessionsByTest.Load(t); ok {
		return state.(*session)
	}
	state := newSession(nil)
	sessionsByTest.Store(t, state)
	t.Cleanup(func() { sessionsByTest.Delete(t) })
	return state
}

func testHandler(t *testing.T, settings Settings) http.Handler {
	t.Helper()
	return handler(settings, testSession(t))
}
