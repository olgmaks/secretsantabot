package telegram_test

import (
	"strings"
	"testing"

	"github.com/olgmaks/secretsantabot/internal/telegram"
)

func TestLinks(t *testing.T) {
	yes := func() bool { return true }
	no := func() bool { return false }
	l := telegram.NewLinks("https://santa.example.com/", "SantaBot", yes)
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
	check(telegram.NewLinks("https://santa.example.com", "SantaBot", no).Invite("ABC"), "https://t.me/SantaBot?start=ABC")
	check(l.EventLink("ABC"), "https://t.me/SantaBot?startapp=ABC")
	check(telegram.NewLinks("https://santa.example.com", "SantaBot", no).EventLink("ABC"), "")
	if telegram.NewLinks("", "SantaBot", yes).MiniAppEnabled() || telegram.NewLinks("http://localhost:8080", "SantaBot", yes).MiniAppEnabled() {
		t.Error("Telegram needs HTTPS")
	}
	check(telegram.ShareURL("https://t.me/bot?startapp=X", "Привіт & до зустрічі"),
		"https://t.me/share/url?url=https%3A%2F%2Ft.me%2Fbot%3Fstartapp%3DX"+
			"&text=%D0%9F%D1%80%D0%B8%D0%B2%D1%96%D1%82+%26+%D0%B4%D0%BE+%D0%B7%D1%83%D1%81%D1%82%D1%80%D1%96%D1%87%D1%96")
}

func TestWebhookSecretIsHex(t *testing.T) {
	s := telegram.WebhookSecret("123:abc")
	if len(s) != 64 || strings.Trim(s, "0123456789abcdef") != "" {
		t.Errorf("secret %q", s)
	}
	if s == telegram.WebhookSecret("123:abd") {
		t.Error("secret must depend on the token")
	}
}
