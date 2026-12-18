package controllers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	tgmodels "github.com/go-telegram/bot/models"

	"github.com/olgmaks/secretsantabot/internal/config"
	"github.com/olgmaks/secretsantabot/internal/models"
	"github.com/olgmaks/secretsantabot/internal/services"
)

// BotController answers chat messages. All controls live in the Mini App, so the chat only answers
// with a welcome message and a button that opens it. Updates arrive from long polling (local)
// or from the WebhookController (deployed).
type BotController struct {
	telegram    *services.TelegramService
	secretSanta *services.SecretSantaService
	links       *services.LinkService
	texts       *services.TextMessageService
	creatorID   int64
}

// NewBotController creates the controller. Errors are reported to cfg.CreatorID unless it is 0.
func NewBotController(
	cfg config.Config,
	telegram *services.TelegramService,
	secretSanta *services.SecretSantaService,
	links *services.LinkService,
	texts *services.TextMessageService,
) *BotController {
	return &BotController{
		telegram:    telegram,
		secretSanta: secretSanta,
		links:       links,
		texts:       texts,
		creatorID:   cfg.CreatorID,
	}
}

// HandleUpdate processes one update. Errors and panics are logged and reported to the creator.
func (c *BotController) HandleUpdate(ctx context.Context, update *tgmodels.Update) {
	defer func() {
		if p := recover(); p != nil {
			c.reportError(ctx, update, fmt.Errorf("panic: %v", p))
		}
	}()
	if update.Message == nil || update.Message.Text == "" {
		return
	}
	if err := c.onText(ctx, update.Message); err != nil {
		c.reportError(ctx, update, err)
	}
}

func (c *BotController) reportError(ctx context.Context, update *tgmodels.Update, err error) {
	slog.Error("failed to handle update", "update", update.ID, "error", err)
	if c.creatorID != 0 {
		c.telegram.Send(ctx, c.creatorID, c.texts.BotError(err), nil)
	}
}

func (c *BotController) onText(ctx context.Context, msg *tgmodels.Message) error {
	if msg.Chat.Type != tgmodels.ChatTypePrivate {
		// Group chats: only react to commands, and point people to the private chat
		if strings.HasPrefix(msg.Text, "/") {
			c.telegram.Send(ctx, msg.Chat.ID, c.texts.PrivateOnly(), services.OpenBotButton(c.links.Bot()))
		}
		return nil
	}
	// Anything typed in the private chat: remember the user and offer the app.
	// An invite code after /start (t.me/<bot>?start=<code>) opens that event.
	if msg.From != nil {
		if _, err := c.secretSanta.WelcomeUser(ctx, userOf(msg.From)); err != nil {
			return err
		}
	}
	var payload string
	if fields := strings.Fields(msg.Text); len(fields) > 1 && fields[0] == "/start" {
		payload = fields[1]
	}
	text, buttons, err := c.welcome(ctx, payload)
	if err != nil {
		return err
	}
	c.telegram.Send(ctx, msg.Chat.ID, text, buttons)
	return nil
}

func (c *BotController) welcome(ctx context.Context, eventID string) (string, *tgmodels.InlineKeyboardMarkup, error) {
	if !c.links.MiniAppEnabled() {
		return c.texts.WelcomeNoApp(), nil, nil
	}
	if eventID != "" {
		// Invite link through the chat (t.me/<bot>?start=<code>): show the invitation itself
		e, err := c.secretSanta.Event(ctx, eventID)
		switch {
		case err == nil:
			label := "🎄 Відкрити подію"
			if e.IsOpen() {
				label = "🎁 Приєднатися"
			}
			return c.texts.Invitation(e), services.OpenAppButton(label, c.links.AppEvent(e.ID)), nil
		case !errors.Is(err, models.ErrNotFound):
			return "", nil, err
		}
	}
	return c.texts.Welcome(), services.OpenAppButton("🎅 Відкрити Таємного Миколая", c.links.App()), nil
}

// userOf converts a Telegram user.
func userOf(u *tgmodels.User) models.SecretSantaUser {
	return models.SecretSantaUser{
		ID:        u.ID,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Username:  u.Username,
	}
}
