package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/olgmaks/secretsantabot/internal/model"
	"github.com/olgmaks/secretsantabot/internal/santa"
	"github.com/olgmaks/secretsantabot/internal/store/storetest"
	"github.com/olgmaks/secretsantabot/internal/telegram"
)

const appToken = "123456:TEST-token_for-it"

const (
	olena    = 2001
	maria    = 2002
	ivan     = 2003
	late     = 2004
	stranger = 2005
)

// ------------------------------------------------------------------ fake Telegram Bot API

type sentMessage struct {
	ChatID      int64
	Text        string
	ReplyMarkup *models.InlineKeyboardMarkup
}

// fakeTelegram is a Bot API server: it checks each call like Telegram would, records sent
// messages, and can pretend some users blocked the bot.
type fakeTelegram struct {
	t          *testing.T
	server     *httptest.Server
	hasMainApp atomic.Bool

	mu          sync.Mutex
	sent        []sentMessage
	undelivered []sentMessage
	blocked     map[int64]bool
	calls       map[string][]url.Values
	updates     []string // served once by getUpdates
}

func newFakeTelegram(t *testing.T) *fakeTelegram {
	f := &fakeTelegram{t: t, blocked: map[int64]bool{}, calls: map[string][]url.Values{}}
	f.hasMainApp.Store(true)
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeTelegram) serve(w http.ResponseWriter, r *http.Request) {
	prefix := "/bot" + appToken + "/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		reply(w, 401, "Unauthorized", nil)
		return
	}
	method := strings.TrimPrefix(r.URL.Path, prefix)
	form := url.Values{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			f.t.Errorf("%s: bad form: %v", method, err)
		}
		form = r.MultipartForm.Value
	}
	f.mu.Lock()
	f.calls[method] = append(f.calls[method], form)
	f.mu.Unlock()

	switch method {
	case "getMe":
		reply(w, 200, "", map[string]any{"id": 1, "is_bot": true, "first_name": "Santa",
			"username": "SecretSaintNicholasBot", "has_main_web_app": f.hasMainApp.Load()})
	case "sendMessage":
		f.sendMessage(w, form)
	case "getUpdates":
		f.mu.Lock()
		pending := f.updates
		f.updates = nil
		f.mu.Unlock()
		if len(pending) == 0 {
			time.Sleep(50 * time.Millisecond)
		}
		w.Write([]byte(`{"ok":true,"result":[` + strings.Join(pending, ",") + `]}`))
	case "setWebhook", "deleteWebhook", "setMyCommands", "setChatMenuButton", "setMyDescription", "setMyShortDescription":
		reply(w, 200, "", true)
	default:
		f.t.Errorf("unexpected Bot API call %s %v", method, form)
		reply(w, 404, "Not Found: method not found", nil)
	}
}

func (f *fakeTelegram) sendMessage(w http.ResponseWriter, form url.Values) {
	chatID, err := strconv.ParseInt(form.Get("chat_id"), 10, 64)
	if err != nil {
		reply(w, 400, "Bad Request: chat not found", nil)
		return
	}
	m := sentMessage{ChatID: chatID, Text: form.Get("text")}
	if form.Get("parse_mode") != "HTML" {
		f.t.Errorf("parse_mode %q", form.Get("parse_mode"))
	}
	if form.Get("link_preview_options") != `{"is_disabled":true}` {
		f.t.Errorf("link_preview_options %q", form.Get("link_preview_options"))
	}
	if err := checkTelegramHTML(m.Text); err != nil {
		f.t.Errorf("%v in: %s", err, m.Text)
		reply(w, 400, "Bad Request: can't parse entities", nil)
		return
	}
	if markup := form.Get("reply_markup"); markup != "" {
		m.ReplyMarkup = &models.InlineKeyboardMarkup{}
		if err := json.Unmarshal([]byte(markup), m.ReplyMarkup); err != nil {
			f.t.Errorf("reply_markup %q: %v", markup, err)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.blocked[chatID] {
		f.undelivered = append(f.undelivered, m)
		reply(w, 403, "Forbidden: bot was blocked by the user", nil)
		return
	}
	f.sent = append(f.sent, m)
	reply(w, 200, "", map[string]any{"message_id": len(f.sent), "date": 0,
		"chat": map[string]any{"id": chatID, "type": "private"}, "text": m.Text})
}

func reply(w http.ResponseWriter, code int, description string, result any) {
	body := map[string]any{"ok": code == 200}
	if code == 200 {
		body["result"] = result
	} else {
		body["error_code"] = code
		body["description"] = description
	}
	json.NewEncoder(w).Encode(body)
}

func (f *fakeTelegram) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent, f.undelivered = nil, nil
}

func (f *fakeTelegram) messages() []sentMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sentMessage(nil), f.sent...)
}

func (f *fakeTelegram) block(id int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.blocked[id] = true
}

func (f *fakeTelegram) onlyMessageTo(t *testing.T, chatID int64) sentMessage {
	t.Helper()
	var found []sentMessage
	for _, m := range f.messages() {
		if m.ChatID == chatID {
			found = append(found, m)
		}
	}
	if len(found) != 1 {
		t.Fatalf("messages to %d: %d, want 1; all: %+v", chatID, len(found), f.messages())
	}
	return found[0]
}

var tagRe = regexp.MustCompile(`<(/?)([a-z-]+)[^>]*>`)

// checkTelegramHTML accepts only the tags this bot uses from Telegram's HTML subset, balanced.
func checkTelegramHTML(text string) error {
	allowed := map[string]bool{"b": true, "i": true, "a": true, "code": true, "tg-spoiler": true, "blockquote": true}
	var open []string
	for _, m := range tagRe.FindAllStringSubmatch(text, -1) {
		tag := m[2]
		if !allowed[tag] {
			return fmt.Errorf("unsupported tag <%s>", tag)
		}
		if m[1] == "" {
			open = append(open, tag)
			continue
		}
		if len(open) == 0 || open[len(open)-1] != tag {
			return fmt.Errorf("unbalanced </%s>", tag)
		}
		open = open[:len(open)-1]
	}
	if len(open) > 0 {
		return fmt.Errorf("unclosed <%s>", open[len(open)-1])
	}
	return nil
}

// ------------------------------------------------------------------ the app under test

type app struct {
	t        *testing.T
	tg       *fakeTelegram
	server   *httptest.Server
	api      *bot.Bot
	links    *telegram.Links
	handler  *telegram.Handler
	creator  int64
	validity *InitDataValidator
}

func newApp(t *testing.T, st santa.Store, publicURL string, creatorID int64) *app {
	tg := newFakeTelegram(t)
	var handler *telegram.Handler
	api, err := bot.New(appToken, bot.WithSkipGetMe(), bot.WithServerURL(tg.server.URL),
		bot.WithDefaultHandler(func(ctx context.Context, b *bot.Bot, u *models.Update) { handler.Polling(ctx, b, u) }))
	if err != nil {
		t.Fatal(err)
	}
	service := santa.NewService(st)
	links := telegram.NewLinks(publicURL, "SecretSaintNicholasBot", telegram.NewMainAppStatus(api).Enabled)
	sender := telegram.NewSender(api)
	handler = telegram.NewHandler(sender, service, links, creatorID)
	validator := NewInitDataValidator(appToken, 24*time.Hour)
	srv := NewServer(service, telegram.NewChatLog(sender, links), links, validator, handler.HandleUpdate, appToken)
	server := httptest.NewServer(srv.Handler())
	t.Cleanup(server.Close)
	return &app{t: t, tg: tg, server: server, api: api, links: links, handler: handler, creator: creatorID, validity: validator}
}

func forEachStore(t *testing.T, test func(t *testing.T, a *app)) {
	for name, newStore := range storetest.Stores() {
		t.Run(name, func(t *testing.T) { test(t, newApp(t, newStore(t), "https://santa.test", 0)) })
	}
}

func (a *app) raw(method, path, initData, form string) (int, string) {
	a.t.Helper()
	var body io.Reader
	if form != "" || method == "POST" {
		body = strings.NewReader(form)
	}
	req, err := http.NewRequest(method, a.server.URL+path, body)
	if err != nil {
		a.t.Fatal(err)
	}
	if initData != "" {
		req.Header.Set(InitDataHeader, initData)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func (a *app) get(userID int64, name, path string) string {
	a.t.Helper()
	code, body := a.raw("GET", path, signedNow(appToken, userID, name), "")
	if code != 200 {
		a.t.Fatalf("GET %s -> %d %s", path, code, body)
	}
	return body
}

func (a *app) post(userID int64, name, path, form string) string {
	a.t.Helper()
	code, body := a.raw("POST", path, signedNow(appToken, userID, name), form)
	if code != 200 {
		a.t.Fatalf("POST %s -> %d %s", path, code, body)
	}
	return body
}

func (a *app) webhook(secret, body string) int {
	a.t.Helper()
	req, _ := http.NewRequest("POST", a.server.URL+telegram.WebhookPath, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func update(chatID int64, chatType, text string) string {
	from := chatID
	if from < 0 {
		from = -from
	}
	b, _ := json.Marshal(map[string]any{"update_id": 1, "message": map[string]any{
		"message_id": 1, "date": 1765800000, "text": text,
		"from": map[string]any{"id": from, "is_bot": false, "first_name": "Марія"},
		"chat": map[string]any{"id": chatID, "type": chatType}}})
	return string(b)
}

// ------------------------------------------------------------------ assertions

func assertScreen(t *testing.T, page string) {
	t.Helper()
	if !strings.HasPrefix(strings.TrimSpace(page), `<section class="screen"`) {
		t.Fatalf("not a screen: %s", page)
	}
	if strings.Contains(page, "{{") || strings.Contains(page, "ZgotmplZ") {
		t.Fatalf("unprocessed or unsafe template output: %s", page)
	}
}

// attr returns the unescaped value of the first attribute with this name, or "" if absent.
func attr(page, name string) string {
	m := regexp.MustCompile(` ` + regexp.QuoteMeta(name) + `="([^"]*)"`).FindStringSubmatch(page)
	if m == nil {
		return ""
	}
	return html.UnescapeString(m[1])
}

func match(t *testing.T, text, re string) string {
	t.Helper()
	m := regexp.MustCompile(re).FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("no %s in: %s", re, text)
	}
	return m[1]
}

func contains(t *testing.T, s, sub, why string) {
	t.Helper()
	if !strings.Contains(s, sub) {
		t.Errorf("%s: no %q in:\n%s", why, sub, s)
	}
}

func equal[T comparable](t *testing.T, got, want T, why string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", why, got, want)
	}
}

func webAppURL(t *testing.T, m sentMessage) string {
	t.Helper()
	if m.ReplyMarkup == nil || len(m.ReplyMarkup.InlineKeyboard) == 0 || m.ReplyMarkup.InlineKeyboard[0][0].WebApp == nil {
		t.Fatalf("no web_app button: %+v", m)
	}
	return m.ReplyMarkup.InlineKeyboard[0][0].WebApp.URL
}

// ------------------------------------------------------------------ tests

func TestShellAndAuth(t *testing.T) {
	a := newApp(t, storetest.Stores()["memory"](t), "https://santa.test", 0)
	code, shell := a.raw("GET", "/app", "", "")
	equal(t, code, 200, "shell")
	contains(t, shell, "telegram-web-app.js", "shell")
	contains(t, shell, "/js/app.js", "shell")
	contains(t, shell, `href="https://t.me/SecretSaintNicholasBot"`, "fallback link outside Telegram")
	for _, path := range []string{"/", "/app/", "/app?event=X", "/?tgWebAppStartParam=X"} {
		code, body := a.raw("GET", path, "", "")
		equal(t, code, 200, path)
		contains(t, body, "telegram-web-app.js", path+" serves the app")
	}
	for _, path := range []string{"/js/app.js", "/css/app.css", "/css/app.css?v=7", "/health"} {
		code, _ := a.raw("GET", path, "", "")
		equal(t, code, 200, path)
	}
	code, _ = a.raw("GET", "/nope", "", "")
	equal(t, code, 404, "unknown path")
	code, _ = a.raw("GET", "/templates/app.html", "", "")
	equal(t, code, 404, "templates are not served")

	code, _ = a.raw("GET", "/app/ui/home", "", "")
	equal(t, code, 401, "no initData")
	code, _ = a.raw("GET", "/app/ui/home", "auth_date=1&user=%7B%22id%22%3A1%7D&hash=00", "")
	equal(t, code, 401, "forged")
	code, _ = a.raw("GET", "/app/ui/home", signedNow("999:other-bot", olena, "Олена"), "")
	equal(t, code, 401, "signed for another bot")
	code, _ = a.raw("GET", "/app/ui/home", signInitData(appToken, olena, "Олена", "", true, "", time.Now().Unix()-3*24*3600), "")
	equal(t, code, 401, "expired")
	code, _ = a.raw("POST", "/app/ui/events", "", "title=x")
	equal(t, code, 401, "no initData on POST")
	code, _ = a.raw("DELETE", "/app/ui/home", signedNow(appToken, olena, "Олена"), "")
	equal(t, code, 405, "wrong method")
}

func TestWholeSecretSanta(t *testing.T) {
	forEachStore(t, func(t *testing.T, a *app) {
		// Olena opens the app: empty home with "Create" as the main button
		page := a.get(olena, "Олена", "/app/ui/home")
		assertScreen(t, page)
		contains(t, page, "Привіт, Олена!", "greeting")
		equal(t, attr(page, "data-main-action"), "get:/app/ui/new", "home main button")
		contains(t, page, "step-num", "how-it-works steps on empty home")

		page = a.get(olena, "Олена", "/app/ui/new")
		equal(t, attr(page, "data-main-action"), "submit:create-form", "new main button")
		equal(t, attr(page, "data-back"), "/app/ui/home", "new back")
		equal(t, attr(page, "maxlength"), "60", "maxlength")

		// Invalid then valid title
		page = a.post(olena, "Олена", "/app/ui/events", "title="+url.QueryEscape("   "))
		contains(t, page, "Назва має бути", "blank title")
		page = a.post(olena, "Олена", "/app/ui/events", "title="+url.QueryEscape("/start"))
		contains(t, page, "Назва має бути", "command title")
		equal(t, attr(page, "value"), "/start", "typed title kept")
		if len(a.tg.messages()) != 0 {
			t.Fatalf("invalid titles sent messages: %+v", a.tg.messages())
		}
		page = a.post(olena, "Олена", "/app/ui/events", "title="+url.QueryEscape("  Офіс   <2026> 🎄 "))
		assertScreen(t, page)
		contains(t, page, "<h1>Офіс &lt;2026&gt; 🎄</h1>", "title normalized and escaped")
		contains(t, page, "Подію створено", "banner")
		code := match(t, page, `https://t\.me/SecretSaintNicholasBot\?startapp=([A-Za-z0-9]+)`)
		equal(t, attr(page, "data-main-action"), "", "no draw with a single participant")
		contains(t, page, "Запросіть хоча б ще одного учасника", "footnote")
		contains(t, page, `data-share="https://t.me/share/url?url=`, "share button")
		shareURL, _ := url.Parse(attr(page, "data-share"))
		equal(t, shareURL.Query().Get("url"), "https://t.me/SecretSaintNicholasBot?startapp="+code, "share link")
		contains(t, shareURL.Query().Get("text"), "«Офіс <2026> 🎄»", "share text")
		equal(t, attr(page, "data-copy"), "https://t.me/SecretSaintNicholasBot?startapp="+code, "copy link")

		// ...and the chat log got it: compact, no buttons, the event name links into the app
		eventLink := `<a href="https://t.me/SecretSaintNicholasBot?startapp=` + code + `">«Офіс &lt;2026&gt; 🎄»</a>`
		log := a.tg.onlyMessageTo(t, olena)
		contains(t, log.Text, "Подію "+eventLink+" створено", "created log")
		contains(t, log.Text, "Надішліть друзям посилання-запрошення:\nhttps://t.me/SecretSaintNicholasBot?startapp="+code, "invite in log")
		if log.ReplyMarkup != nil {
			t.Error("log messages have no buttons")
		}

		// Maria opens the invite: join screen
		a.tg.reset()
		page = a.get(maria, "Марія", "/app/ui/events/"+code)
		assertScreen(t, page)
		contains(t, page, "Вас запрошено", "join screen")
		contains(t, page, "Вже 1 учасник", "count")
		equal(t, attr(page, "data-main-action"), "post:/app/ui/events/"+code+"/join", "join button")
		equal(t, attr(page, "data-main-write-access"), "true", "asks write access")

		page = a.post(maria, "Марія", "/app/ui/events/"+code+"/join", "")
		contains(t, page, "Ви в грі", "joined banner")
		equal(t, attr(page, "data-haptic"), "success", "haptic")
		contains(t, page, "Чекаємо, поки організатор", "guest footnote")
		equal(t, attr(page, "data-main-action"), "", "guests have no draw button")
		contains(t, a.tg.onlyMessageTo(t, maria).Text, "Ви приєдналися до <b>"+eventLink+"</b>", "joined log")
		contains(t, a.tg.onlyMessageTo(t, olena).Text, "Новий учасник у <b>"+eventLink+"</b>: Марія", "admin notified")
		for _, m := range a.tg.messages() {
			if m.ReplyMarkup != nil {
				t.Error("no buttons in the log")
			}
		}

		// Joining twice changes nothing
		a.tg.reset()
		page = a.post(maria, "Марія", "/app/ui/events/"+code+"/join", "")
		if strings.Contains(page, "Ви в грі") || len(a.tg.messages()) != 0 {
			t.Error("second join should be silent")
		}

		a.post(ivan, "Іван", "/app/ui/events/"+code+"/join", "")

		// Organiser now sees the draw as the main button, with a confirmation
		page = a.get(olena, "Олена", "/app/ui/events/"+code)
		equal(t, attr(page, "data-main-action"), "post:/app/ui/events/"+code+"/draw", "draw button")
		contains(t, attr(page, "data-main-confirm"), "3 учасники", "confirm")
		contains(t, attr(page, "data-main-confirm"), "ім'я", "apostrophe survives escaping")
		contains(t, page, "Учасники · 3", "participants header")
		contains(t, page, "👑 організатор", "admin badge")

		// Maria cannot draw; a stranger cannot see a receiver
		a.tg.reset()
		page = a.post(maria, "Марія", "/app/ui/events/"+code+"/draw", "")
		contains(t, page, "лише організатор", "guest draw")
		equal(t, attr(page, "data-haptic"), "error", "guest draw haptic")
		if len(a.tg.messages()) != 0 {
			t.Error("guest draw sent messages")
		}
		contains(t, a.get(stranger, "Чужий", "/app/ui/events/"+code+"/receiver"), "Подію не знайдено", "stranger receiver")
		contains(t, a.post(stranger, "Чужий", "/app/ui/events/"+code+"/draw", ""), "Подію не знайдено", "stranger draw")
		contains(t, a.get(maria, "Марія", "/app/ui/events/"+code+"/receiver"), "Жеребкування ще не проведено", "receiver before draw")

		// Ivan has blocked the bot; Olena draws
		a.tg.reset()
		a.tg.block(ivan)
		page = a.post(olena, "Олена", "/app/ui/events/"+code+"/draw", "")
		contains(t, page, "Надіслано 2 з 3", "draw banner")
		contains(t, page, "Не вдалося написати: Іван", "undelivered")
		equal(t, attr(page, "data-haptic"), "warning", "partial delivery haptic")
		equal(t, attr(page, "data-main-action"), "get:/app/ui/events/"+code+"/receiver", "receiver button")

		secret := map[int64]string{}
		for _, m := range a.tg.allMessages() {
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
		for _, m := range a.tg.messages() {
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
		a.tg.reset()
		contains(t, a.post(olena, "Олена", "/app/ui/events/"+code+"/draw", ""), "вже проведено", "double draw")
		if len(a.tg.messages()) != 0 {
			t.Error("double draw sent messages")
		}

		// Ivan sees his receiver in the app: same as the draw assigned
		page = a.get(ivan, "Іван", "/app/ui/events/"+code+"/receiver")
		assertScreen(t, page)
		equal(t, html.UnescapeString(match(t, page, `<span class="reveal-name">(.*?)</span>`)), secret[ivan], "receiver matches")
		equal(t, attr(page, "data-back"), "/app/ui/events/"+code, "receiver back")

		// Late joiner: closed
		contains(t, a.get(late, "Запізнюк", "/app/ui/events/"+code), "Реєстрацію закрито", "late view")
		contains(t, a.post(late, "Запізнюк", "/app/ui/events/"+code+"/join", ""), "Реєстрацію закрито", "late join")

		// Home lists the event
		page = a.get(maria, "Марія", "/app/ui/home")
		contains(t, page, "Офіс &lt;2026&gt; 🎄", "home title")
		contains(t, page, "Проведено", "home status")
		contains(t, page, `data-get="/app/ui/events/`+code+`"`, "home link")
		page = a.get(olena, "Олена", "/app/ui/home")
		contains(t, page, "· 👑 організатор", "organiser marked on home")

		// Unknown or malformed events
		contains(t, a.get(maria, "Марія", "/app/ui/events/NOPE000000"), "Подію не знайдено", "unknown event")
		contains(t, a.get(maria, "Марія", "/app/ui/events/a.b"), "Подію не знайдено", "invalid id characters")
		status, body := a.raw("GET", "/app/ui/events/..%2Fusers", signedNow(appToken, maria, "Марія"), "")
		if status != 404 && !strings.Contains(body, "Подію не знайдено") {
			t.Errorf("encoded path traversal: %d %s", status, body)
		}
		contains(t, a.post(maria, "Марія", "/app/ui/events/NOPE000000/join", ""), "Подію не знайдено", "join unknown")
	})
}

func TestWebhook(t *testing.T) {
	forEachStore(t, func(t *testing.T, a *app) {
		secret := telegram.WebhookSecret(appToken)
		start := update(maria, "private", "/start")
		equal(t, a.webhook("", start), 403, "no secret")
		equal(t, a.webhook("wrong", start), 403, "wrong secret")
		if len(a.tg.messages()) != 0 {
			t.Fatal("rejected updates were processed")
		}

		equal(t, a.webhook(secret, start), 200, "start")
		welcome := a.tg.onlyMessageTo(t, maria)
		contains(t, welcome.Text, "Таємний Миколай", "welcome")
		equal(t, webAppURL(t, welcome), "https://santa.test/app", "welcome button")
		equal(t, welcome.ReplyMarkup.InlineKeyboard[0][0].Style, "primary", "button style")

		// Unknown code: plain welcome
		a.tg.reset()
		equal(t, a.webhook(secret, update(maria, "private", "/start ABCDEF1234")), 200, "unknown code")
		equal(t, webAppURL(t, a.tg.onlyMessageTo(t, maria)), "https://santa.test/app", "unknown code welcome")
		a.tg.reset()
		equal(t, a.webhook(secret, update(maria, "private", "/start ../../x")), 200, "invalid code")
		equal(t, webAppURL(t, a.tg.onlyMessageTo(t, maria)), "https://santa.test/app", "invalid code welcome")

		// Invite through the chat (t.me/<bot>?start=<code>): the invitation, with a button to join in the app
		page := a.post(olena, "Олена", "/app/ui/events", "title="+url.QueryEscape("Родина"))
		code := match(t, page, `startapp=([A-Za-z0-9]+)`)
		a.tg.reset()
		equal(t, a.webhook(secret, update(maria, "private", "/start "+code)), 200, "invite")
		invitation := a.tg.onlyMessageTo(t, maria)
		contains(t, invitation.Text, "Вас запрошено на Таємного Миколая «Родина»", "invitation")
		contains(t, invitation.Text, "Організатор: Олена", "organiser")
		equal(t, webAppURL(t, invitation), "https://santa.test/app?event="+code, "invitation button")
		equal(t, invitation.ReplyMarkup.InlineKeyboard[0][0].Text, "🎁 Приєднатися", "invitation label")

		// Any other text: welcome
		a.tg.reset()
		equal(t, a.webhook(secret, update(maria, "private", "hello")), 200, "text")
		contains(t, a.tg.onlyMessageTo(t, maria).Text, "Таємний Миколай", "text welcome")

		a.tg.reset()
		equal(t, a.webhook(secret, update(-700, "group", "/start")), 200, "group")
		group := a.tg.onlyMessageTo(t, -700)
		contains(t, group.Text, "особистих повідомленнях", "group answer")
		equal(t, group.ReplyMarkup.InlineKeyboard[0][0].URL, "https://t.me/SecretSaintNicholasBot", "group button")
		a.tg.reset()
		equal(t, a.webhook(secret, update(-700, "supergroup", "hi all")), 200, "group chatter")
		if len(a.tg.messages()) != 0 {
			t.Error("non-command group messages are ignored")
		}

		a.tg.reset()
		equal(t, a.webhook(secret, `{"update_id": 1, "something_new": {}}`), 200, "unknown update ignored")
		equal(t, a.webhook(secret, "not json"), 200, "broken update acknowledged")
		if len(a.tg.messages()) != 0 {
			t.Error("junk updates sent messages")
		}
	})
}

func TestWithoutMainMiniAppInvitesGoThroughTheChat(t *testing.T) {
	a := newApp(t, storetest.Stores()["memory"](t), "https://santa.test", 0)
	a.tg.hasMainApp.Store(false)
	page := a.post(olena, "Олена", "/app/ui/events", "title=Family")
	code := match(t, page, `https://t\.me/SecretSaintNicholasBot\?start=([A-Za-z0-9]+)`)
	log := a.tg.onlyMessageTo(t, olena)
	contains(t, log.Text, "Подію «Family» створено", "plain event name without a link")
	contains(t, log.Text, "?start="+code, "chat invite link")
}

func TestWithoutPublicURLTheBotHasNoApp(t *testing.T) {
	a := newApp(t, storetest.Stores()["memory"](t), "", 0)
	a.handler.HandleUpdate(context.Background(), mustUpdate(t, update(maria, "private", "/start")))
	m := a.tg.onlyMessageTo(t, maria)
	contains(t, m.Text, "Застосунок ще не налаштовано", "no app")
	if m.ReplyMarkup != nil {
		t.Error("no app buttons without a public URL")
	}
}

func TestErrorsAreReportedToTheCreator(t *testing.T) {
	a := newApp(t, failingStore{}, "https://santa.test", 777)
	a.handler.HandleUpdate(context.Background(), mustUpdate(t, update(maria, "private", "/start")))
	report := a.tg.onlyMessageTo(t, 777)
	contains(t, report.Text, "⚠️ <b>Bot error</b>\n<code>", "report")
	contains(t, report.Text, "database &lt;down&gt;", "escaped error")

	status, body := a.raw("GET", "/app/ui/home", signedNow(appToken, maria, "Марія"), "")
	equal(t, status, 500, "Mini App error status")
	contains(t, body, "Щось пішло не так", "error screen")

	// failingStore panics on anything but User: still a clean error screen
	status, body = a.raw("GET", "/app/ui/events/ABCDEFGHJK", signedNow(appToken, maria, "Марія"), "")
	equal(t, status, 500, "panic status")
	contains(t, body, "Щось пішло не так", "panic error screen")
	a.tg.reset()
	a.handler.HandleUpdate(context.Background(), mustUpdate(t, update(-5, "group", "/start")))
	equal(t, len(a.tg.messages()), 1, "group answer needs no store")
}

func TestConnect(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Webhook mode: profile, web_app menu button and a webhook with the derived secret
	a := newApp(t, storetest.Stores()["memory"](t), "https://santa.test/", 0)
	if err := telegram.Connect(ctx, a.api, a.links, appToken); err != nil {
		t.Fatal(err)
	}
	hook := a.tg.callsOf("setWebhook")
	if len(hook) != 1 {
		t.Fatalf("setWebhook calls: %v", a.tg.callsOf(""))
	}
	equal(t, hook[0].Get("url"), "https://santa.test/telegram/webhook", "webhook url")
	equal(t, hook[0].Get("secret_token"), telegram.WebhookSecret(appToken), "webhook secret")
	equal(t, hook[0].Get("allowed_updates"), `["message"]`, "allowed updates")
	equal(t, a.tg.callsOf("setChatMenuButton")[0].Get("menu_button"),
		`{"type":"web_app","text":"🎅 Відкрити","web_app":{"url":"https://santa.test/app"}}`, "menu button")
	contains(t, a.tg.callsOf("setMyCommands")[0].Get("commands"), `"command":"start"`, "commands")
	contains(t, a.tg.callsOf("setMyDescription")[0].Get("description"), "Натисніть «Start»", "description")
	contains(t, a.tg.callsOf("setMyShortDescription")[0].Get("short_description"), "Таємний Миколай", "short description")
	if len(a.tg.callsOf("deleteWebhook")) != 0 || len(a.tg.callsOf("getUpdates")) != 0 {
		t.Error("webhook mode must not poll")
	}

	// Long polling mode: delete the webhook and answer polled updates
	p := newApp(t, storetest.Stores()["memory"](t), "", 0)
	p.tg.queueUpdates(update(maria, "private", "/start"))
	if err := telegram.Connect(ctx, p.api, p.links, appToken); err != nil {
		t.Fatal(err)
	}
	equal(t, len(p.tg.callsOf("deleteWebhook")), 1, "deleteWebhook")
	equal(t, p.tg.callsOf("setChatMenuButton")[0].Get("menu_button"), `{"type":"commands"}`, "commands menu button")
	deadline := time.Now().Add(5 * time.Second)
	for len(p.tg.messages()) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	contains(t, p.tg.onlyMessageTo(t, maria).Text, "Застосунок ще не налаштовано", "polled update answered")
}

func TestMainAppStatusIsCached(t *testing.T) {
	a := newApp(t, storetest.Stores()["memory"](t), "https://santa.test", 0)
	for range 5 {
		a.links.Invite("X")
	}
	equal(t, len(a.tg.callsOf("getMe")), 1, "getMe calls within the TTL")
}

func TestConcurrentJoinsThroughTheApp(t *testing.T) {
	forEachStore(t, func(t *testing.T, a *app) {
		page := a.post(olena, "Олена", "/app/ui/events", "title=Busy")
		code := match(t, page, `startapp=([A-Za-z0-9]+)`)
		var wg sync.WaitGroup
		for i := range 8 {
			wg.Go(func() {
				id := int64(3000 + i)
				status, body := a.raw("POST", "/app/ui/events/"+code+"/join", signedNow(appToken, id, "Гість"), "")
				if status != 200 || !strings.Contains(body, "Ви в грі") {
					t.Errorf("joiner %d: %d", id, status)
				}
			})
		}
		wg.Wait()
		contains(t, a.get(olena, "Олена", "/app/ui/events/"+code), "Учасники · 9", "all joins kept")
	})
}

func mustUpdate(t *testing.T, s string) *models.Update {
	var u models.Update
	if err := json.Unmarshal([]byte(s), &u); err != nil {
		t.Fatal(err)
	}
	return &u
}

func (f *fakeTelegram) callsOf(method string) []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	if method == "" {
		var all []url.Values
		for m, c := range f.calls {
			all = append(all, url.Values{"method": {m}, "count": {strconv.Itoa(len(c))}})
		}
		return all
	}
	return f.calls[method]
}

func (f *fakeTelegram) allMessages() []sentMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append(append([]sentMessage(nil), f.sent...), f.undelivered...)
}

func (f *fakeTelegram) queueUpdates(updates ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates = append(f.updates, updates...)
}

// failingStore fails every call, to test error handling.
type failingStore struct{ santa.Store }

func (failingStore) User(context.Context, int64) (*model.User, error) {
	return nil, errors.New("database <down>")
}
