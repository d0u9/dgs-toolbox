package webui

import (
	"dgs-toolbox/internal/logging"
	"errors"
	"log"
	"log/slog"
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
func (s *Server) Start(addr string, pageURL func(*net.TCPAddr) string, handler func() http.Handler, setupErr error, logger *slog.Logger) (string, error) {
	return s.start(func() (net.Listener, error) {
		if setupErr != nil {
			return nil, setupErr
		}
		return net.Listen("tcp", addr)
	}, pageURL, handler, logger)
}

func (s *Server) start(listen func() (net.Listener, error), pageURL func(*net.TCPAddr) string, handler func() http.Handler, logger *slog.Logger) (string, error) {
	s.once.Do(func() {
		listener, err := listen()
		if err != nil {
			s.err = err
			return
		}
		s.url = pageURL(listener.Addr().(*net.TCPAddr))
		go s.serve(listener, handler(), logging.OrDiscard(logger))
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.url, s.err
}

func (s *Server) serve(listener net.Listener, handler http.Handler, logger *slog.Logger) {
	server := http.Server{Handler: logResponses(handler, logger), ErrorLog: log.New(logging.StandardLogWriter(logger.Handler()), "", 0)}
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("HTTP server failed", "error", logging.SafeError(err))
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
	}
}
