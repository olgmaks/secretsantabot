// Package telegramtest provides a fake Telegram Bot API server and signed Mini App
// initData, for tests.
package telegramtest

import (
	"encoding/json"
	"fmt"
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

	"github.com/go-telegram/bot/models"
)

// Message is a message the bot sent.
type Message struct {
	ChatID      int64
	Text        string
	ReplyMarkup *models.InlineKeyboardMarkup
}

// FakeBotAPI is a Bot API server for one bot token. It checks calls like Telegram would
// (sendMessage HTML is validated), records them, and can pretend users blocked the bot.
type FakeBotAPI struct {
	URL string

	t          *testing.T
	token      string
	hasMainApp atomic.Bool

	mu          sync.Mutex
	sent        []Message
	undelivered []Message
	blocked     map[int64]bool
	calls       map[string][]url.Values
	updates     []string
}

// NewFakeBotAPI starts a server that is closed when the test ends.
// The bot has a Main Mini App configured unless SetMainApp(false) is called.
func NewFakeBotAPI(t *testing.T, token string) *FakeBotAPI {
	f := &FakeBotAPI{t: t, token: token, blocked: map[int64]bool{}, calls: map[string][]url.Values{}}
	f.hasMainApp.Store(true)
	server := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(server.Close)
	f.URL = server.URL
	return f
}

// SetMainApp sets what getMe reports as has_main_web_app.
func (f *FakeBotAPI) SetMainApp(enabled bool) { f.hasMainApp.Store(enabled) }

// Block makes sendMessage to chatID fail like for a user who blocked the bot.
func (f *FakeBotAPI) Block(chatID int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.blocked[chatID] = true
}

// QueueUpdates makes the next getUpdates return these updates (JSON objects).
func (f *FakeBotAPI) QueueUpdates(updates ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates = append(f.updates, updates...)
}

// Reset forgets the messages sent so far.
func (f *FakeBotAPI) Reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent, f.undelivered = nil, nil
}

// Sent returns the delivered messages.
func (f *FakeBotAPI) Sent() []Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Message(nil), f.sent...)
}

// Attempted returns all messages the bot tried to send, delivered or not.
func (f *FakeBotAPI) Attempted() []Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append(append([]Message(nil), f.sent...), f.undelivered...)
}

// Calls returns the parameters of every call of a Bot API method.
func (f *FakeBotAPI) Calls(method string) []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[method]
}

// OnlyMessageTo returns the single delivered message to chatID, failing the test otherwise.
func (f *FakeBotAPI) OnlyMessageTo(t *testing.T, chatID int64) Message {
	t.Helper()
	var found []Message
	for _, m := range f.Sent() {
		if m.ChatID == chatID {
			found = append(found, m)
		}
	}
	if len(found) != 1 {
		t.Fatalf("messages to %d: %d, want 1; all: %+v", chatID, len(found), f.Sent())
	}
	return found[0]
}

func (f *FakeBotAPI) serve(w http.ResponseWriter, r *http.Request) {
	method, ok := strings.CutPrefix(r.URL.Path, "/bot"+f.token+"/")
	if !ok {
		reply(w, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}
	params := url.Values{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			f.t.Errorf("%s: bad form: %v", method, err)
		}
		params = r.MultipartForm.Value
	}
	f.mu.Lock()
	f.calls[method] = append(f.calls[method], params)
	f.mu.Unlock()

	switch method {
	case "getMe":
		reply(w, http.StatusOK, "", map[string]any{"id": 1, "is_bot": true, "first_name": "Santa",
			"username": "SecretSaintNicholasBot", "has_main_web_app": f.hasMainApp.Load()})
	case "sendMessage":
		f.sendMessage(w, params)
	case "getUpdates":
		f.mu.Lock()
		pending := f.updates
		f.updates = nil
		f.mu.Unlock()
		if len(pending) == 0 {
			time.Sleep(50 * time.Millisecond) // a short long-poll
		}
		fmt.Fprintf(w, `{"ok":true,"result":[%s]}`, strings.Join(pending, ","))
	case "setWebhook", "deleteWebhook", "setMyCommands", "setChatMenuButton",
		"setMyDescription", "setMyShortDescription":
		reply(w, http.StatusOK, "", true)
	default:
		f.t.Errorf("unexpected Bot API call %s %v", method, params)
		reply(w, http.StatusNotFound, "Not Found: method not found", nil)
	}
}

func (f *FakeBotAPI) sendMessage(w http.ResponseWriter, params url.Values) {
	chatID, err := strconv.ParseInt(params.Get("chat_id"), 10, 64)
	if err != nil {
		reply(w, http.StatusBadRequest, "Bad Request: chat not found", nil)
		return
	}
	m := Message{ChatID: chatID, Text: params.Get("text")}
	if got := params.Get("parse_mode"); got != "HTML" {
		f.t.Errorf("parse_mode %q, want HTML", got)
	}
	if got := params.Get("link_preview_options"); got != `{"is_disabled":true}` {
		f.t.Errorf("link_preview_options %q, want previews disabled", got)
	}
	if err := CheckHTML(m.Text); err != nil {
		f.t.Errorf("%v in: %s", err, m.Text)
		reply(w, http.StatusBadRequest, "Bad Request: can't parse entities", nil)
		return
	}
	if markup := params.Get("reply_markup"); markup != "" {
		m.ReplyMarkup = &models.InlineKeyboardMarkup{}
		if err := json.Unmarshal([]byte(markup), m.ReplyMarkup); err != nil {
			f.t.Errorf("reply_markup %q: %v", markup, err)
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if f.blocked[chatID] {
		f.undelivered = append(f.undelivered, m)
		reply(w, http.StatusForbidden, "Forbidden: bot was blocked by the user", nil)
		return
	}
	f.sent = append(f.sent, m)
	reply(w, http.StatusOK, "", map[string]any{"message_id": len(f.sent), "date": 0,
		"chat": map[string]any{"id": chatID, "type": "private"}, "text": m.Text})
}

func reply(w http.ResponseWriter, code int, description string, result any) {
	body := map[string]any{"ok": code == http.StatusOK}
	if code == http.StatusOK {
		body["result"] = result
	} else {
		body["error_code"] = code
		body["description"] = description
	}
	json.NewEncoder(w).Encode(body)
}

var tagRe = regexp.MustCompile(`<(/?)([a-z-]+)[^>]*>`)

// CheckHTML accepts only balanced tags from the part of Telegram's HTML subset this bot uses.
func CheckHTML(text string) error {
	allowed := map[string]bool{"b": true, "i": true, "a": true, "code": true, "tg-spoiler": true, "blockquote": true}
	var open []string
	for _, m := range tagRe.FindAllStringSubmatch(text, -1) {
		closing, tag := m[1] != "", m[2]
		switch {
		case !allowed[tag]:
			return fmt.Errorf("unsupported tag <%s>", tag)
		case !closing:
			open = append(open, tag)
		case len(open) == 0 || open[len(open)-1] != tag:
			return fmt.Errorf("unbalanced </%s>", tag)
		default:
			open = open[:len(open)-1]
		}
	}
	if len(open) > 0 {
		return fmt.Errorf("unclosed <%s>", open[len(open)-1])
	}
	return nil
}
