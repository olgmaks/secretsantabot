package services

import (
	"net/url"
	"strings"

	"github.com/olgmaks/secretsantabot/internal/config"
)

// MainAppChecker reports whether the bot has a Main Mini App configured in BotFather.
// TelegramService implements it.
type MainAppChecker interface {
	HasMainApp() bool
}

// LinkService builds every link the bot and the Mini App hand out.
type LinkService struct {
	publicURL   string
	botUsername string
	telegram    MainAppChecker
}

// NewLinkService takes the app's public URL and the bot's username from the config, and asks
// telegram whether the bot has a Main Mini App.
func NewLinkService(
	cfg config.Config,
	telegram MainAppChecker,
) *LinkService {
	return &LinkService{
		publicURL:   strings.TrimRight(cfg.PublicURL, "/"),
		botUsername: cfg.BotUsername,
		telegram:    telegram,
	}
}

// MiniAppEnabled: Mini Apps need a public HTTPS URL; without it the bot works but shows no app buttons.
func (l *LinkService) MiniAppEnabled() bool { return strings.HasPrefix(l.publicURL, "https://") }

func (l *LinkService) PublicURL() string { return l.publicURL }

// App is the Mini App, opened from bot buttons.
func (l *LinkService) App() string { return l.publicURL + "/app" }

// AppEvent is the Mini App opened straight on an event.
func (l *LinkService) AppEvent(eventID string) string { return l.App() + "?event=" + eventID }

// Invite is an event's invite link. With a Main Mini App configured in BotFather it opens the app
// directly on the event's join screen (?startapp=); without one Telegram would drop that parameter,
// so the link goes through the chat instead (?start=) and the bot answers with a button that opens
// the event. Both kinds keep working if the setting changes later.
func (l *LinkService) Invite(eventID string) string {
	if l.telegram.HasMainApp() {
		return l.Bot() + "?startapp=" + eventID
	}
	return l.Bot() + "?start=" + eventID
}

// EventLink opens the event in the Mini App from message text, or is "" if there is no such link.
// Only Main Mini App links (?startapp=) open an app from plain text; web_app buttons are the only
// other way, and log messages deliberately have no buttons.
func (l *LinkService) EventLink(eventID string) string {
	if l.MiniAppEnabled() && l.telegram.HasMainApp() {
		return l.Bot() + "?startapp=" + eventID
	}
	return ""
}

// Bot is the private chat with the bot.
func (l *LinkService) Bot() string { return "https://t.me/" + l.botUsername }

// ShareURL is Telegram's "share to chat" picker with a link and a message.
func (l *LinkService) ShareURL(link, text string) string {
	return "https://t.me/share/url?url=" + url.QueryEscape(link) + "&text=" + url.QueryEscape(text)
}
