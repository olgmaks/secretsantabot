// Package telegram is the bot's chat side: the messages it sends, the links it hands out,
// and how it answers what users type.
package telegram

import (
	"context"
	"log/slog"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Sender sends chat messages. Failures are logged and reported as false, never returned,
// so one undeliverable message doesn't break a whole flow.
type Sender struct {
	api *bot.Bot
}

func NewSender(api *bot.Bot) *Sender { return &Sender{api: api} }

// Send posts HTML text with optional inline buttons and reports whether it was delivered.
func (s *Sender) Send(ctx context.Context, chatID int64, html string, buttons *models.InlineKeyboardMarkup) bool {
	params := &bot.SendMessageParams{
		ChatID:             chatID,
		Text:               html,
		ParseMode:          models.ParseModeHTML,
		LinkPreviewOptions: &models.LinkPreviewOptions{IsDisabled: bot.True()},
	}
	if buttons != nil { // a nil *InlineKeyboardMarkup in the interface field would still be sent
		params.ReplyMarkup = buttons
	}
	if _, err := s.api.SendMessage(ctx, params); err != nil {
		slog.Warn("could not send message", "chat", chatID, "error", err)
		return false
	}
	return true
}

// openAppButton opens the Mini App at url (web_app buttons work in private chats only).
func openAppButton(text, url string) *models.InlineKeyboardMarkup {
	return &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{
		{Text: text, WebApp: &models.WebAppInfo{URL: url}, Style: "primary"},
	}}}
}

func openBotButton(botURL string) *models.InlineKeyboardMarkup {
	return &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{
		{Text: "💬 Написати боту", URL: botURL},
	}}}
}
