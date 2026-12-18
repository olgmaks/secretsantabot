// Command secretsantabot runs the Secret Santa Telegram bot and its Mini App.
//
// Configuration comes from environment variables, see ENV.md.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/olgmaks/secretsantabot/internal/app"
	"github.com/olgmaks/secretsantabot/internal/config"
	"github.com/olgmaks/secretsantabot/internal/services"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.FromEnv(os.Getenv)
	if err != nil {
		return err
	}
	db, err := services.OpenFirestoreService(ctx, services.FirestoreConfig{
		ProjectID:   cfg.FirebaseProjectID,
		DatabaseID:  cfg.FirebaseDatabaseID,
		Credentials: cfg.FirebaseCredentials,
	})
	if err != nil {
		return err
	}
	defer db.Close()

	a, err := app.New(cfg, db)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           a.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.ListenAndServe() }()
	slog.Info("listening", "port", cfg.Port)

	botDone := make(chan struct{})
	go func() {
		defer close(botDone)
		a.RunBot(ctx)
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}
	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = server.Shutdown(shutdownCtx)
	<-botDone // polling stops with ctx; finish handling the updates it took
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
