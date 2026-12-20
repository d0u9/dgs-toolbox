package webui

import (
	"errors"
	"net"
	"net/http"
	"testing"
	"testing/synctest"
)

func TestServerReportsSetupErrorToLaterCaller(t *testing.T) {
	var server Server
	setupErr := errors.New("page setup failed")
	for _, given := range []error{setupErr, nil} {
		url, err := server.Start("invalid address", nil, nil, given, nil)
		if url != "" || !errors.Is(err, setupErr) {
			t.Fatalf("Start = %q, %v; want the initial setup error", url, err)
		}
	}
}

func TestServerReportsServeErrorToLaterCaller(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var server Server
		fail := make(chan struct{})
		serveErr := errors.New("listener failed")
		listener := failingPageListener{fail: fail, err: serveErr}
		listen := func() (net.Listener, error) { return listener, nil }
		pageURL := func(addr *net.TCPAddr) string { return "http://" + addr.String() }
		first, err := server.start(listen, pageURL, http.NotFoundHandler, nil)
		close(fail)
		if first != "http://127.0.0.1:1234" || err != nil {
			t.Fatalf("first Start = %q, %v; want the listener URL", first, err)
		}
		server.Start("invalid address", nil, nil, nil, nil) // May overlap the serve failure.
		synctest.Wait()
		second, err := server.Start("invalid address", nil, nil, nil, nil)
		if second != first || !errors.Is(err, serveErr) {
			t.Fatalf("second Start = %q, %v; want the listener URL and serve error", second, err)
		}
	})
}

type failingPageListener struct {
	fail <-chan struct{}
	err  error
}

func (l failingPageListener) Accept() (net.Conn, error) {
	<-l.fail
	return nil, l.err
}

func (failingPageListener) Close() error { return nil }

func (failingPageListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1234}
}
