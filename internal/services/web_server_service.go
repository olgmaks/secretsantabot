package services

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/olgmaks/secretsantabot/internal/config"
)

// shutdownTimeout is how long in-flight requests get to finish on shutdown.
const shutdownTimeout = 10 * time.Second

// WebServerService serves the HTTP handler (the Mini App and the Telegram webhook) on cfg.Port.
type WebServerService struct {
	server *http.Server
}

func NewWebServerService(cfg config.Config, handler http.Handler) *WebServerService {
	return &WebServerService{server: &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}}
}

// ServeUntilDone listens and serves until ctx is canceled, then shuts down gracefully, letting
// in-flight requests finish. It returns early if the server fails (e.g. the port is taken).
func (s *WebServerService) ServeUntilDone(ctx context.Context) error {
	serveErr := make(chan error, 1)
	go func() { serveErr <- s.server.ListenAndServe() }()
	slog.Info("listening", "address", s.server.Addr)

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}
	slog.Info("shutting down the web server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := s.server.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
