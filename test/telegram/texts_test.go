package telegram_test

import (
	"strings"
	"testing"

	"github.com/olgmaks/secretsantabot/internal/model"
	"github.com/olgmaks/secretsantabot/internal/telegram"
)

func TestUkrainianPlurals(t *testing.T) {
	cases := map[int]string{
		0: "0 учасників", 1: "1 учасник", 2: "2 учасники", 4: "4 учасники", 5: "5 учасників",
		11: "11 учасників", 12: "12 учасників", 14: "14 учасників", 21: "21 учасник",
		22: "22 учасники", 25: "25 учасників", 101: "101 учасник", 111: "111 учасників",
	}
	for n, want := range cases {
		if got := telegram.Participants(n); got != want {
			t.Errorf("telegram.Participants(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestEsc(t *testing.T) {
	if got := telegram.Esc(`<b>Tom & "Jerry"</b>`); got != "&lt;b&gt;Tom &amp; &quot;Jerry&quot;&lt;/b&gt;" {
		t.Errorf("Esc = %q", got)
	}
	if telegram.Esc("") != "" {
		t.Error("Esc of empty")
	}
}

func TestDisplayNames(t *testing.T) {
	cases := []struct {
		u    model.SecretSantaUser
		want string
	}{
		{
			model.SecretSantaUser{ID: 1, FirstName: "Марія", LastName: "Петренко", Username: "maria"},
			"Марія Петренко (@maria)",
		},
		{model.SecretSantaUser{ID: 2, FirstName: "Іван"}, "Іван"},
		{model.SecretSantaUser{ID: 3, Username: "ghost"}, "@ghost"},
		{model.SecretSantaUser{ID: 4}, "Учасник 4"},
		{model.SecretSantaUser{ID: 5, FirstName: "  ", LastName: "Коваль"}, "Коваль"},
	}
	for _, c := range cases {
		if got := telegram.PlainName(c.u); got != c.want {
			t.Errorf("telegram.PlainName(%+v) = %q, want %q", c.u, got, c.want)
		}
	}
	if got := telegram.Name(model.SecretSantaUser{ID: 5, FirstName: "<script>"}); got != "&lt;script&gt;" {
		t.Errorf("Name = %q", got)
	}
}

func TestInitials(t *testing.T) {
	cases := map[string]model.SecretSantaUser{
		"М": {ID: 1, FirstName: "марія"},
		"G": {ID: 2, Username: "ghost"},
		"🎅": {ID: 3, FirstName: "🎅 Санта"},
		"У": {ID: 4},
	}
	for want, u := range cases {
		if got := telegram.Initial(u); got != want {
			t.Errorf("telegram.Initial(%+v) = %q, want %q", u, got, want)
		}
	}
}

func event(
	title string,
	admin model.SecretSantaUser,
	participants ...model.SecretSantaUser,
) model.SecretSantaEvent {
	ids := make([]int64, len(participants))
	for i, p := range participants {
		ids[i] = p.ID
	}
	return model.SecretSantaEvent{ID: "CODE123456", Title: title, Admin: admin, Participants: participants,
		ParticipantIDs: ids, Status: model.StatusOpen}
}

func TestChatLogEscapesUserInput(t *testing.T) {
	admin := model.SecretSantaUser{ID: 1, FirstName: "Олена"}
	guest := model.SecretSantaUser{ID: 2, FirstName: "<i>Hacker</i>"}
	e := event("Офіс <2026>", admin, admin, guest)
	if s := telegram.EventCreatedText(e, "", "https://t.me/bot?start=X"); !strings.Contains(s, "«Офіс &lt;2026&gt;»") {
		t.Error(s)
	}
	s := telegram.NewParticipantText(e, "", guest)
	if !strings.Contains(s, "&lt;i&gt;Hacker&lt;/i&gt;") || !strings.Contains(s, "2 учасники") {
		t.Error(s)
	}
}

func TestEventNameLinksIntoTheAppWhenPossible(t *testing.T) {
	admin := model.SecretSantaUser{ID: 1, FirstName: "Олена"}
	e := event("Офіс <2026>", admin, admin)
	link := `<a href="https://t.me/bot?startapp=X&amp;a=1">«Офіс &lt;2026&gt;»</a>`
	if s := telegram.YouJoinedText(e, "https://t.me/bot?startapp=X&a=1"); !strings.Contains(s, "<b>"+link+"</b>") {
		t.Error(s)
	}
	if s := telegram.YouJoinedText(e, ""); !strings.Contains(s, "<b>«Офіс &lt;2026&gt;»</b>") || strings.Contains(s, "<a ") {
		t.Error(s)
	}
	if s := telegram.EventCreatedText(e, "", "https://t.me/bot?start=X"); strings.Contains(s, "<a ") {
		t.Error("no link without an event link:", s)
	}
}

func TestReceiverIsHiddenUnderSpoiler(t *testing.T) {
	a := model.SecretSantaUser{ID: 1, FirstName: "Олена"}
	b := model.SecretSantaUser{ID: 2, FirstName: "Марія"}
	s := telegram.YourReceiverText(event("Офіс", a, a, b), "", a, b)
	if !strings.Contains(s, "<tg-spoiler>🎁 <b>Марія</b></tg-spoiler>") || !strings.HasPrefix(s, "🎅 <b>Олена,") {
		t.Error(s)
	}
	nameless := model.SecretSantaUser{ID: 3}
	s = telegram.YourReceiverText(event("Офіс", a, a, b), "", nameless, b)
	if !strings.HasPrefix(s, "🎅 <b>Привіт,") {
		t.Error(s)
	}
}

func TestDrawSummaryListsUndelivered(t *testing.T) {
	a := model.SecretSantaUser{ID: 1, FirstName: "Олена"}
	b := model.SecretSantaUser{ID: 2, FirstName: "Іван", Username: "ivan"}
	e := event("Офіс", a, a, b)
	if s := telegram.DrawSummaryText(e, "", 2, nil); strings.Contains(s, "⚠️") || !strings.Contains(s, "Надіслано 2 з 2") {
		t.Error(s)
	}
	undelivered := []model.SecretSantaUser{b}
	s := telegram.DrawSummaryText(e, "", 1, undelivered)
	if !strings.Contains(s, "Не вдалося написати: Іван (@ivan)") {
		t.Error(s)
	}
}
