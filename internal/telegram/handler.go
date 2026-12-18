package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/go-telegram/bot/models"

	"github.com/olgmaks/secretsantabot/internal/model"
	"github.com/olgmaks/secretsantabot/internal/santa"
)

// Handler answers chat messages. All controls live in the Mini App, so the chat only answers
// with a welcome message and a button that opens it. Updates arrive from long polling (local)
// or from the webhook (deployed).
type Handler struct {
	sender    *Sender
	service   *santa.Service
	links     *Links
	creatorID int64
}

// NewHandler creates a handler. Errors are reported to creatorID unless it is 0.
func NewHandler(sender *Sender, service *santa.Service, links *Links, creatorID int64) *Handler {
	return &Handler{sender: sender, service: service, links: links, creatorID: creatorID}
}

// HandleUpdate processes one update. Errors and panics are logged and reported to the creator.
func (h *Handler) HandleUpdate(ctx context.Context, update *models.Update) {
	defer func() {
		if p := recover(); p != nil {
			h.reportError(ctx, update, fmt.Errorf("panic: %v", p))
		}
	}()
	if update.Message == nil || update.Message.Text == "" {
		return
	}
	if err := h.onText(ctx, update.Message); err != nil {
		h.reportError(ctx, update, err)
	}
}

func (h *Handler) reportError(ctx context.Context, update *models.Update, err error) {
	slog.Error("failed to handle update", "update", update.ID, "error", err)
	if h.creatorID != 0 {
		h.sender.Send(ctx, h.creatorID, "⚠️ <b>Bot error</b>\n<code>"+Esc(err.Error())+"</code>", nil)
	}
}

func (h *Handler) onText(ctx context.Context, msg *models.Message) error {
	if msg.Chat.Type != models.ChatTypePrivate {
		// Group chats: only react to commands, and point people to the private chat
		if strings.HasPrefix(msg.Text, "/") {
			h.sender.Send(ctx, msg.Chat.ID, PrivateOnlyText(), openBotButton(h.links.Bot()))
		}
		return nil
	}
	// Anything typed in the private chat: remember the user and offer the app.
	// An invite code after /start (t.me/<bot>?start=<code>) opens that event.
	if msg.From != nil {
		if _, err := h.service.WelcomeUser(ctx, UserOf(msg.From)); err != nil {
			return err
		}
	}
	var payload string
	if fields := strings.Fields(msg.Text); len(fields) > 1 && fields[0] == "/start" {
		payload = fields[1]
	}
	text, buttons, err := h.welcome(ctx, payload)
	if err != nil {
		return err
	}
	h.sender.Send(ctx, msg.Chat.ID, text, buttons)
	return nil
}

func (h *Handler) welcome(ctx context.Context, eventID string) (string, *models.InlineKeyboardMarkup, error) {
	if !h.links.MiniAppEnabled() {
		return WelcomeNoAppText(), nil, nil
	}
	if eventID != "" {
		// Invite link through the chat (t.me/<bot>?start=<code>): show the invitation itself
		e, err := h.service.Event(ctx, eventID)
		switch {
		case err == nil:
			label := "🎄 Відкрити подію"
			if e.IsOpen() {
				label = "🎁 Приєднатися"
			}
			return InvitationText(e), openAppButton(label, h.links.AppEvent(e.ID)), nil
		case !errors.Is(err, model.ErrNotFound):
			return "", nil, err
		}
	}
	return WelcomeText(), openAppButton("🎅 Відкрити Таємного Миколая", h.links.App()), nil
}

// UserOf converts a Telegram user.
func UserOf(u *models.User) model.SecretSantaUser {
	return model.SecretSantaUser{ID: u.ID, FirstName: u.FirstName, LastName: u.LastName, Username: u.Username}
}
