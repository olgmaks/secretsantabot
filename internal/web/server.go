// Package web serves the Telegram Mini App and receives Telegram's webhook.
//
// GET /app is a static shell; it loads screens from /app/ui/... as server-rendered HTML
// fragments, sending Telegram's signed initData with every request.
package web

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"

	"github.com/go-telegram/bot/models"

	"github.com/olgmaks/secretsantabot/internal/santa"
	"github.com/olgmaks/secretsantabot/internal/telegram"
)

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

func NewServer(
	service *santa.Service,
	chatLog *telegram.ChatLog,
	links *telegram.Links,
	validator *InitDataValidator,
	onUpdate UpdateHandler,
	botToken string,
) *Server {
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

	static, err := fs.Sub(assets, "static")
	if err != nil {
		panic(err) // the directory is embedded, so this cannot happen
	}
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

func (s *Server) shell(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "app.html", struct{ BotURL string }{s.links.Bot()})
}
