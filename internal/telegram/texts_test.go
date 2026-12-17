package telegram

import (
	"strings"
	"testing"

	"github.com/olgmaks/secretsantabot/internal/model"
)

func TestUkrainianPlurals(t *testing.T) {
	cases := map[int]string{
		0: "0 учасників", 1: "1 учасник", 2: "2 учасники", 4: "4 учасники", 5: "5 учасників",
		11: "11 учасників", 12: "12 учасників", 14: "14 учасників", 21: "21 учасник",
		22: "22 учасники", 25: "25 учасників", 101: "101 учасник", 111: "111 учасників",
	}
	for n, want := range cases {
		if got := Participants(n); got != want {
			t.Errorf("Participants(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestEsc(t *testing.T) {
	if got := Esc(`<b>Tom & "Jerry"</b>`); got != "&lt;b&gt;Tom &amp; &quot;Jerry&quot;&lt;/b&gt;" {
		t.Errorf("Esc = %q", got)
	}
	if Esc("") != "" {
		t.Error("Esc of empty")
	}
}

func TestDisplayNames(t *testing.T) {
	cases := []struct {
		u    model.User
		want string
	}{
		{model.User{ID: 1, FirstName: "Марія", LastName: "Петренко", Username: "maria"}, "Марія Петренко (@maria)"},
		{model.User{ID: 2, FirstName: "Іван"}, "Іван"},
		{model.User{ID: 3, Username: "ghost"}, "@ghost"},
		{model.User{ID: 4}, "Учасник 4"},
		{model.User{ID: 5, FirstName: "  ", LastName: "Коваль"}, "Коваль"},
	}
	for _, c := range cases {
		if got := PlainName(c.u); got != c.want {
			t.Errorf("PlainName(%+v) = %q, want %q", c.u, got, c.want)
		}
	}
	if got := Name(model.User{ID: 5, FirstName: "<script>"}); got != "&lt;script&gt;" {
		t.Errorf("Name = %q", got)
	}
}

func TestInitials(t *testing.T) {
	cases := map[string]model.User{
		"М": {ID: 1, FirstName: "марія"},
		"G": {ID: 2, Username: "ghost"},
		"🎅": {ID: 3, FirstName: "🎅 Санта"},
		"У": {ID: 4},
	}
	for want, u := range cases {
		if got := Initial(u); got != want {
			t.Errorf("Initial(%+v) = %q, want %q", u, got, want)
		}
	}
}

func event(title string, admin model.User, participants ...model.User) *model.Event {
	ids := make([]int64, len(participants))
	for i, p := range participants {
		ids[i] = p.ID
	}
	return &model.Event{ID: "CODE123456", Title: title, Admin: admin, Participants: participants,
		ParticipantIDs: ids, Status: model.StatusOpen}
}

func TestChatLogEscapesUserInput(t *testing.T) {
	admin := model.User{ID: 1, FirstName: "Олена"}
	guest := model.User{ID: 2, FirstName: "<i>Hacker</i>"}
	e := event("Офіс <2026>", admin, admin, guest)
	if s := EventCreatedText(e, "", "https://t.me/bot?start=X"); !strings.Contains(s, "«Офіс &lt;2026&gt;»") {
		t.Error(s)
	}
	s := NewParticipantText(e, "", guest)
	if !strings.Contains(s, "&lt;i&gt;Hacker&lt;/i&gt;") || !strings.Contains(s, "2 учасники") {
		t.Error(s)
	}
}

func TestEventNameLinksIntoTheAppWhenPossible(t *testing.T) {
	admin := model.User{ID: 1, FirstName: "Олена"}
	e := event("Офіс <2026>", admin, admin)
	if got := eventRef(e, "https://t.me/bot?startapp=X&a=1"); got != `<a href="https://t.me/bot?startapp=X&amp;a=1">«Офіс &lt;2026&gt;»</a>` {
		t.Error(got)
	}
	if got := eventRef(e, ""); got != "«Офіс &lt;2026&gt;»" {
		t.Error(got)
	}
	if s := YouJoinedText(e, "https://t.me/bot?startapp=X"); !strings.Contains(s, `<b><a href="https://t.me/bot?startapp=X">«Офіс`) {
		t.Error(s)
	}
}

func TestReceiverIsHiddenUnderSpoiler(t *testing.T) {
	a := model.User{ID: 1, FirstName: "Олена"}
	b := model.User{ID: 2, FirstName: "Марія"}
	s := YourReceiverText(event("Офіс", a, a, b), "", a, b)
	if !strings.Contains(s, "<tg-spoiler>🎁 <b>Марія</b></tg-spoiler>") || !strings.HasPrefix(s, "🎅 <b>Олена,") {
		t.Error(s)
	}
	if s := YourReceiverText(event("Офіс", a, a, b), "", model.User{ID: 3}, b); !strings.HasPrefix(s, "🎅 <b>Привіт,") {
		t.Error(s)
	}
}

func TestDrawSummaryListsUndelivered(t *testing.T) {
	a := model.User{ID: 1, FirstName: "Олена"}
	b := model.User{ID: 2, FirstName: "Іван", Username: "ivan"}
	e := event("Офіс", a, a, b)
	if s := DrawSummaryText(e, "", 2, nil); strings.Contains(s, "⚠️") || !strings.Contains(s, "Надіслано 2 з 2") {
		t.Error(s)
	}
	if s := DrawSummaryText(e, "", 1, []model.User{b}); !strings.Contains(s, "Не вдалося написати: Іван (@ivan)") {
		t.Error(s)
	}
}

func TestLinks(t *testing.T) {
	yes := func() bool { return true }
	no := func() bool { return false }
	l := NewLinks("https://santa.example.com/", "SantaBot", yes)
	check := func(got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	if !l.MiniAppEnabled() {
		t.Error("https URL enables the Mini App")
	}
	check(l.App(), "https://santa.example.com/app")
	check(l.AppEvent("ABC"), "https://santa.example.com/app?event=ABC")
	check(l.Invite("ABC"), "https://t.me/SantaBot?startapp=ABC")
	check(NewLinks("https://santa.example.com", "SantaBot", no).Invite("ABC"), "https://t.me/SantaBot?start=ABC")
	check(l.EventLink("ABC"), "https://t.me/SantaBot?startapp=ABC")
	check(NewLinks("https://santa.example.com", "SantaBot", no).EventLink("ABC"), "")
	if NewLinks("", "SantaBot", yes).MiniAppEnabled() || NewLinks("http://localhost:8080", "SantaBot", yes).MiniAppEnabled() {
		t.Error("Telegram needs HTTPS")
	}
	check(ShareURL("https://t.me/bot?startapp=X", "Привіт & до зустрічі"),
		"https://t.me/share/url?url=https%3A%2F%2Ft.me%2Fbot%3Fstartapp%3DX"+
			"&text=%D0%9F%D1%80%D0%B8%D0%B2%D1%96%D1%82+%26+%D0%B4%D0%BE+%D0%B7%D1%83%D1%81%D1%82%D1%80%D1%96%D1%87%D1%96")
}

func TestWebhookSecretIsHex(t *testing.T) {
	s := WebhookSecret("123:abc")
	if len(s) != 64 || strings.Trim(s, "0123456789abcdef") != "" {
		t.Errorf("secret %q", s)
	}
	if s == WebhookSecret("123:abd") {
		t.Error("secret must depend on the token")
	}
}
