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

	"github.com/olgmaks/secretsantabot/internal/config"
	"github.com/olgmaks/secretsantabot/internal/controllers"
	"github.com/olgmaks/secretsantabot/internal/services"
	"github.com/olgmaks/secretsantabot/internal/views"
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

	// Beans
	c := config.NewIocContainer()
	c.Bind[context.Context]().ToInstance(ctx)
	c.Bind[config.Config]().ToInstance(cfg)
	if errors.Join(
		// Services
		c.Bind[*services.FirestoreService]().ToConstructor(services.OpenFirestoreService),
		c.Bind[services.Repository]().ToConstructor(services.NewFirestoreRepository),
		c.Bind[*services.TelegramService]().ToConstructor(services.NewTelegramService),
		c.Bind[services.MainAppChecker]().ToConstructor(services.NewMainAppChecker),
		c.Bind[*services.LinkService]().ToConstructor(services.NewLinkService),
		c.Bind[*services.TextMessageService]().ToConstructor(services.NewTextMessageService),
		c.Bind[*services.SecretSantaService]().ToConstructor(services.NewSecretSantaService),
		c.Bind[*services.NotificationService]().ToConstructor(services.NewNotificationService),

		// Views
		c.Bind[*views.Views]().ToConstructor(views.New),

		// Controllers
		c.Bind[*controllers.BotController]().ToConstructor(controllers.NewBotController),
		c.Bind[*controllers.MiniAppController]().ToConstructor(controllers.NewMiniAppController),
		c.Bind[*controllers.WebhookController]().ToConstructor(controllers.NewWebhookController),
		c.Bind[*controllers.InitDataValidator]().ToConstructor(controllers.NewInitDataValidator),
		c.Bind[http.Handler]().ToConstructor(controllers.NewRouter),
		c.Bind[*services.WebServerService]().ToConstructor(services.NewWebServerService),
	) != nil {
		return err
	}

	// Instances
	db, err := c.GetInstance[*services.FirestoreService]() // connects to Firestore
	if err != nil {
		return err
	}
	defer db.Close()
	telegram, err := c.GetInstance[*services.TelegramService]()
	if err != nil {
		return err
	}
	links, err := c.GetInstance[*services.LinkService]()
	if err != nil {
		return err
	}
	botController, err := c.GetInstance[*controllers.BotController]()
	if err != nil {
		return err
	}
	webServer, err := c.GetInstance[*services.WebServerService]()
	if err != nil {
		return err
	}
	telegram.OnUpdate(botController.HandleUpdate) // updates from long polling

	// Bot: sets up the webhook, or long-polls without a public URL
	botDone := make(chan struct{})
	go func() {
		defer close(botDone)
		telegram.Run(ctx, links)
	}()

	// Web server: the Mini App and the webhook, until ctx is canceled
	if err := webServer.ServeUntilDone(ctx); err != nil {
		return err
	}
	<-botDone // polling stops with ctx; finish handling the updates it took
	return nil
}
