package controllers

import (
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"

	tgmodels "github.com/go-telegram/bot/models"

	"github.com/olgmaks/secretsantabot/internal/services"
)

// maxUpdateSize limits webhook bodies; text updates are a few kilobytes.
const maxUpdateSize = 1 << 20

// WebhookController receives updates from Telegram in webhook mode. Telegram sends the secret
// configured in setWebhook in a header, so nobody else can post fake updates.
type WebhookController struct {
	secret   string
	onUpdate services.UpdateHandler
}

// NewWebhookController checks updates against the telegram webhook secret and passes them to bot.
func NewWebhookController(telegram *services.TelegramService, bot *BotController) *WebhookController {
	return &WebhookController{secret: telegram.WebhookSecret(), onUpdate: bot.HandleUpdate}
}

// Receive handles one update posted by Telegram.
func (c *WebhookController) Receive(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
	if subtle.ConstantTimeCompare([]byte(token), []byte(c.secret)) != 1 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var update tgmodels.Update
	body := http.MaxBytesReader(w, r.Body, maxUpdateSize)
	if err := json.NewDecoder(body).Decode(&update); err != nil {
		// Always acknowledge, otherwise Telegram keeps re-sending the same broken update
		slog.Error("could not decode webhook update", "error", err)
		return
	}
	c.onUpdate(r.Context(), &update)
}
