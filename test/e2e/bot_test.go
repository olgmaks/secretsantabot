package e2e_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/olgmaks/secretsantabot/internal/services"
)

func TestWebhook(t *testing.T) {
	h := start(t)
	secret := services.WebhookSecret(token)
	startCmd := update(maria, "private", "/start")
	equal(t, h.webhook("", startCmd), http.StatusForbidden, "no secret")
	equal(t, h.webhook("wrong", startCmd), http.StatusForbidden, "wrong secret")
	if len(h.tg.Sent()) != 0 {
		t.Fatal("rejected updates were processed")
	}

	equal(t, h.webhook(secret, startCmd), http.StatusOK, "start")
	welcome := h.tg.OnlyMessageTo(t, maria)
	contains(t, welcome.Text, "Таємний Миколай", "welcome")
	equal(t, webAppURL(t, welcome), "https://santa.test/app", "welcome button")
	equal(t, welcome.ReplyMarkup.InlineKeyboard[0][0].Style, "primary", "button style")

	// Unknown or invalid code: plain welcome
	for _, text := range []string{"/start ABCDEF1234", "/start ../../x", "hello"} {
		h.tg.Reset()
		equal(t, h.webhook(secret, update(maria, "private", text)), http.StatusOK, text)
		equal(t, webAppURL(t, h.tg.OnlyMessageTo(t, maria)), "https://santa.test/app", text)
	}

	// Invite through the chat (t.me/<bot>?start=<code>): the invitation, with a button to join in the app
	code := match(t, h.post(olena, "Олена", "/app/ui/events", "title="+url.QueryEscape("Родина")), `startapp=([A-Za-z0-9]+)`)
	h.tg.Reset()
	equal(t, h.webhook(secret, update(maria, "private", "/start "+code)), http.StatusOK, "invite")
	invitation := h.tg.OnlyMessageTo(t, maria)
	contains(t, invitation.Text, "Вас запрошено на Таємного Миколая «Родина»", "invitation")
	contains(t, invitation.Text, "Організатор: Олена", "organiser")
	equal(t, webAppURL(t, invitation), "https://santa.test/app?event="+code, "invitation button")
	equal(t, invitation.ReplyMarkup.InlineKeyboard[0][0].Text, "🎁 Приєднатися", "invitation label")

	// Groups: commands get a pointer to the private chat, chatter is ignored
	h.tg.Reset()
	equal(t, h.webhook(secret, update(-700, "group", "/start")), http.StatusOK, "group")
	group := h.tg.OnlyMessageTo(t, -700)
	contains(t, group.Text, "особистих повідомленнях", "group answer")
	equal(t, group.ReplyMarkup.InlineKeyboard[0][0].URL, "https://t.me/SecretSaintNicholasBot", "group button")
	h.tg.Reset()
	equal(t, h.webhook(secret, update(-700, "supergroup", "hi all")), http.StatusOK, "group chatter")

	equal(t, h.webhook(secret, `{"update_id": 1, "something_new": {}}`), http.StatusOK, "unknown update ignored")
	equal(t, h.webhook(secret, "not json"), http.StatusOK, "broken update acknowledged")
	if len(h.tg.Sent()) != 0 {
		t.Errorf("ignored updates sent messages: %+v", h.tg.Sent())
	}
}

func TestWithoutPublicURLTheBotHasNoApp(t *testing.T) {
	h := start(t, publicURL(""))
	h.bot.HandleUpdate(context.Background(), decodeUpdate(t, update(maria, "private", "/start")))
	m := h.tg.OnlyMessageTo(t, maria)
	contains(t, m.Text, "Застосунок ще не налаштовано", "no app")
	if m.ReplyMarkup != nil {
		t.Error("no app buttons without a public URL")
	}
}

func TestWebhookModeSetup(t *testing.T) {
	h := start(t, publicURL("https://santa.test/"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h.telegram.Run(ctx, h.links) // returns once the webhook is set
	if ctx.Err() != nil {
		t.Fatal("Run kept running in webhook mode")
	}

	hook := h.tg.Calls("setWebhook")
	if len(hook) != 1 {
		t.Fatalf("setWebhook calls: %d", len(hook))
	}
	equal(t, hook[0].Get("url"), "https://santa.test/telegram/webhook", "webhook url")
	equal(t, hook[0].Get("secret_token"), services.WebhookSecret(token), "webhook secret")
	equal(t, hook[0].Get("allowed_updates"), `["message"]`, "allowed updates")
	equal(t, h.tg.Calls("setChatMenuButton")[0].Get("menu_button"),
		`{"type":"web_app","text":"🎅 Відкрити","web_app":{"url":"https://santa.test/app"}}`, "menu button")
	contains(t, h.tg.Calls("setMyCommands")[0].Get("commands"), `"command":"start"`, "commands")
	contains(t, h.tg.Calls("setMyDescription")[0].Get("description"), "Натисніть «Start»", "description")
	contains(t, h.tg.Calls("setMyShortDescription")[0].Get("short_description"), "Таємний Миколай", "short description")
	if len(h.tg.Calls("deleteWebhook")) != 0 || len(h.tg.Calls("getUpdates")) != 0 {
		t.Error("webhook mode must not poll")
	}
}

func TestLongPolling(t *testing.T) {
	h := start(t, publicURL(""))
	h.tg.QueueUpdates(update(maria, "private", "/start"))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.telegram.Run(ctx, h.links)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for len(h.tg.Sent()) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("polling did not stop when the context was canceled")
	}

	equal(t, len(h.tg.Calls("deleteWebhook")), 1, "deleteWebhook")
	equal(t, h.tg.Calls("setChatMenuButton")[0].Get("menu_button"), `{"type":"commands"}`, "commands menu button")
	contains(t, h.tg.OnlyMessageTo(t, maria).Text, "Застосунок ще не налаштовано", "polled update answered")
}

func TestMainAppStatusIsCached(t *testing.T) {
	h := start(t)
	for range 3 {
		h.post(olena, "Олена", "/app/ui/events", "title=Cached")
	}
	equal(t, len(h.tg.Calls("getMe")), 1, "getMe calls within the cache time")
}
