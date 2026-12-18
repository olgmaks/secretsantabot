// Package controllers handles requests: the Mini App screens (MiniAppController), Telegram's
// webhook (WebhookController) and chat messages (BotController), and routes them.
package controllers

import (
	"fmt"
	"io"
	"net/http"

	"github.com/olgmaks/secretsantabot/internal/services"
	"github.com/olgmaks/secretsantabot/internal/views"
)

// NewRouter maps URLs to controllers.
func NewRouter(
	miniApp *MiniAppController,
	webhook *WebhookController,
	validator *InitDataValidator,
	pages *views.Views,
) http.Handler {
	ui := http.NewServeMux()
	ui.HandleFunc("GET /app/ui/home", miniApp.Home)
	ui.HandleFunc("GET /app/ui/new", miniApp.NewEvent)
	ui.HandleFunc("POST /app/ui/events", miniApp.CreateEvent)
	ui.HandleFunc("GET /app/ui/events/{id}", miniApp.Event)
	ui.HandleFunc("POST /app/ui/events/{id}/join", miniApp.Join)
	ui.HandleFunc("POST /app/ui/events/{id}/draw", miniApp.Draw)
	ui.HandleFunc("GET /app/ui/events/{id}/receiver", miniApp.Receiver)

	mux := http.NewServeMux()
	mux.Handle("/app/ui/", authenticated(validator, pages, ui))
	// The shell is also served at "/" and "/app/", so it works whichever of these URLs is configured
	// in BotFather (Telegram passes its launch data in the URL fragment, which works on any path).
	mux.HandleFunc("GET /{$}", miniApp.Shell)
	mux.HandleFunc("GET /app", miniApp.Shell)
	mux.HandleFunc("GET /app/{$}", miniApp.Shell)
	mux.Handle("GET /css/", pages.Static())
	mux.Handle("GET /js/", pages.Static())
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "OK") })
	mux.HandleFunc("POST "+services.WebhookPath, webhook.Receive)
	return mux
}

// authenticated lets through only requests with valid initData and puts the user into the context.
// A panicking screen shows the error screen instead of a dropped connection.
func authenticated(validator *InitDataValidator, pages *views.Views, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, ok := validator.Validate(r.Header.Get(InitDataHeader))
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		defer func() {
			if p := recover(); p != nil {
				pages.Fail(w, r, fmt.Errorf("panic: %v", p))
			}
		}()
		next.ServeHTTP(w, r.WithContext(withInitData(r.Context(), data)))
	})
}
