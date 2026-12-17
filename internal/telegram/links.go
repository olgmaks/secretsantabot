package telegram

import (
	"net/url"
	"strings"
)

// Links builds every link the bot and the Mini App hand out.
type Links struct {
	publicURL   string
	botUsername string
	hasMainApp  func() bool
}

// NewLinks takes the app's public URL, the bot's username and whether the bot has a
// Main Mini App configured in BotFather (see MainAppStatus).
func NewLinks(publicURL, botUsername string, hasMainApp func() bool) *Links {
	return &Links{publicURL: strings.TrimRight(publicURL, "/"), botUsername: botUsername, hasMainApp: hasMainApp}
}

// MiniAppEnabled: Mini Apps need a public HTTPS URL; without it the bot works but shows no app buttons.
func (l *Links) MiniAppEnabled() bool { return strings.HasPrefix(l.publicURL, "https://") }

func (l *Links) PublicURL() string { return l.publicURL }

// App is the Mini App, opened from bot buttons.
func (l *Links) App() string { return l.publicURL + "/app" }

// AppEvent is the Mini App opened straight on an event.
func (l *Links) AppEvent(eventID string) string { return l.App() + "?event=" + eventID }

// Invite is an event's invite link. With a Main Mini App configured in BotFather it opens the app
// directly on the event's join screen (?startapp=); without one Telegram would drop that parameter,
// so the link goes through the chat instead (?start=) and the bot answers with a button that opens
// the event. Both kinds keep working if the setting changes later.
func (l *Links) Invite(eventID string) string {
	if l.hasMainApp() {
		return l.Bot() + "?startapp=" + eventID
	}
	return l.Bot() + "?start=" + eventID
}

// EventLink opens the event in the Mini App from message text, or is "" if there is no such link.
// Only Main Mini App links (?startapp=) open an app from plain text; web_app buttons are the only
// other way, and log messages deliberately have no buttons.
func (l *Links) EventLink(eventID string) string {
	if l.MiniAppEnabled() && l.hasMainApp() {
		return l.Bot() + "?startapp=" + eventID
	}
	return ""
}

func (l *Links) Bot() string { return "https://t.me/" + l.botUsername }

// ShareURL is Telegram's "share to chat" picker with a link and a message.
func ShareURL(link, text string) string {
	return "https://t.me/share/url?url=" + url.QueryEscape(link) + "&text=" + url.QueryEscape(text)
}
