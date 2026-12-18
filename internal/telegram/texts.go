package telegram

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/olgmaks/secretsantabot/internal/model"
)

// Chat texts (Telegram HTML parse mode) and formatting helpers shared with the Mini App templates.
// The chat is a log: each message records something that happened and never changes afterwards.
// User-provided values are always escaped.

// ---------- chat: welcome ----------

func WelcomeText() string {
	return `🎅 <b>Таємний Миколай</b>

Обмін подарунками з друзями, колегами чи родиною:

1️⃣ Створіть подію
2️⃣ Надішліть друзям посилання-запрошення
3️⃣ Проведіть жеребкування — кожен <b>таємно</b> дізнається, кому дарує подарунок 🎁

Тут, у чаті, я повідомлятиму про все, що відбувається. А керувати подіями — у застосунку 👇`
}

func InvitationText(e model.SecretSantaEvent) string {
	if !e.IsOpen() {
		return "🔒 <b>Реєстрацію на «" + Esc(e.Title) + "» закрито</b>\n\nЖеребкування вже відбулося."
	}
	return "💌 <b>Вас запрошено на Таємного Миколая «" + Esc(e.Title) + "»!</b>\n\n" +
		"👑 Організатор: " + Name(e.Admin) + "\n" +
		"👥 Вже " + Participants(e.ParticipantCount()) + "\n\n" +
		"Натисніть кнопку нижче, щоб приєднатися 👇"
}

func WelcomeNoAppText() string {
	return "🎅 <b>Таємний Миколай</b>\n\nЗастосунок ще не налаштовано — спробуйте трохи пізніше."
}

func PrivateOnlyText() string {
	return "🎅 Я працюю в особистих повідомленнях — напишіть мені напряму 👇"
}

// ---------- chat: event log ----------

// Log messages have no buttons: the event name links into the Mini App when such a link
// exists (eventLink != ""), otherwise it is plain text and the chat's menu button opens the app.

func EventCreatedText(e model.SecretSantaEvent, eventLink, inviteLink string) string {
	return "🎉 <b>Подію " + eventRef(e, eventLink) + " створено!</b>\n\n" +
		"Надішліть друзям посилання-запрошення:\n" + Esc(inviteLink)
}

func YouJoinedText(e model.SecretSantaEvent, eventLink string) string {
	return "✅ Ви приєдналися до <b>" + eventRef(e, eventLink) + "</b>\n" +
		"👥 " + Participants(e.ParticipantCount()) + " · чекаємо на жеребкування"
}

func NewParticipantText(
	e model.SecretSantaEvent,
	eventLink string,
	participant model.SecretSantaUser,
) string {
	return "➕ Новий учасник у <b>" + eventRef(e, eventLink) + "</b>: " + Name(participant) + "\n" +
		"👥 " + Participants(e.ParticipantCount())
}

// YourReceiverText is the secret message each participant gets. The receiver's name is under a spoiler.
func YourReceiverText(
	e model.SecretSantaEvent,
	eventLink string,
	giver, receiver model.SecretSantaUser,
) string {
	greeting := giver.FirstName
	if greeting == "" {
		greeting = "Привіт"
	}
	return "🎅 <b>" + Esc(greeting) + ", жеребкування " + eventRef(e, eventLink) + " відбулося!</b>\n\n" +
		"Ви — Таємний Миколай для:\n" +
		"<tg-spoiler>🎁 <b>" + Name(receiver) + "</b></tg-spoiler>\n\n" +
		"<i>Торкніться, щоб побачити. Тссс… це секрет 🤫</i>"
}

func DrawSummaryText(
	e model.SecretSantaEvent,
	eventLink string,
	delivered int,
	notDelivered []model.SecretSantaUser,
) string {
	var b strings.Builder
	b.WriteString("🎲 <b>Жеребкування " + eventRef(e, eventLink) + " проведено</b>\n")
	b.WriteString("📬 Надіслано " + strconv.Itoa(delivered) + " з " + strconv.Itoa(e.ParticipantCount()))
	if len(notDelivered) > 0 {
		names := make([]string, len(notDelivered))
		for i, u := range notDelivered {
			names[i] = Name(u)
		}
		b.WriteString("\n\n⚠️ Не вдалося написати: " + strings.Join(names, ", ") +
			"\nВони побачать результат у застосунку.")
	}
	return b.String()
}

// eventRef is «Title», as a link into the app when one is given.
func eventRef(e model.SecretSantaEvent, eventLink string) string {
	title := "«" + Esc(e.Title) + "»"
	if eventLink == "" {
		return title
	}
	return `<a href="` + Esc(eventLink) + `">` + title + "</a>"
}

// ShareText is the message suggested when sharing an invite link (plain text, not HTML).
func ShareText(e model.SecretSantaEvent) string {
	return "🎅 Запрошую тебе на Таємного Миколая «" + e.Title + "»! Відкрий посилання, щоб приєднатися 🎁"
}

// ---------- helpers (also used from the Mini App templates) ----------

// Participants formats a count: "1 учасник", "2 учасники", "5 учасників", "21 учасник", "11 учасників".
func Participants(n int) string {
	return strconv.Itoa(n) + " " + Plural(n, "учасник", "учасники", "учасників")
}

// Plural picks the Ukrainian plural form for n.
func Plural(n int, one, few, many string) string {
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
func Name(u model.SecretSantaUser) string { return Esc(PlainName(u)) }

// PlainName is the unescaped display name (templates escape on their own).
func PlainName(u model.SecretSantaUser) string {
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
func Initial(u model.SecretSantaUser) string {
	name := strings.ReplaceAll(PlainName(u), "@", "")
	r, size := utf8.DecodeRuneInString(name)
	if size == 0 {
		return "?"
	}
	return strings.ToUpper(string(r))
}

var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

// Esc escapes text for Telegram HTML parse mode.
func Esc(s string) string { return htmlEscaper.Replace(s) }
