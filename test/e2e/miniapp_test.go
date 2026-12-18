package e2e_test

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/olgmaks/secretsantabot/internal/models"
	"github.com/olgmaks/secretsantabot/internal/services"
	"github.com/olgmaks/secretsantabot/test/telegramtest"
)

func TestShellAndAuth(t *testing.T) {
	h := start(t)
	status, shell := h.request(http.MethodGet, "/app", "", "")
	equal(t, status, http.StatusOK, "shell")
	contains(t, shell, "telegram-web-app.js", "shell")
	contains(t, shell, "/js/app.js", "shell")
	contains(t, shell, `href="https://t.me/SecretSaintNicholasBot"`, "fallback link outside Telegram")
	for _, path := range []string{"/", "/app/", "/app?event=X", "/?tgWebAppStartParam=X"} {
		status, body := h.request(http.MethodGet, path, "", "")
		equal(t, status, http.StatusOK, path)
		contains(t, body, "telegram-web-app.js", path+" serves the app")
	}
	for _, path := range []string{"/js/app.js", "/css/app.css", "/css/app.css?v=7", "/health"} {
		status, _ := h.request(http.MethodGet, path, "", "")
		equal(t, status, http.StatusOK, path)
	}
	for _, path := range []string{"/nope", "/templates/app.html", "/static/js/app.js"} {
		status, _ := h.request(http.MethodGet, path, "", "")
		equal(t, status, http.StatusNotFound, path)
	}

	signed := telegramtest.SignUser(token, maria, "Марія")
	for name, initData := range map[string]string{
		"no initData":            "",
		"forged":                 "auth_date=1&user=%7B%22id%22%3A1%7D&hash=00",
		"signed for another bot": telegramtest.SignUser("999:other-bot", olena, "Олена"),
		"expired": telegramtest.Sign(token, telegramtest.InitData{
			UserID:    olena,
			FirstName: "Олена",
			AuthDate:  time.Now().Add(-72 * time.Hour),
		}),
	} {
		status, _ := h.request(http.MethodGet, "/app/ui/home", initData, "")
		equal(t, status, http.StatusUnauthorized, name)
	}
	status, _ = h.request(http.MethodPost, "/app/ui/events", "", "title=x")
	equal(t, status, http.StatusUnauthorized, "no initData on POST")
	status, _ = h.request(http.MethodDelete, "/app/ui/home", signed, "")
	equal(t, status, http.StatusMethodNotAllowed, "wrong method")
}

func TestWholeSecretSanta(t *testing.T) {
	h := start(t)

	// Olena opens the app: empty home with "Create" as the main button
	page := h.get(olena, "Олена", "/app/ui/home")
	assertScreen(t, page)
	contains(t, page, "Привіт, Олена!", "greeting")
	equal(t, attr(page, "data-main-action"), "get:/app/ui/new", "home main button")
	contains(t, page, "step-num", "how-it-works steps on empty home")

	page = h.get(olena, "Олена", "/app/ui/new")
	equal(t, attr(page, "data-main-action"), "submit:create-form", "new main button")
	equal(t, attr(page, "data-back"), "/app/ui/home", "new back")
	equal(t, attr(page, "maxlength"), "60", "maxlength")

	// Invalid then valid title
	page = h.post(olena, "Олена", "/app/ui/events", "title="+url.QueryEscape("   "))
	contains(t, page, "Назва має бути", "blank title")
	page = h.post(olena, "Олена", "/app/ui/events", "title="+url.QueryEscape("/start"))
	contains(t, page, "Назва має бути", "command title")
	equal(t, attr(page, "value"), "/start", "typed title kept")
	if len(h.tg.Sent()) != 0 {
		t.Fatalf("invalid titles sent messages: %+v", h.tg.Sent())
	}
	page = h.post(olena, "Олена", "/app/ui/events", "title="+url.QueryEscape("  Офіс   <2026> 🎄 "))
	assertScreen(t, page)
	contains(t, page, "<h1>Офіс &lt;2026&gt; 🎄</h1>", "title normalized and escaped")
	contains(t, page, "Подію створено", "banner")
	code := match(t, page, `https://t\.me/SecretSaintNicholasBot\?startapp=([A-Za-z0-9]+)`)
	invite := "https://t.me/SecretSaintNicholasBot?startapp=" + code
	equal(t, attr(page, "data-main-action"), "", "no draw with a single participant")
	contains(t, page, "Запросіть хоча б ще одного учасника", "footnote")
	share, err := url.Parse(attr(page, "data-share"))
	if err != nil || !strings.HasPrefix(share.String(), "https://t.me/share/url?") {
		t.Fatalf("share button %q: %v", attr(page, "data-share"), err)
	}
	equal(t, share.Query().Get("url"), invite, "share link")
	contains(t, share.Query().Get("text"), "«Офіс <2026> 🎄»", "share text")
	equal(t, attr(page, "data-copy"), invite, "copy link")

	// ...and the chat log got it: compact, no buttons, the event name links into the app
	eventLink := `<a href="` + invite + `">«Офіс &lt;2026&gt; 🎄»</a>`
	log := h.tg.OnlyMessageTo(t, olena)
	contains(t, log.Text, "Подію "+eventLink+" створено", "created log")
	contains(t, log.Text, "Надішліть друзям посилання-запрошення:\n"+invite, "invite in log")
	if log.ReplyMarkup != nil {
		t.Error("log messages have no buttons")
	}

	// Maria opens the invite: join screen
	h.tg.Reset()
	page = h.get(maria, "Марія", "/app/ui/events/"+code)
	assertScreen(t, page)
	contains(t, page, "Вас запрошено", "join screen")
	contains(t, page, "Вже 1 учасник", "count")
	equal(t, attr(page, "data-main-action"), "post:/app/ui/events/"+code+"/join", "join button")
	equal(t, attr(page, "data-main-write-access"), "true", "asks write access")

	page = h.post(maria, "Марія", "/app/ui/events/"+code+"/join", "")
	contains(t, page, "Ви в грі", "joined banner")
	equal(t, attr(page, "data-haptic"), "success", "haptic")
	contains(t, page, "Чекаємо, поки організатор", "guest footnote")
	equal(t, attr(page, "data-main-action"), "", "guests have no draw button")
	contains(t, h.tg.OnlyMessageTo(t, maria).Text, "Ви приєдналися до <b>"+eventLink+"</b>", "joined log")
	contains(t, h.tg.OnlyMessageTo(t, olena).Text, "Новий учасник у <b>"+eventLink+"</b>: Марія", "admin notified")
	for _, m := range h.tg.Sent() {
		if m.ReplyMarkup != nil {
			t.Error("no buttons in the log")
		}
	}

	// Joining twice changes nothing
	h.tg.Reset()
	page = h.post(maria, "Марія", "/app/ui/events/"+code+"/join", "")
	if strings.Contains(page, "Ви в грі") || len(h.tg.Sent()) != 0 {
		t.Error("second join should be silent")
	}

	h.post(ivan, "Іван", "/app/ui/events/"+code+"/join", "")

	// Organiser now sees the draw as the main button, with a confirmation
	page = h.get(olena, "Олена", "/app/ui/events/"+code)
	equal(t, attr(page, "data-main-action"), "post:/app/ui/events/"+code+"/draw", "draw button")
	contains(t, attr(page, "data-main-confirm"), "3 учасники", "confirm")
	contains(t, attr(page, "data-main-confirm"), "ім'я", "apostrophe survives escaping")
	contains(t, page, "Учасники · 3", "participants header")
	contains(t, page, "👑 організатор", "admin badge")

	// Maria cannot draw; a stranger sees nothing
	h.tg.Reset()
	page = h.post(maria, "Марія", "/app/ui/events/"+code+"/draw", "")
	contains(t, page, "лише організатор", "guest draw")
	equal(t, attr(page, "data-haptic"), "error", "guest draw haptic")
	if len(h.tg.Sent()) != 0 {
		t.Error("guest draw sent messages")
	}
	contains(t, h.get(stranger, "Чужий", "/app/ui/events/"+code+"/receiver"), "Подію не знайдено", "stranger receiver")
	contains(t, h.post(stranger, "Чужий", "/app/ui/events/"+code+"/draw", ""), "Подію не знайдено", "stranger draw")
	contains(t, h.get(maria, "Марія", "/app/ui/events/"+code+"/receiver"), "Жеребкування ще не проведено",
		"receiver before draw")

	// Ivan has blocked the bot; Olena draws
	h.tg.Reset()
	h.tg.Block(ivan)
	page = h.post(olena, "Олена", "/app/ui/events/"+code+"/draw", "")
	contains(t, page, "Надіслано 2 з 3", "draw banner")
	contains(t, page, "Не вдалося написати: Іван", "undelivered")
	equal(t, attr(page, "data-haptic"), "warning", "partial delivery haptic")
	equal(t, attr(page, "data-main-action"), "get:/app/ui/events/"+code+"/receiver", "receiver button")

	secret := map[int64]string{}
	for _, m := range h.tg.Attempted() {
		if strings.Contains(m.Text, "<tg-spoiler>") {
			secret[m.ChatID] = match(t, m.Text, `<tg-spoiler>🎁 <b>(.*?)</b></tg-spoiler>`)
		}
	}
	if len(secret) != 3 || secret[olena] == "" || secret[maria] == "" || secret[ivan] == "" {
		t.Errorf("a secret for everyone, including blocked Ivan: %v", secret)
	}
	distinct := map[string]bool{secret[olena]: true, secret[maria]: true, secret[ivan]: true}
	equal(t, len(distinct), 3, "everyone has a different receiver")
	summary := false
	for _, m := range h.tg.Sent() {
		if m.ChatID == olena && strings.Contains(m.Text, "Надіслано 2 з 3") {
			summary = true
		}
		if m.ReplyMarkup != nil || !strings.Contains(m.Text, eventLink) {
			t.Errorf("draw messages: no buttons, linked event name: %+v", m)
		}
	}
	if !summary {
		t.Error("organiser gets a summary in chat")
	}

	// Double draw does nothing
	h.tg.Reset()
	contains(t, h.post(olena, "Олена", "/app/ui/events/"+code+"/draw", ""), "вже проведено", "double draw")
	if len(h.tg.Sent()) != 0 {
		t.Error("double draw sent messages")
	}

	// Ivan sees his receiver in the app: same as the draw assigned
	page = h.get(ivan, "Іван", "/app/ui/events/"+code+"/receiver")
	assertScreen(t, page)
	equal(t, html.UnescapeString(match(t, page, `<span class="reveal-name">(.*?)</span>`)), secret[ivan],
		"receiver matches")
	equal(t, attr(page, "data-back"), "/app/ui/events/"+code, "receiver back")

	// Late joiner: closed
	contains(t, h.get(late, "Запізнюк", "/app/ui/events/"+code), "Реєстрацію закрито", "late view")
	contains(t, h.post(late, "Запізнюк", "/app/ui/events/"+code+"/join", ""), "Реєстрацію закрито", "late join")

	// Home lists the event
	page = h.get(maria, "Марія", "/app/ui/home")
	contains(t, page, "Офіс &lt;2026&gt; 🎄", "home title")
	contains(t, page, "Проведено", "home status")
	contains(t, page, `data-get="/app/ui/events/`+code+`"`, "home link")
	contains(t, h.get(olena, "Олена", "/app/ui/home"), "· 👑 організатор", "organiser marked on home")

	// Unknown or malformed events
	contains(t, h.get(maria, "Марія", "/app/ui/events/NOPE000000"), "Подію не знайдено", "unknown event")
	contains(t, h.get(maria, "Марія", "/app/ui/events/a.b"), "Подію не знайдено", "invalid id characters")
	contains(t, h.post(maria, "Марія", "/app/ui/events/NOPE000000/join", ""), "Подію не знайдено", "join unknown")
	status, body := h.request(http.MethodGet, "/app/ui/events/..%2Fusers", telegramtest.SignUser(token, maria, "Марія"), "")
	if status != http.StatusNotFound && !strings.Contains(body, "Подію не знайдено") {
		t.Errorf("encoded path traversal: %d %s", status, body)
	}
}

func TestWithoutMainMiniAppInvitesGoThroughTheChat(t *testing.T) {
	h := start(t)
	h.tg.SetMainApp(false)
	page := h.post(olena, "Олена", "/app/ui/events", "title=Family")
	code := match(t, page, `https://t\.me/SecretSaintNicholasBot\?start=([A-Za-z0-9]+)`)
	log := h.tg.OnlyMessageTo(t, olena)
	contains(t, log.Text, "Подію «Family» створено", "plain event name without a link")
	contains(t, log.Text, "?start="+code, "chat invite link")
}

func TestConcurrentJoinsThroughTheApp(t *testing.T) {
	h := start(t)
	code := match(t, h.post(olena, "Олена", "/app/ui/events", "title=Busy"), `startapp=([A-Za-z0-9]+)`)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			id := int64(3000 + i)
			status, body := h.request(http.MethodPost, "/app/ui/events/"+code+"/join",
				telegramtest.SignUser(token, id, "Гість"), "")
			if status != http.StatusOK || !strings.Contains(body, "Ви в грі") {
				t.Errorf("joiner %d: %d", id, status)
			}
		})
	}
	wg.Wait()
	contains(t, h.get(olena, "Олена", "/app/ui/events/"+code), "Учасники · 9", "all joins kept")
}

// failingStore fails reading users and panics on everything else (its embedded Store is nil).
type failingStore struct{ services.Repository }

func (failingStore) User(context.Context, int64) (models.SecretSantaUser, error) {
	return models.SecretSantaUser{}, errors.New("database <down>")
}

func TestErrors(t *testing.T) {
	h := startWithStore(t, failingStore{}, creator(777))
	signed := telegramtest.SignUser(token, maria, "Марія")

	status, body := h.request(http.MethodGet, "/app/ui/home", signed, "")
	equal(t, status, http.StatusInternalServerError, "store error status")
	contains(t, body, "Щось пішло не так", "error screen")

	status, body = h.request(http.MethodGet, "/app/ui/events/ABCDEFGHJK", signed, "")
	equal(t, status, http.StatusInternalServerError, "panic status")
	contains(t, body, "Щось пішло не так", "panic shows the error screen")

	h.bot.HandleUpdate(context.Background(), decodeUpdate(t, update(maria, "private", "/start")))
	report := h.tg.OnlyMessageTo(t, 777)
	contains(t, report.Text, "⚠️ <b>Bot error</b>\n<code>", "error reported to the creator")
	contains(t, report.Text, "database &lt;down&gt;", "escaped error")
}
