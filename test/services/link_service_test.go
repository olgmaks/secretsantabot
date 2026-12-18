package services_test

import (
	"strings"
	"testing"

	"github.com/olgmaks/secretsantabot/internal/config"
	"github.com/olgmaks/secretsantabot/internal/services"
)

// mainApp stands in for TelegramService: it says whether a Main Mini App is configured.
type mainApp bool

func (m mainApp) HasMainApp() bool { return bool(m) }

func TestLinks(t *testing.T) {
	cfg := config.Config{PublicURL: "https://santa.example.com/", BotUsername: "SantaBot"}
	l := services.NewLinkService(cfg, mainApp(true))
	noMainApp := services.NewLinkService(cfg, mainApp(false))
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
	check(noMainApp.Invite("ABC"), "https://t.me/SantaBot?start=ABC")
	check(l.EventLink("ABC"), "https://t.me/SantaBot?startapp=ABC")
	check(noMainApp.EventLink("ABC"), "")
	for _, url := range []string{"", "http://localhost:8080"} {
		if services.NewLinkService(config.Config{PublicURL: url}, mainApp(true)).MiniAppEnabled() {
			t.Errorf("%q: Telegram needs HTTPS", url)
		}
	}
	check(l.ShareURL("https://t.me/bot?startapp=X", "Привіт & до зустрічі"),
		"https://t.me/share/url?url=https%3A%2F%2Ft.me%2Fbot%3Fstartapp%3DX"+
			"&text=%D0%9F%D1%80%D0%B8%D0%B2%D1%96%D1%82+%26+%D0%B4%D0%BE+%D0%B7%D1%83%D1%81%D1%82%D1%80%D1%96%D1%87%D1%96")
}

func TestWebhookSecretIsHex(t *testing.T) {
	s := services.WebhookSecret("123:abc")
	if len(s) != 64 || strings.Trim(s, "0123456789abcdef") != "" {
		t.Errorf("secret %q", s)
	}
	if s == services.WebhookSecret("123:abd") {
		t.Error("secret must depend on the token")
	}
}
