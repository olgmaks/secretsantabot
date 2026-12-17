// Package web serves the Telegram Mini App and receives Telegram's webhook.
//
// GET /app is a static shell; it loads screens from /app/ui/... as server-rendered HTML
// fragments, sending Telegram's signed initData with every request.
package web

import (
	"bytes"
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-telegram/bot/models"

	"github.com/olgmaks/secretsantabot/internal/model"
	"github.com/olgmaks/secretsantabot/internal/santa"
	"github.com/olgmaks/secretsantabot/internal/telegram"
)

//go:embed templates static
var assets embed.FS

var templates = template.Must(template.New("").Funcs(template.FuncMap{
	"plainName":    telegram.PlainName,
	"initial":      telegram.Initial,
	"participants": telegram.Participants,
	// avatar picks one of 7 avatar colours for a user id
	"avatar": func(id int64) int64 { return ((id % 7) + 7) % 7 },
}).ParseFS(assets, "templates/app.html", "templates/screens/*.html"))

// UpdateHandler processes one Telegram update.
type UpdateHandler func(ctx context.Context, update *models.Update)

// Server is the app's HTTP side.
type Server struct {
	service   *santa.Service
	chatLog   *telegram.ChatLog
	links     *telegram.Links
	validator *InitDataValidator
	onUpdate  UpdateHandler
	secret    string
}

func NewServer(service *santa.Service, chatLog *telegram.ChatLog, links *telegram.Links,
	validator *InitDataValidator, onUpdate UpdateHandler, botToken string) *Server {
	return &Server{
		service:   service,
		chatLog:   chatLog,
		links:     links,
		validator: validator,
		onUpdate:  onUpdate,
		secret:    telegram.WebhookSecret(botToken),
	}
}

// Handler returns all routes.
func (s *Server) Handler() http.Handler {
	ui := http.NewServeMux()
	ui.HandleFunc("GET /app/ui/home", s.home)
	ui.HandleFunc("GET /app/ui/new", s.newEvent)
	ui.HandleFunc("POST /app/ui/events", s.create)
	ui.HandleFunc("GET /app/ui/events/{id}", s.event)
	ui.HandleFunc("POST /app/ui/events/{id}/join", s.join)
	ui.HandleFunc("POST /app/ui/events/{id}/draw", s.draw)
	ui.HandleFunc("GET /app/ui/events/{id}/receiver", s.receiver)

	static, _ := fs.Sub(assets, "static")
	mux := http.NewServeMux()
	mux.Handle("/app/ui/", s.authenticated(ui))
	// The shell is also served at "/" and "/app/", so it works whichever of these URLs is configured
	// in BotFather (Telegram passes its launch data in the URL fragment, which works on any path).
	mux.HandleFunc("GET /{$}", s.shell)
	mux.HandleFunc("GET /app", s.shell)
	mux.HandleFunc("GET /app/{$}", s.shell)
	mux.Handle("GET /css/", http.FileServerFS(static))
	mux.Handle("GET /js/", http.FileServerFS(static))
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "OK") })
	mux.HandleFunc("POST "+telegram.WebhookPath, s.webhook)
	return mux
}

// authenticated lets through only requests with valid initData and puts the user into the context.
// A panicking screen shows the error screen instead of a dropped connection.
func (s *Server) authenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, ok := s.validator.Validate(r.Header.Get(InitDataHeader))
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		defer func() {
			if p := recover(); p != nil {
				s.fail(w, r, fmt.Errorf("panic: %v", p))
			}
		}()
		next.ServeHTTP(w, r.WithContext(withInitData(r.Context(), data)))
	})
}

// webhook receives updates from Telegram in webhook mode. Telegram sends the secret configured in
// setWebhook in a header, so nobody else can post fake updates.
func (s *Server) webhook(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
	if subtle.ConstantTimeCompare([]byte(token), []byte(s.secret)) != 1 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var update models.Update
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&update); err != nil {
		// Always acknowledge, otherwise Telegram keeps re-sending the same broken update
		slog.Error("could not decode webhook update", "error", err)
		return
	}
	s.onUpdate(r.Context(), &update)
}

func (s *Server) shell(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "app.html", struct{ BotURL string }{s.links.Bot()})
}

// ------------------------------------------------------------------ screens

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	me, err := s.service.WelcomeUser(r.Context(), initDataFrom(r.Context()).User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	events, err := s.service.EventsOf(r.Context(), me.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "home.html", struct {
		Me     model.User
		Events []model.Event
	}{me, events})
}

type newScreen struct {
	MaxLength    int
	Title, Error string
}

func (s *Server) newEvent(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "new.html", newScreen{MaxLength: santa.MaxTitleLength})
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	raw := r.PostFormValue("title")
	title, ok := santa.NormalizeTitle(raw)
	if !ok {
		s.render(w, r, "new.html", newScreen{
			MaxLength: santa.MaxTitleLength,
			Title:     raw,
			Error:     "Назва має бути від 1 до " + strconv.Itoa(santa.MaxTitleLength) + " символів і не починатися з «/»",
		})
		return
	}
	admin, err := s.service.WelcomeUser(r.Context(), initDataFrom(r.Context()).User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	e, err := s.service.CreateEvent(r.Context(), title, admin)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.chatLog.EventCreated(r.Context(), e)
	s.eventScreen(w, r, e, admin.ID, success("🎉 Подію створено! Надішліть друзям запрошення"))
}

func (s *Server) event(w http.ResponseWriter, r *http.Request) {
	me := initDataFrom(r.Context()).User
	e, err := s.service.Event(r.Context(), r.PathValue("id"))
	switch {
	case err != nil:
		s.fail(w, r, err)
	case e == nil:
		s.render(w, r, "not-found.html", nil)
	case e.HasParticipant(me.ID):
		s.eventScreen(w, r, e, me.ID, nil)
	case e.IsOpen():
		s.render(w, r, "join.html", struct{ Event *model.Event }{e})
	default:
		s.render(w, r, "closed.html", struct{ Event *model.Event }{e})
	}
}

func (s *Server) join(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	user, err := s.service.WelcomeUser(r.Context(), initDataFrom(r.Context()).User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	result, err := s.service.Join(r.Context(), id, user)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	e, err := s.service.Event(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if result == model.JoinNotFound || e == nil {
		s.render(w, r, "not-found.html", nil)
		return
	}
	switch result {
	case model.Joined:
		s.chatLog.Joined(r.Context(), e, user)
		s.eventScreen(w, r, e, user.ID, success("🎉 Ви в грі! Чекаємо на жеребкування"))
	case model.AlreadyParticipant:
		s.eventScreen(w, r, e, user.ID, nil)
	default:
		s.render(w, r, "closed.html", struct{ Event *model.Event }{e})
	}
}

func (s *Server) draw(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	me := initDataFrom(r.Context()).User
	result, err := s.service.Draw(r.Context(), id, me.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if result.Status == model.DrawDone {
		notDelivered := s.chatLog.Drawn(r.Context(), result)
		total := len(result.Pairs)
		delivered := total - len(notDelivered)
		b := success("✅ Жеребкування проведено! Усі " + strconv.Itoa(delivered) + " отримали повідомлення")
		if len(notDelivered) > 0 {
			names := make([]string, len(notDelivered))
			for i, u := range notDelivered {
				names[i] = telegram.PlainName(u)
			}
			b = &Banner{Kind: "warning", Haptic: "warning", Text: "✅ Жеребкування проведено. Надіслано " +
				strconv.Itoa(delivered) + " з " + strconv.Itoa(total) + ". Не вдалося написати: " +
				strings.Join(names, ", ") + " — вони побачать результат тут, у застосунку"}
		}
		s.eventScreen(w, r, result.Event, me.ID, b)
		return
	}
	e, err := s.service.Event(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if e == nil || !e.HasParticipant(me.ID) {
		s.render(w, r, "not-found.html", nil)
		return
	}
	var b *Banner
	switch result.Status {
	case model.DrawNotAdmin:
		b = &Banner{Kind: "error", Haptic: "error", Text: "Провести жеребкування може лише організатор 👑"}
	case model.DrawAlreadyClosed:
		b = &Banner{Kind: "info", Text: "Жеребкування вже проведено 🔒"}
	case model.DrawTooFewParticipants:
		b = &Banner{Kind: "error", Haptic: "error",
			Text: "Потрібно щонайменше " + strconv.Itoa(santa.MinParticipants) + " учасники — запросіть друзів"}
	}
	s.eventScreen(w, r, e, me.ID, b)
}

func (s *Server) receiver(w http.ResponseWriter, r *http.Request) {
	me := initDataFrom(r.Context()).User
	e, err := s.service.Event(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if e == nil || !e.HasParticipant(me.ID) {
		s.render(w, r, "not-found.html", nil)
		return
	}
	receiver, ok := e.ReceiverOf(me.ID)
	if !ok {
		s.eventScreen(w, r, e, me.ID, &Banner{Kind: "info", Text: "Жеребкування ще не проведено"})
		return
	}
	s.render(w, r, "receiver.html", struct {
		Event    *model.Event
		Receiver model.User
	}{e, receiver})
}

// ------------------------------------------------------------------ helpers

// Banner is a message shown on top of a screen. Kind is a CSS modifier, Haptic a Telegram haptic type.
type Banner struct {
	Kind, Text, Haptic string
}

func success(text string) *Banner { return &Banner{Kind: "success", Text: text, Haptic: "success"} }

type eventScreen struct {
	Event                             *model.Event
	IsAdmin, CanDraw                  bool
	InviteLink, ShareURL              string
	Banner                            *Banner
	MainText, MainAction, MainConfirm string
}

func (s *Server) eventScreen(w http.ResponseWriter, r *http.Request, e *model.Event, viewerID int64, b *Banner) {
	invite := s.links.Invite(e.ID)
	isAdmin := e.IsAdmin(viewerID)
	data := eventScreen{
		Event:      e,
		IsAdmin:    isAdmin,
		CanDraw:    e.IsOpen() && isAdmin && e.ParticipantCount() >= santa.MinParticipants,
		InviteLink: invite,
		ShareURL:   telegram.ShareURL(invite, telegram.ShareText(e)),
		Banner:     b,
	}
	// Telegram's main button at the bottom: the one next step for this viewer
	switch {
	case data.CanDraw:
		data.MainText = "🎲 Провести жеребкування"
		data.MainAction = "post:/app/ui/events/" + e.ID + "/draw"
		data.MainConfirm = "Провести жеребкування для " + telegram.Participants(e.ParticipantCount()) +
			"? Після цього реєстрацію буде закрито, а кожен отримає ім'я свого підопічного."
	case !e.IsOpen():
		data.MainText = "🎁 Кому я дарую?"
		data.MainAction = "get:/app/ui/events/" + e.ID + "/receiver"
	}
	s.render(w, r, "event.html", data)
}

// render executes a template into a buffer first, so a template error becomes a clean 500.
func (s *Server) render(w http.ResponseWriter, r *http.Request, name string, data any) {
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, name, data); err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	buf.WriteTo(w)
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("Mini App request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	if err := templates.ExecuteTemplate(w, "error.html", nil); err != nil {
		slog.Error("could not render the error screen", "error", err)
	}
}
