package services_test

import (
	"strings"
	"testing"

	"github.com/olgmaks/secretsantabot/internal/config"
	"github.com/olgmaks/secretsantabot/internal/models"
	"github.com/olgmaks/secretsantabot/internal/services"
)

// texts returns the service for bot "bot"; with a Main Mini App, event names link into the app.
func texts(mainApp bool) *services.TextMessageService {
	return textsFor("bot", mainApp)
}

func textsFor(botUsername string, hasMainApp bool) *services.TextMessageService {
	cfg := config.Config{PublicURL: "https://santa.example.com", BotUsername: botUsername}
	links := services.NewLinkService(cfg, mainApp(hasMainApp))
	return services.NewTextMessageService(links)
}

func TestUkrainianPlurals(t *testing.T) {
	cases := map[int]string{
		0: "0 учасників", 1: "1 учасник", 2: "2 учасники", 4: "4 учасники", 5: "5 учасників",
		11: "11 учасників", 12: "12 учасників", 14: "14 учасників", 21: "21 учасник",
		22: "22 учасники", 25: "25 учасників", 101: "101 учасник", 111: "111 учасників",
	}
	for n, want := range cases {
		if got := texts(false).Participants(n); got != want {
			t.Errorf("Participants(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestEsc(t *testing.T) {
	if got := texts(false).Esc(`<b>Tom & "Jerry"</b>`); got != "&lt;b&gt;Tom &amp; &quot;Jerry&quot;&lt;/b&gt;" {
		t.Errorf("Esc = %q", got)
	}
	if texts(false).Esc("") != "" {
		t.Error("Esc of empty")
	}
}

func TestDisplayNames(t *testing.T) {
	cases := []struct {
		u    models.SecretSantaUser
		want string
	}{
		{
			models.SecretSantaUser{ID: 1, FirstName: "Марія", LastName: "Петренко", Username: "maria"},
			"Марія Петренко (@maria)",
		},
		{models.SecretSantaUser{ID: 2, FirstName: "Іван"}, "Іван"},
		{models.SecretSantaUser{ID: 3, Username: "ghost"}, "@ghost"},
		{models.SecretSantaUser{ID: 4}, "Учасник 4"},
		{models.SecretSantaUser{ID: 5, FirstName: "  ", LastName: "Коваль"}, "Коваль"},
	}
	for _, c := range cases {
		if got := texts(false).PlainName(c.u); got != c.want {
			t.Errorf("PlainName(%+v) = %q, want %q", c.u, got, c.want)
		}
	}
	if got := texts(false).Name(models.SecretSantaUser{ID: 5, FirstName: "<script>"}); got != "&lt;script&gt;" {
		t.Errorf("Name = %q", got)
	}
}

func TestInitials(t *testing.T) {
	cases := map[string]models.SecretSantaUser{
		"М": {ID: 1, FirstName: "марія"},
		"G": {ID: 2, Username: "ghost"},
		"🎅": {ID: 3, FirstName: "🎅 Санта"},
		"У": {ID: 4},
	}
	for want, u := range cases {
		if got := texts(false).Initial(u); got != want {
			t.Errorf("Initial(%+v) = %q, want %q", u, got, want)
		}
	}
}

func event(
	title string,
	admin models.SecretSantaUser,
	participants ...models.SecretSantaUser,
) models.SecretSantaEvent {
	ids := make([]int64, len(participants))
	for i, p := range participants {
		ids[i] = p.ID
	}
	return models.SecretSantaEvent{ID: "CODE123456", Title: title, Admin: admin, Participants: participants,
		ParticipantIDs: ids, Status: models.StatusOpen}
}

func TestChatLogEscapesUserInput(t *testing.T) {
	admin := models.SecretSantaUser{ID: 1, FirstName: "Олена"}
	guest := models.SecretSantaUser{ID: 2, FirstName: "<i>Hacker</i>"}
	e := event("Офіс <2026>", admin, admin, guest)
	if s := texts(false).EventCreated(e); !strings.Contains(s, "«Офіс &lt;2026&gt;»") {
		t.Error(s)
	}
	s := texts(false).NewParticipant(e, guest)
	if !strings.Contains(s, "&lt;i&gt;Hacker&lt;/i&gt;") || !strings.Contains(s, "2 учасники") {
		t.Error(s)
	}
}

func TestEventNameLinksIntoTheAppWhenPossible(t *testing.T) {
	admin := models.SecretSantaUser{ID: 1, FirstName: "Олена"}
	e := event("Офіс <2026>", admin, admin)
	link := `<a href="https://t.me/bot?startapp=CODE123456">«Офіс &lt;2026&gt;»</a>`
	if s := texts(true).YouJoined(e); !strings.Contains(s, "<b>"+link+"</b>") {
		t.Error(s)
	}
	if s := texts(false).YouJoined(e); !strings.Contains(s, "<b>«Офіс &lt;2026&gt;»</b>") || strings.Contains(s, "<a ") {
		t.Error("no Main Mini App, no link:", s)
	}
	if s := texts(false).EventCreated(e); strings.Contains(s, "<a ") || !strings.Contains(s, "?start=CODE123456") {
		t.Error("invite through the chat without a Main Mini App:", s)
	}
	if s := textsFor("b&t", true).YouJoined(e); !strings.Contains(s, `href="https://t.me/b&amp;t?startapp=CODE123456"`) {
		t.Error("link is escaped:", s)
	}
}

func TestShareTextIsPlain(t *testing.T) {
	admin := models.SecretSantaUser{ID: 1}
	if s := texts(true).Share(event("Офіс <2026>", admin, admin)); !strings.Contains(s, "«Офіс <2026>»") {
		t.Error("share text is plain text, not HTML:", s)
	}
}

func TestReceiverIsHiddenUnderSpoiler(t *testing.T) {
	a := models.SecretSantaUser{ID: 1, FirstName: "Олена"}
	b := models.SecretSantaUser{ID: 2, FirstName: "Марія"}
	s := texts(false).YourReceiver(event("Офіс", a, a, b), a, b)
	if !strings.Contains(s, "<tg-spoiler>🎁 <b>Марія</b></tg-spoiler>") || !strings.HasPrefix(s, "🎅 <b>Олена,") {
		t.Error(s)
	}
	nameless := models.SecretSantaUser{ID: 3}
	s = texts(false).YourReceiver(event("Офіс", a, a, b), nameless, b)
	if !strings.HasPrefix(s, "🎅 <b>Привіт,") {
		t.Error(s)
	}
}

func TestDrawSummaryListsUndelivered(t *testing.T) {
	a := models.SecretSantaUser{ID: 1, FirstName: "Олена"}
	b := models.SecretSantaUser{ID: 2, FirstName: "Іван", Username: "ivan"}
	e := event("Офіс", a, a, b)
	if s := texts(false).DrawSummary(e, 2, nil); strings.Contains(s, "⚠️") || !strings.Contains(s, "Надіслано 2 з 2") {
		t.Error(s)
	}
	undelivered := []models.SecretSantaUser{b}
	s := texts(false).DrawSummary(e, 1, undelivered)
	if !strings.Contains(s, "Не вдалося написати: Іван (@ivan)") {
		t.Error(s)
	}
}
