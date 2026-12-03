package webui

import (
	"errors"
	"net"
	"net/http"
	"sync"
)

// Server holds the startup state for one independently served page.
// The zero value is ready to use and must stay with its owner after startup.
type Server struct {
	once sync.Once
	url  string
	mu   sync.Mutex
	err  error
}

// Start opens the listener once. Subsequent calls return the same URL and any
// setup, listen or serve error recorded so far. A setup error prevents binding.
func (s *Server) Start(addr string, pageURL func(*net.TCPAddr) string, handler func() http.Handler, setupErr error) (string, error) {
	return s.start(func() (net.Listener, error) {
		if setupErr != nil {
			return nil, setupErr
		}
		return net.Listen("tcp", addr)
	}, pageURL, handler)
}

func (s *Server) start(listen func() (net.Listener, error), pageURL func(*net.TCPAddr) string, handler func() http.Handler) (string, error) {
	s.once.Do(func() {
		listener, err := listen()
		if err != nil {
			s.err = err
			return
		}
		s.url = pageURL(listener.Addr().(*net.TCPAddr))
		go s.serve(listener, handler())
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.url, s.err
}

func (s *Server) serve(listener net.Listener, handler http.Handler) {
	if err := http.Serve(listener, handler); err != nil && !errors.Is(err, http.ErrServerClosed) {
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
	}
}
