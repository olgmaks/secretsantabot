// Package app wires the bot together: Telegram client, rules, chat log and the Mini App server.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/olgmaks/secretsantabot/internal/config"
	"github.com/olgmaks/secretsantabot/internal/santa"
	"github.com/olgmaks/secretsantabot/internal/telegram"
	"github.com/olgmaks/secretsantabot/internal/web"
)

// App is the whole bot on top of a store.
type App struct {
	api     *bot.Bot
	links   *telegram.Links
	token   string
	updates *telegram.Handler
	handler http.Handler
}

// New builds the app. Extra bot options are applied last (tests point the client at a fake API).
func New(cfg config.Config, store santa.Store, botOptions ...bot.Option) (*App, error) {
	a := &App{token: cfg.BotToken}
	opts := []bot.Option{
		bot.WithSkipGetMe(),
		bot.WithDefaultHandler(func(ctx context.Context, _ *bot.Bot, u *models.Update) {
			a.updates.HandleUpdate(ctx, u)
		}),
	}
	if cfg.TelegramAPIURL != "" {
		opts = append(opts, bot.WithServerURL(cfg.TelegramAPIURL))
	}
	api, err := bot.New(cfg.BotToken, append(opts, botOptions...)...)
	if err != nil {
		return nil, fmt.Errorf("telegram client: %w", err)
	}
	a.api = api

	service := santa.NewService(store)
	a.links = telegram.NewLinks(cfg.PublicURL, cfg.BotUsername, telegram.NewMainAppStatus(api).Enabled)
	sender := telegram.NewSender(api)
	a.updates = telegram.NewHandler(sender, service, a.links, cfg.CreatorID)
	server := web.NewServer(
		service,
		telegram.NewChatLog(sender, a.links),
		a.links,
		web.NewInitDataValidator(cfg.BotToken, cfg.InitDataMaxAge),
		a.updates.HandleUpdate,
		cfg.BotToken,
	)
	a.handler = server.Handler()
	return a, nil
}

// Handler serves the Mini App and the webhook.
func (a *App) Handler() http.Handler { return a.handler }

// HandleUpdate processes one Telegram update, as the webhook and long polling do.
func (a *App) HandleUpdate(ctx context.Context, update *models.Update) {
	a.updates.HandleUpdate(ctx, update)
}

// RunBot connects to Telegram, retrying while it is unreachable so a network hiccup at startup
// doesn't leave the bot deaf; the Mini App works meanwhile. In webhook mode it then returns;
// without a public URL it long-polls for updates until ctx is canceled.
func (a *App) RunBot(ctx context.Context) {
	for delay := 2 * time.Second; ; delay = min(2*delay, 5*time.Minute) {
		err := telegram.Setup(ctx, a.api, a.links, a.token)
		if err == nil {
			break
		}
		slog.Error("could not connect to Telegram, retrying", "error", err, "in", delay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
	if !a.links.MiniAppEnabled() {
		slog.Info("long polling mode (PUBLIC_URL not set, Mini App disabled)")
		a.api.Start(ctx)
	}
}
