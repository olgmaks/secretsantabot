// Package views renders the Mini App: HTML templates (templates/), static assets (static/)
// and the page models the controllers fill in.
package views

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/olgmaks/secretsantabot/internal/services"
)

//go:embed templates static
var assets embed.FS

// Views renders pages and serves the static assets.
type Views struct {
	templates *template.Template
}

// New parses the templates. Display helpers (names, initials, plurals) come from texts.
func New(texts *services.TextMessageService) *Views {
	funcs := template.FuncMap{
		"plainName":    texts.PlainName,
		"initial":      texts.Initial,
		"participants": texts.Participants,
		// avatar picks one of 7 avatar colours for a user id
		"avatar": func(id int64) int64 { return ((id % 7) + 7) % 7 },
	}
	return &Views{
		templates: template.Must(template.New("").Funcs(funcs).
			ParseFS(assets, "templates/app.html", "templates/screens/*.html")),
	}
}

// Render executes a template into a buffer first, so a template error becomes a clean 500.
func (v *Views) Render(w http.ResponseWriter, r *http.Request, name string, data any) {
	var buf bytes.Buffer
	if err := v.templates.ExecuteTemplate(&buf, name, data); err != nil {
		v.Fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	buf.WriteTo(w)
}

// Fail logs err and shows the error screen.
func (v *Views) Fail(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("Mini App request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	if err := v.templates.ExecuteTemplate(w, ErrorTemplate, nil); err != nil {
		slog.Error("could not render the error screen", "error", err)
	}
}

// Static serves the CSS and JavaScript under /css/ and /js/.
func (v *Views) Static() http.Handler {
	static, err := fs.Sub(assets, "static")
	if err != nil {
		panic(err) // the directory is embedded, so this cannot happen
	}
	return http.FileServerFS(static)
}
