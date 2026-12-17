package telegram

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// WebhookPath is where Telegram posts updates in webhook mode.
const WebhookPath = "/telegram/webhook"

// WebhookSecret is derived from the bot token, so no extra setting is needed.
// It contains only [0-9a-f], as Telegram requires.
func WebhookSecret(botToken string) string {
	mac := hmac.New(sha256.New, []byte("webhook-secret"))
	mac.Write([]byte(botToken))
	return hex.EncodeToString(mac.Sum(nil))
}

// Connect sets up the bot's profile and how it receives updates:
//   - with a public HTTPS URL (deployed): webhook mode. Telegram posts updates to WebhookPath,
//     which also wakes the app on hosts that sleep when idle (Render).
//   - without (local dev): long polling, which runs until ctx is canceled.
//
// Only one of them can be active per bot token, so use a separate test bot for local development.
func Connect(ctx context.Context, api *bot.Bot, links *Links, botToken string) error {
	setUpProfile(ctx, api, links)
	if links.MiniAppEnabled() {
		url := links.PublicURL() + WebhookPath
		if _, err := api.SetWebhook(ctx, &bot.SetWebhookParams{
			URL:            url,
			SecretToken:    WebhookSecret(botToken),
			AllowedUpdates: []string{"message"},
		}); err != nil {
			return fmt.Errorf("set webhook: %w", err)
		}
		slog.Info("webhook mode: Telegram will deliver updates", "url", url)
		return nil
	}
	if _, err := api.DeleteWebhook(ctx, &bot.DeleteWebhookParams{}); err != nil {
		return fmt.Errorf("delete webhook: %w", err)
	}
	slog.Info("long polling mode (PUBLIC_URL not set, Mini App disabled)")
	go api.Start(ctx)
	return nil
}

// setUpProfile sets the command list, the menu button next to the input field (opens the Mini App)
// and the texts shown on the bot's profile and in an empty chat. Safe to repeat on every start.
func setUpProfile(ctx context.Context, api *bot.Bot, links *Links) {
	warn := func(method string, err error) {
		if err != nil {
			slog.Warn("could not apply "+method, "error", err)
		}
	}
	_, err := api.SetMyCommands(ctx, &bot.SetMyCommandsParams{Commands: []models.BotCommand{
		{Command: "start", Description: "🎅 Відкрити Таємного Миколая"},
	}})
	warn("setMyCommands", err)

	menu := models.InputMenuButton(&models.MenuButtonCommands{Type: models.MenuButtonTypeCommands})
	if links.MiniAppEnabled() {
		menu = &models.MenuButtonWebApp{
			Type:   models.MenuButtonTypeWebApp,
			Text:   "🎅 Відкрити",
			WebApp: models.WebAppInfo{URL: links.App()},
		}
	}
	_, err = api.SetChatMenuButton(ctx, &bot.SetChatMenuButtonParams{MenuButton: menu})
	warn("setChatMenuButton", err)

	_, err = api.SetMyShortDescription(ctx, &bot.SetMyShortDescriptionParams{
		ShortDescription: "🎅 Таємний Миколай для друзів, колег і родини: запрошення за посиланням і чесне жеребкування 🎁",
	})
	warn("setMyShortDescription", err)

	_, err = api.SetMyDescription(ctx, &bot.SetMyDescriptionParams{Description: `🎅 Таємний Миколай для друзів, колег і родини.

1️⃣ Створіть подію
2️⃣ Надішліть друзям посилання-запрошення
3️⃣ Проведіть жеребкування — кожен таємно дізнається, кому дарує подарунок 🎁

Натисніть «Start», щоб почати!`})
	warn("setMyDescription", err)
}
