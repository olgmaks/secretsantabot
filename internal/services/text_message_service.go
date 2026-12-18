package services

import (
	"bytes"
	htmltemplate "html/template"
	"log/slog"
	"strconv"
	"strings"
	texttemplate "text/template"
	"unicode/utf8"

	"github.com/olgmaks/secretsantabot/internal/models"
	"github.com/olgmaks/secretsantabot/internal/views/messages"
)

// TextMessageService writes the bot's chat messages from the templates in views/messages
// (Telegram HTML; values are escaped by the templates) and the display helpers the Mini App
// views share. The chat is a log: each message records something that happened and never
// changes afterwards.
type TextMessageService struct {
	links *LinkService
	chat  *htmltemplate.Template // *.html: Telegram HTML messages
	plain *texttemplate.Template // *.txt: plain-text messages
}

func NewTextMessageService(links *LinkService) *TextMessageService {
	t := &TextMessageService{links: links}
	funcs := map[string]any{
		"name":         t.PlainName, // escaped by html/template
		"participants": t.Participants,
	}
	t.chat = htmltemplate.Must(htmltemplate.New("").Funcs(funcs).ParseFS(messages.Files, "*.html"))
	t.plain = texttemplate.Must(texttemplate.New("").Funcs(funcs).ParseFS(messages.Files, "*.txt"))
	return t
}

// ---------- chat: welcome ----------

func (t *TextMessageService) Welcome() string { return t.render("welcome.html", nil) }

func (t *TextMessageService) WelcomeNoApp() string { return t.render("welcome-no-app.html", nil) }

func (t *TextMessageService) PrivateOnly() string { return t.render("private-only.html", nil) }

func (t *TextMessageService) Invitation(e models.SecretSantaEvent) string {
	return t.render("invitation.html", map[string]any{"Event": e})
}

// BotError is the error report sent to the bot's creator.
func (t *TextMessageService) BotError(err error) string {
	return t.render("bot-error.html", map[string]any{"Error": err.Error()})
}

// ---------- chat: event log ----------

// Log messages have no buttons: the event name links into the Mini App when such a link
// exists (LinkService.EventLink), otherwise it is plain text and the chat's menu button opens the app.

func (t *TextMessageService) EventCreated(e models.SecretSantaEvent) string {
	return t.render("event-created.html", t.eventData(e, "Invite", t.links.Invite(e.ID)))
}

func (t *TextMessageService) YouJoined(e models.SecretSantaEvent) string {
	return t.render("you-joined.html", t.eventData(e))
}

func (t *TextMessageService) NewParticipant(e models.SecretSantaEvent, participant models.SecretSantaUser) string {
	return t.render("new-participant.html", t.eventData(e, "Participant", participant))
}

// YourReceiver is the secret message each participant gets. The receiver's name is under a spoiler.
func (t *TextMessageService) YourReceiver(
	e models.SecretSantaEvent,
	giver, receiver models.SecretSantaUser,
) string {
	return t.render("your-receiver.html", t.eventData(e, "Giver", giver, "Receiver", receiver))
}

func (t *TextMessageService) DrawSummary(
	e models.SecretSantaEvent,
	delivered int,
	notDelivered []models.SecretSantaUser,
) string {
	return t.render("draw-summary.html", t.eventData(e, "Delivered", delivered, "NotDelivered", notDelivered))
}

// Share is the message suggested when sharing an invite link (plain text, not HTML).
func (t *TextMessageService) Share(e models.SecretSantaEvent) string {
	var b bytes.Buffer
	if err := t.plain.ExecuteTemplate(&b, "share.txt", e); err != nil {
		slog.Error("could not render message", "template", "share.txt", "error", err)
	}
	return strings.TrimSpace(b.String())
}

// eventData is the data of an event message: the event, its link into the app
// (for the "event-ref" part) and extra key/value pairs.
func (t *TextMessageService) eventData(e models.SecretSantaEvent, keyValues ...any) map[string]any {
	data := map[string]any{"Event": e, "EventLink": t.links.EventLink(e.ID)}
	for i := 0; i+1 < len(keyValues); i += 2 {
		data[keyValues[i].(string)] = keyValues[i+1]
	}
	return data
}

// render executes a chat message template. The templates are embedded and tested, so an error
// here is a bug; it is logged and the message is empty.
func (t *TextMessageService) render(name string, data any) string {
	var b bytes.Buffer
	if err := t.chat.ExecuteTemplate(&b, name, data); err != nil {
		slog.Error("could not render message", "template", name, "error", err)
		return ""
	}
	return strings.TrimSpace(b.String())
}

// ---------- display helpers (also used by the Mini App views) ----------

// Participants formats a count: "1 учасник", "2 учасники", "5 учасників", "21 учасник", "11 учасників".
func (t *TextMessageService) Participants(n int) string {
	return strconv.Itoa(n) + " " + t.Plural(n, "учасник", "учасники", "учасників")
}

// Plural picks the Ukrainian plural form for n.
func (t *TextMessageService) Plural(n int, one, few, many string) string {
	if n < 0 {
		n = -n
	}
	mod100 := n % 100
	mod10 := mod100 % 10
	switch {
	case mod100 >= 11 && mod100 <= 14:
		return many
	case mod10 == 1:
		return one
	case mod10 >= 2 && mod10 <= 4:
		return few
	}
	return many
}

// Name is the escaped display name for chat messages: "Марія Петренко (@maria)".
func (t *TextMessageService) Name(u models.SecretSantaUser) string { return t.Esc(t.PlainName(u)) }

// PlainName is the unescaped display name (views escape on their own).
func (t *TextMessageService) PlainName(u models.SecretSantaUser) string {
	var parts []string
	if strings.TrimSpace(u.FirstName) != "" {
		parts = append(parts, u.FirstName)
	}
	if strings.TrimSpace(u.LastName) != "" {
		parts = append(parts, u.LastName)
	}
	name := strings.Join(parts, " ")
	switch {
	case u.Username != "" && name == "":
		return "@" + u.Username
	case u.Username != "":
		return name + " (@" + u.Username + ")"
	case name == "":
		return "Учасник " + strconv.FormatInt(u.ID, 10)
	}
	return name
}

// Initial is the first letter for avatar circles.
func (t *TextMessageService) Initial(u models.SecretSantaUser) string {
	name := strings.ReplaceAll(t.PlainName(u), "@", "")
	r, size := utf8.DecodeRuneInString(name)
	if size == 0 {
		return "?"
	}
	return strings.ToUpper(string(r))
}

var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

// Esc escapes text for Telegram HTML parse mode.
func (t *TextMessageService) Esc(s string) string { return htmlEscaper.Replace(s) }
