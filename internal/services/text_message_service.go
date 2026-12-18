package services

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/olgmaks/secretsantabot/internal/models"
)

// TextMessageService writes the bot's chat messages (Telegram HTML parse mode) and the display
// helpers the Mini App views share. The chat is a log: each message records something that
// happened and never changes afterwards. User-provided values are always escaped.
type TextMessageService struct {
	links *LinkService
}

func NewTextMessageService(links *LinkService) *TextMessageService {
	return &TextMessageService{links: links}
}

// ---------- chat: welcome ----------

func (t *TextMessageService) Welcome() string {
	return `🎅 <b>Таємний Миколай</b>

Обмін подарунками з друзями, колегами чи родиною:

1️⃣ Створіть подію
2️⃣ Надішліть друзям посилання-запрошення
3️⃣ Проведіть жеребкування — кожен <b>таємно</b> дізнається, кому дарує подарунок 🎁

Тут, у чаті, я повідомлятиму про все, що відбувається. А керувати подіями — у застосунку 👇`
}

func (t *TextMessageService) Invitation(e models.SecretSantaEvent) string {
	if !e.IsOpen() {
		return "🔒 <b>Реєстрацію на «" + t.Esc(e.Title) + "» закрито</b>\n\nЖеребкування вже відбулося."
	}
	return "💌 <b>Вас запрошено на Таємного Миколая «" + t.Esc(e.Title) + "»!</b>\n\n" +
		"👑 Організатор: " + t.Name(e.Admin) + "\n" +
		"👥 Вже " + t.Participants(e.ParticipantCount()) + "\n\n" +
		"Натисніть кнопку нижче, щоб приєднатися 👇"
}

func (t *TextMessageService) WelcomeNoApp() string {
	return "🎅 <b>Таємний Миколай</b>\n\nЗастосунок ще не налаштовано — спробуйте трохи пізніше."
}

func (t *TextMessageService) PrivateOnly() string {
	return "🎅 Я працюю в особистих повідомленнях — напишіть мені напряму 👇"
}

// BotError is the error report sent to the bot's creator.
func (t *TextMessageService) BotError(err error) string {
	return "⚠️ <b>Bot error</b>\n<code>" + t.Esc(err.Error()) + "</code>"
}

// ---------- chat: event log ----------

// Log messages have no buttons: the event name links into the Mini App when such a link
// exists (LinkService.EventLink), otherwise it is plain text and the chat's menu button opens the app.

func (t *TextMessageService) EventCreated(e models.SecretSantaEvent) string {
	return "🎉 <b>Подію " + t.eventRef(e) + " створено!</b>\n\n" +
		"Надішліть друзям посилання-запрошення:\n" + t.Esc(t.links.Invite(e.ID))
}

func (t *TextMessageService) YouJoined(e models.SecretSantaEvent) string {
	return "✅ Ви приєдналися до <b>" + t.eventRef(e) + "</b>\n" +
		"👥 " + t.Participants(e.ParticipantCount()) + " · чекаємо на жеребкування"
}

func (t *TextMessageService) NewParticipant(e models.SecretSantaEvent, participant models.SecretSantaUser) string {
	return "➕ Новий учасник у <b>" + t.eventRef(e) + "</b>: " + t.Name(participant) + "\n" +
		"👥 " + t.Participants(e.ParticipantCount())
}

// YourReceiver is the secret message each participant gets. The receiver's name is under a spoiler.
func (t *TextMessageService) YourReceiver(
	e models.SecretSantaEvent,
	giver, receiver models.SecretSantaUser,
) string {
	greeting := giver.FirstName
	if greeting == "" {
		greeting = "Привіт"
	}
	return "🎅 <b>" + t.Esc(greeting) + ", жеребкування " + t.eventRef(e) + " відбулося!</b>\n\n" +
		"Ви — Таємний Миколай для:\n" +
		"<tg-spoiler>🎁 <b>" + t.Name(receiver) + "</b></tg-spoiler>\n\n" +
		"<i>Торкніться, щоб побачити. Тссс… це секрет 🤫</i>"
}

func (t *TextMessageService) DrawSummary(
	e models.SecretSantaEvent,
	delivered int,
	notDelivered []models.SecretSantaUser,
) string {
	var b strings.Builder
	b.WriteString("🎲 <b>Жеребкування " + t.eventRef(e) + " проведено</b>\n")
	b.WriteString("📬 Надіслано " + strconv.Itoa(delivered) + " з " + strconv.Itoa(e.ParticipantCount()))
	if len(notDelivered) > 0 {
		names := make([]string, len(notDelivered))
		for i, u := range notDelivered {
			names[i] = t.Name(u)
		}
		b.WriteString("\n\n⚠️ Не вдалося написати: " + strings.Join(names, ", ") +
			"\nВони побачать результат у застосунку.")
	}
	return b.String()
}

// eventRef is «Title», as a link into the app when there is one.
func (t *TextMessageService) eventRef(e models.SecretSantaEvent) string {
	title := "«" + t.Esc(e.Title) + "»"
	link := t.links.EventLink(e.ID)
	if link == "" {
		return title
	}
	return `<a href="` + t.Esc(link) + `">` + title + "</a>"
}

// Share is the message suggested when sharing an invite link (plain text, not HTML).
func (t *TextMessageService) Share(e models.SecretSantaEvent) string {
	return "🎅 Запрошую тебе на Таємного Миколая «" + e.Title + "»! Відкрий посилання, щоб приєднатися 🎁"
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
