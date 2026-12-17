// Command secretsantabot runs the Secret Santa Telegram bot and its Mini App.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"google.golang.org/api/option"

	"github.com/olgmaks/secretsantabot/internal/config"
	"github.com/olgmaks/secretsantabot/internal/santa"
	"github.com/olgmaks/secretsantabot/internal/store"
	"github.com/olgmaks/secretsantabot/internal/telegram"
	"github.com/olgmaks/secretsantabot/internal/web"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.FromEnv(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := openFirestore(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	service := santa.NewService(store.NewFirestore(db, cfg.UsersCollection, cfg.EventsCollection))

	// The handler is set after the bot exists, since it needs the bot to reply.
	var handler *telegram.Handler
	opts := []bot.Option{
		bot.WithSkipGetMe(),
		bot.WithDefaultHandler(func(ctx context.Context, b *bot.Bot, u *models.Update) { handler.Polling(ctx, b, u) }),
	}
	if cfg.TelegramAPIURL != "" {
		opts = append(opts, bot.WithServerURL(cfg.TelegramAPIURL))
	}
	api, err := bot.New(cfg.BotToken, opts...)
	if err != nil {
		return fmt.Errorf("telegram client: %w", err)
	}
	links := telegram.NewLinks(cfg.PublicURL, cfg.BotUsername, telegram.NewMainAppStatus(api).Enabled)
	sender := telegram.NewSender(api)
	handler = telegram.NewHandler(sender, service, links, cfg.CreatorID)

	server := web.NewServer(service, telegram.NewChatLog(sender, links), links,
		web.NewInitDataValidator(cfg.BotToken, cfg.InitDataMaxAge), handler.HandleUpdate, cfg.BotToken)
	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- httpServer.ListenAndServe() }()
	slog.Info("listening", "port", cfg.Port)

	go connect(ctx, api, links, cfg.BotToken)

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}
	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// connect registers the webhook or starts polling, retrying while Telegram is unreachable,
// so a network hiccup at startup doesn't leave the bot deaf. The Mini App works meanwhile.
func connect(ctx context.Context, api *bot.Bot, links *telegram.Links, token string) {
	delay := 2 * time.Second
	for {
		err := telegram.Connect(ctx, api, links, token)
		if err == nil {
			return
		}
		slog.Error("could not connect to Telegram, retrying", "error", err, "in", delay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(2*delay, 5*time.Minute)
	}
}

func openFirestore(ctx context.Context, cfg config.Config) (*firestore.Client, error) {
	projectID := cfg.FirebaseProjectID
	var opts []option.ClientOption
	switch {
	case cfg.EmulatorHost != "":
		// The client connects to the emulator on its own and needs no credentials
		slog.Info("FIRESTORE_EMULATOR_HOST is set, using the Firestore emulator", "host", cfg.EmulatorHost)
		if projectID == "" {
			projectID = "demo-santa"
		}
	case len(cfg.FirebaseCredentials) > 0:
		opts = append(opts, option.WithAuthCredentialsJSON(option.ServiceAccount, cfg.FirebaseCredentials))
	default:
		slog.Info("FIREBASE_CREDENTIALS not set, using Application Default Credentials")
	}
	if projectID == "" {
		projectID = firestore.DetectProjectID
	}
	slog.Info("using Firestore", "database", cfg.FirebaseDatabaseID)
	client, err := firestore.NewClientWithDatabase(ctx, projectID, cfg.FirebaseDatabaseID, opts...)
	if err != nil {
		return nil, fmt.Errorf("firestore: %w", err)
	}
	return client, nil
}
