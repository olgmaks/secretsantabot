// Package app wires the bot together: services, controllers and views.
package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-telegram/bot"
	tgmodels "github.com/go-telegram/bot/models"

	"github.com/olgmaks/secretsantabot/internal/config"
	"github.com/olgmaks/secretsantabot/internal/controllers"
	"github.com/olgmaks/secretsantabot/internal/services"
	"github.com/olgmaks/secretsantabot/internal/views"
)

// App is the whole bot on top of a repository.
type App struct {
	telegram *services.TelegramService
	links    *services.LinkService
	bot      *controllers.BotController
	handler  http.Handler
}

// New builds the app. Extra bot options are applied last (tests point the client at a fake API).
func New(cfg config.Config, repo services.Repository, botOptions ...bot.Option) (*App, error) {
	if cfg.TelegramAPIURL != "" {
		botOptions = append([]bot.Option{bot.WithServerURL(cfg.TelegramAPIURL)}, botOptions...)
	}
	telegram, err := services.NewTelegramService(cfg.BotToken, botOptions...)
	if err != nil {
		return nil, err
	}
	links := services.NewLinkService(cfg.PublicURL, cfg.BotUsername, telegram.HasMainApp)
	texts := services.NewTextMessageService(links)
	secretSanta := services.NewSecretSantaService(repo)
	notifications := services.NewNotificationService(telegram, texts)
	pages := views.New(texts)

	botController := controllers.NewBotController(telegram, secretSanta, links, texts, cfg.CreatorID)
	telegram.OnUpdate(botController.HandleUpdate)
	handler := controllers.NewRouter(
		controllers.NewMiniAppController(secretSanta, notifications, links, texts, pages),
		controllers.NewWebhookController(telegram.WebhookSecret(), botController.HandleUpdate),
		controllers.NewInitDataValidator(cfg.BotToken, cfg.InitDataMaxAge),
		pages,
	)
	return &App{
		telegram: telegram,
		links:    links,
		bot:      botController,
		handler:  handler,
	}, nil
}

// Handler serves the Mini App and the webhook.
func (a *App) Handler() http.Handler { return a.handler }

// HandleUpdate processes one Telegram update, as the webhook and long polling do.
func (a *App) HandleUpdate(ctx context.Context, update *tgmodels.Update) {
	a.bot.HandleUpdate(ctx, update)
}

// RunBot connects to Telegram, retrying while it is unreachable so a network hiccup at startup
// doesn't leave the bot deaf; the Mini App works meanwhile. In webhook mode it then returns;
// without a public URL it long-polls for updates until ctx is canceled.
func (a *App) RunBot(ctx context.Context) {
	for delay := 2 * time.Second; ; delay = min(2*delay, 5*time.Minute) {
		err := a.telegram.Setup(ctx, a.links)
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
		a.telegram.Poll(ctx)
	}
}
