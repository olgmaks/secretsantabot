// Package telegram is the bot's chat side: the messages it sends, the links it hands out,
// and how it answers what users type.
package telegram

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/olgmaks/secretsantabot/internal/model"
	"github.com/olgmaks/secretsantabot/internal/santa"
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
	if buttons != nil {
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

// ChatLog posts what happened in the Mini App into the users' chats with the bot: a compact log
// without buttons. The event name links back into the app where possible (see Links.EventLink),
// and the chat's menu button always opens it.
type ChatLog struct {
	sender *Sender
	links  *Links
}

func NewChatLog(sender *Sender, links *Links) *ChatLog { return &ChatLog{sender: sender, links: links} }

func (c *ChatLog) EventCreated(ctx context.Context, e *model.Event) {
	c.sender.Send(ctx, e.Admin.ID, EventCreatedText(e, c.links.EventLink(e.ID), c.links.Invite(e.ID)), nil)
}

func (c *ChatLog) Joined(ctx context.Context, e *model.Event, participant model.User) {
	link := c.links.EventLink(e.ID)
	c.sender.Send(ctx, participant.ID, YouJoinedText(e, link), nil)
	if !e.IsAdmin(participant.ID) {
		c.sender.Send(ctx, e.Admin.ID, NewParticipantText(e, link, participant), nil)
	}
}

// Drawn sends everyone their receiver and the organiser a summary. It returns the participants
// who could not be messaged (for example, they never allowed the bot to write).
func (c *ChatLog) Drawn(ctx context.Context, r model.DrawResult) []model.User {
	e := r.Event
	link := c.links.EventLink(e.ID)
	var notDelivered []model.User
	for _, p := range r.Pairs {
		if !c.sender.Send(ctx, p.Giver.ID, YourReceiverText(e, link, p.Giver, p.Receiver), nil) {
			notDelivered = append(notDelivered, p.Giver)
		}
	}
	delivered := len(r.Pairs) - len(notDelivered)
	c.sender.Send(ctx, e.Admin.ID, DrawSummaryText(e, link, delivered, notDelivered), nil)
	return notDelivered
}

// MainAppStatus tells whether the bot has a Main Mini App configured in BotFather
// (Bot Settings → Configure Mini App). Only then do t.me/<bot>?startapp=<code> links open
// the app; otherwise Telegram silently opens the plain chat and drops the code. The answer
// is cached briefly, so enabling it in BotFather takes effect without a restart.
type MainAppStatus struct {
	api *bot.Bot
	ttl time.Duration

	mu        sync.Mutex
	enabled   bool
	checkedAt time.Time
}

func NewMainAppStatus(api *bot.Bot) *MainAppStatus {
	return &MainAppStatus{api: api, ttl: 5 * time.Minute}
}

// Enabled reports the cached status, refreshing it with getMe when it is stale.
func (m *MainAppStatus) Enabled() bool {
	m.mu.Lock()
	if time.Since(m.checkedAt) <= m.ttl {
		defer m.mu.Unlock()
		return m.enabled
	}
	m.checkedAt = time.Now() // other callers keep the cached answer while this one asks Telegram
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	me, err := m.api.GetMe(ctx)

	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		slog.Warn("could not check the bot's Main Mini App", "error", err)
		return m.enabled
	}
	if me.HasMainWebApp != m.enabled {
		if me.HasMainWebApp {
			slog.Info("Main Mini App is configured: invite links open the app directly")
		} else {
			slog.Info("no Main Mini App configured in BotFather: invite links go through the chat")
		}
	}
	m.enabled = me.HasMainWebApp
	return m.enabled
}

// Handler answers chat messages. All controls live in the Mini App, so the chat only answers
// with a welcome message and a button that opens it. Updates arrive from long polling (local)
// or from the webhook (deployed).
type Handler struct {
	sender    *Sender
	service   *santa.Service
	links     *Links
	creatorID int64
}

func NewHandler(sender *Sender, service *santa.Service, links *Links, creatorID int64) *Handler {
	return &Handler{sender: sender, service: service, links: links, creatorID: creatorID}
}

// HandleUpdate processes one update. Errors are logged and reported to the bot's creator.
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

// Polling adapts HandleUpdate to the library's handler signature.
func (h *Handler) Polling(ctx context.Context, _ *bot.Bot, update *models.Update) {
	h.HandleUpdate(ctx, update)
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
		if err != nil {
			return "", nil, err
		}
		if e != nil {
			label := "🎄 Відкрити подію"
			if e.IsOpen() {
				label = "🎁 Приєднатися"
			}
			return InvitationText(e), openAppButton(label, h.links.AppEvent(e.ID)), nil
		}
	}
	return WelcomeText(), openAppButton("🎅 Відкрити Таємного Миколая", h.links.App()), nil
}

// UserOf converts a Telegram user.
func UserOf(u *models.User) model.User {
	return model.User{ID: u.ID, FirstName: u.FirstName, LastName: u.LastName, Username: u.Username}
}
