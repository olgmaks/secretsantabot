package web

import (
	"bytes"
	"embed"
	"html/template"
	"log/slog"
	"net/http"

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

// fail logs err and shows the error screen.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("Mini App request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	if err := templates.ExecuteTemplate(w, "error.html", nil); err != nil {
		slog.Error("could not render the error screen", "error", err)
	}
}
