package e2e_test

import (
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-telegram/bot/models"

	"github.com/olgmaks/secretsantabot/internal/config"
	"github.com/olgmaks/secretsantabot/internal/controllers"
	"github.com/olgmaks/secretsantabot/internal/services"
	"github.com/olgmaks/secretsantabot/internal/views"
	"github.com/olgmaks/secretsantabot/test/storetest"
	"github.com/olgmaks/secretsantabot/test/telegramtest"
)

const token = "123456:TEST-token_for-e2e"

// Users.
const (
	olena    = 2001
	maria    = 2002
	ivan     = 2003
	late     = 2004
	stranger = 2005
)

// harness is the app under test with its fake Telegram.
type harness struct {
	t        *testing.T
	telegram *services.TelegramService
	links    *services.LinkService
	bot      *controllers.BotController
	tg       *telegramtest.FakeBotAPI
	server   *httptest.Server
}

type option func(*config.Config)

func publicURL(url string) option { return func(c *config.Config) { c.PublicURL = url } }
func creator(id int64) option     { return func(c *config.Config) { c.CreatorID = id } }

// start runs the app with an in-memory store on https://santa.test.
func start(t *testing.T, opts ...option) *harness {
	return startWithStore(t, storetest.NewMemory(), opts...)
}

func startWithStore(t *testing.T, store services.Repository, opts ...option) *harness {
	t.Helper()
	cfg := config.Config{
		BotToken:       token,
		BotUsername:    "SecretSaintNicholasBot",
		PublicURL:      "https://santa.test",
		InitDataMaxAge: 24 * time.Hour,
	}
	for _, o := range opts {
		o(&cfg)
	}
	tg := telegramtest.NewFakeBotAPI(t, token)

	// The same beans as cmd/secretsantabot, on the in-memory store and the fake Telegram
	cfg.TelegramAPIURL = tg.URL
	telegram, err := services.NewTelegramService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	links := services.NewLinkService(cfg, telegram)
	texts := services.NewTextMessageService(links)
	secretSanta := services.NewSecretSantaService(store)
	notifications := services.NewNotificationService(telegram, texts)
	pages := views.New(texts)
	botController := controllers.NewBotController(cfg, telegram, secretSanta, links, texts)
	telegram.OnUpdate(botController.HandleUpdate)
	handler := controllers.NewRouter(
		controllers.NewMiniAppController(secretSanta, notifications, links, texts, pages),
		controllers.NewWebhookController(telegram, botController),
		controllers.NewInitDataValidator(cfg),
		pages,
	)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &harness{t: t, telegram: telegram, links: links, bot: botController, tg: tg, server: server}
}

// request sends a Mini App request; initData may be empty.
func (h *harness) request(method, path, initData, form string) (int, string) {
	h.t.Helper()
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader(form)
	}
	req, err := http.NewRequest(method, h.server.URL+path, body)
	if err != nil {
		h.t.Fatal(err)
	}
	if initData != "" {
		req.Header.Set(controllers.InitDataHeader, initData)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		h.t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}

func (h *harness) get(userID int64, name, path string) string {
	h.t.Helper()
	return h.ok(h.request(http.MethodGet, path, telegramtest.SignUser(token, userID, name), ""))
}

func (h *harness) post(userID int64, name, path, form string) string {
	h.t.Helper()
	return h.ok(h.request(http.MethodPost, path, telegramtest.SignUser(token, userID, name), form))
}

func (h *harness) ok(status int, body string) string {
	h.t.Helper()
	if status != http.StatusOK {
		h.t.Fatalf("status %d: %s", status, body)
	}
	return body
}

// webhook posts an update the way Telegram does; secret may be empty.
func (h *harness) webhook(secret, body string) int {
	h.t.Helper()
	req, err := http.NewRequest(http.MethodPost, h.server.URL+services.WebhookPath, strings.NewReader(body))
	if err != nil {
		h.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if secret != "" {
		req.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// update is a text message update as JSON. Negative chat ids are groups.
func update(chatID int64, chatType, text string) string {
	b, _ := json.Marshal(map[string]any{
		"update_id": 1,
		"message": map[string]any{
			"message_id": 1,
			"date":       1765800000,
			"text":       text,
			"from":       map[string]any{"id": max(chatID, -chatID), "is_bot": false, "first_name": "Марія"},
			"chat":       map[string]any{"id": chatID, "type": chatType},
		},
	})
	return string(b)
}

func decodeUpdate(t *testing.T, s string) *models.Update {
	t.Helper()
	var u models.Update
	if err := json.Unmarshal([]byte(s), &u); err != nil {
		t.Fatal(err)
	}
	return &u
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

func webAppURL(t *testing.T, m telegramtest.Message) string {
	t.Helper()
	if m.ReplyMarkup == nil || len(m.ReplyMarkup.InlineKeyboard) == 0 || m.ReplyMarkup.InlineKeyboard[0][0].WebApp == nil {
		t.Fatalf("no web_app button: %+v", m)
	}
	return m.ReplyMarkup.InlineKeyboard[0][0].WebApp.URL
}
