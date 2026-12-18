package services

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/go-telegram/bot"
	tgmodels "github.com/go-telegram/bot/models"

	"github.com/olgmaks/secretsantabot/internal/config"
)

// WebhookPath is where Telegram posts updates in webhook mode.
const WebhookPath = "/telegram/webhook"

// mainAppTTL is how long the Main Mini App status is cached.
const mainAppTTL = 5 * time.Minute

// UpdateHandler processes one Telegram update.
type UpdateHandler func(ctx context.Context, update *tgmodels.Update)

// TelegramService talks to the Telegram Bot API: it sends messages, sets up the bot's profile
// and webhook, long-polls for updates, and knows whether a Main Mini App is configured.
type TelegramService struct {
	api      *bot.Bot
	token    string
	onUpdate UpdateHandler

	mu               sync.Mutex
	hasMainApp       bool
	mainAppCheckedAt time.Time
}

// NewTelegramService creates the Bot API client for the bot token in cfg. It talks to
// cfg.TelegramAPIURL when set (a self-hosted Bot API server or a test server).
func NewTelegramService(cfg config.Config) (*TelegramService, error) {
	token := cfg.BotToken
	t := &TelegramService{token: token}
	opts := []bot.Option{
		bot.WithSkipGetMe(),
		bot.WithDefaultHandler(func(ctx context.Context, _ *bot.Bot, u *tgmodels.Update) {
			if t.onUpdate != nil {
				t.onUpdate(ctx, u)
			}
		}),
	}
	if cfg.TelegramAPIURL != "" {
		opts = append(opts, bot.WithServerURL(cfg.TelegramAPIURL))
	}
	api, err := bot.New(token, opts...)
	if err != nil {
		return nil, fmt.Errorf("telegram client: %w", err)
	}
	t.api = api
	return t, nil
}

// NewMainAppChecker returns telegram as the MainAppChecker the LinkService asks.
func NewMainAppChecker(telegram *TelegramService) MainAppChecker { return telegram }

// OnUpdate sets who handles updates received by Poll. Call it before Poll.
func (t *TelegramService) OnUpdate(h UpdateHandler) { t.onUpdate = h }

// Send posts HTML text with optional inline buttons and reports whether it was delivered.
// Failures are logged, never returned, so one undeliverable message doesn't break a whole flow.
func (t *TelegramService) Send(
	ctx context.Context,
	chatID int64,
	html string,
	buttons *tgmodels.InlineKeyboardMarkup,
) bool {
	params := &bot.SendMessageParams{
		ChatID:             chatID,
		Text:               html,
		ParseMode:          tgmodels.ParseModeHTML,
		LinkPreviewOptions: &tgmodels.LinkPreviewOptions{IsDisabled: bot.True()},
	}
	if buttons != nil { // a nil *InlineKeyboardMarkup in the interface field would still be sent
		params.ReplyMarkup = buttons
	}
	if _, err := t.api.SendMessage(ctx, params); err != nil {
		slog.Warn("could not send message", "chat", chatID, "error", err)
		return false
	}
	return true
}

// HasMainApp tells whether the bot has a Main Mini App configured in BotFather
// (Bot Settings → Configure Mini App). Only then do t.me/<bot>?startapp=<code> links open
// the app; otherwise Telegram silently opens the plain chat and drops the code. The answer
// is cached briefly, so enabling it in BotFather takes effect without a restart.
func (t *TelegramService) HasMainApp() bool {
	t.mu.Lock()
	if time.Since(t.mainAppCheckedAt) <= mainAppTTL {
		defer t.mu.Unlock()
		return t.hasMainApp
	}
	t.mainAppCheckedAt = time.Now() // other callers keep the cached answer while this one asks Telegram
	t.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	me, err := t.api.GetMe(ctx)

	t.mu.Lock()
	defer t.mu.Unlock()
	if err != nil {
		slog.Warn("could not check the bot's Main Mini App", "error", err)
		return t.hasMainApp
	}
	if me.HasMainWebApp != t.hasMainApp {
		if me.HasMainWebApp {
			slog.Info("Main Mini App is configured: invite links open the app directly")
		} else {
			slog.Info("no Main Mini App configured in BotFather: invite links go through the chat")
		}
	}
	t.hasMainApp = me.HasMainWebApp
	return t.hasMainApp
}

// Setup sets up the bot's profile and how it receives updates:
//   - with a public HTTPS URL (deployed): webhook mode. Telegram posts updates to WebhookPath,
//     which also wakes the app on hosts that sleep when idle (Render).
//   - without (local dev): the webhook is removed, so the app can Poll.
//
// Only one of them can be active per bot token, so use a separate test bot for local development.
func (t *TelegramService) Setup(ctx context.Context, links *LinkService) error {
	t.setUpProfile(ctx, links)
	if links.MiniAppEnabled() {
		url := links.PublicURL() + WebhookPath
		if _, err := t.api.SetWebhook(ctx, &bot.SetWebhookParams{
			URL:            url,
			SecretToken:    t.WebhookSecret(),
			AllowedUpdates: []string{"message"},
		}); err != nil {
			return fmt.Errorf("set webhook: %w", err)
		}
		slog.Info("webhook mode: Telegram will deliver updates", "url", url)
		return nil
	}
	if _, err := t.api.DeleteWebhook(ctx, &bot.DeleteWebhookParams{}); err != nil {
		return fmt.Errorf("delete webhook: %w", err)
	}
	return nil
}

// Poll receives updates by long polling and passes them to the OnUpdate handler until ctx is canceled.
func (t *TelegramService) Poll(ctx context.Context) {
	t.api.Start(ctx)
}

// Run connects to Telegram, retrying while it is unreachable so a network hiccup at startup
// doesn't leave the bot deaf; the Mini App works meanwhile. In webhook mode it then returns;
// without a public URL it long-polls for updates until ctx is canceled.
func (t *TelegramService) Run(ctx context.Context, links *LinkService) {
	for delay := 2 * time.Second; ; delay = min(2*delay, 5*time.Minute) {
		err := t.Setup(ctx, links)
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
	if !links.MiniAppEnabled() {
		slog.Info("long polling mode (PUBLIC_URL not set, Mini App disabled)")
		t.Poll(ctx)
	}
}

// WebhookSecret is the secret Telegram sends with webhook updates.
func (t *TelegramService) WebhookSecret() string { return WebhookSecret(t.token) }

// WebhookSecret is derived from the bot token, so no extra setting is needed.
// It contains only [0-9a-f], as Telegram requires.
func WebhookSecret(botToken string) string {
	mac := hmac.New(sha256.New, []byte("webhook-secret"))
	mac.Write([]byte(botToken))
	return hex.EncodeToString(mac.Sum(nil))
}

// setUpProfile sets the command list, the menu button next to the input field (opens the Mini App)
// and the texts shown on the bot's profile and in an empty chat. Safe to repeat on every start.
func (t *TelegramService) setUpProfile(ctx context.Context, links *LinkService) {
	warn := func(method string, err error) {
		if err != nil {
			slog.Warn("could not apply "+method, "error", err)
		}
	}
	_, err := t.api.SetMyCommands(ctx, &bot.SetMyCommandsParams{Commands: []tgmodels.BotCommand{
		{Command: "start", Description: "🎅 Відкрити Таємного Миколая"},
	}})
	warn("setMyCommands", err)

	menu := tgmodels.InputMenuButton(&tgmodels.MenuButtonCommands{Type: tgmodels.MenuButtonTypeCommands})
	if links.MiniAppEnabled() {
		menu = &tgmodels.MenuButtonWebApp{
			Type:   tgmodels.MenuButtonTypeWebApp,
			Text:   "🎅 Відкрити",
			WebApp: tgmodels.WebAppInfo{URL: links.App()},
		}
	}
	_, err = t.api.SetChatMenuButton(ctx, &bot.SetChatMenuButtonParams{MenuButton: menu})
	warn("setChatMenuButton", err)

	_, err = t.api.SetMyShortDescription(ctx, &bot.SetMyShortDescriptionParams{
		ShortDescription: "🎅 Таємний Миколай для друзів, колег і родини: запрошення за посиланням і чесне жеребкування 🎁",
	})
	warn("setMyShortDescription", err)

	_, err = t.api.SetMyDescription(ctx, &bot.SetMyDescriptionParams{Description: `🎅 Таємний Миколай для друзів, колег і родини.

1️⃣ Створіть подію
2️⃣ Надішліть друзям посилання-запрошення
3️⃣ Проведіть жеребкування — кожен таємно дізнається, кому дарує подарунок 🎁

Натисніть «Start», щоб почати!`})
	warn("setMyDescription", err)
}

// OpenAppButton opens the Mini App at url (web_app buttons work in private chats only).
func OpenAppButton(text, url string) *tgmodels.InlineKeyboardMarkup {
	return &tgmodels.InlineKeyboardMarkup{InlineKeyboard: [][]tgmodels.InlineKeyboardButton{{
		{Text: text, WebApp: &tgmodels.WebAppInfo{URL: url}, Style: "primary"},
	}}}
}

// OpenBotButton opens the private chat with the bot.
func OpenBotButton(botURL string) *tgmodels.InlineKeyboardMarkup {
	return &tgmodels.InlineKeyboardMarkup{InlineKeyboard: [][]tgmodels.InlineKeyboardButton{{
		{Text: "💬 Написати боту", URL: botURL},
	}}}
}
