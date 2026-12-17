package web

import (
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-telegram/bot/models"
)

// maxUpdateSize limits webhook bodies; text updates are a few kilobytes.
const maxUpdateSize = 1 << 20

// webhook receives updates from Telegram in webhook mode. Telegram sends the secret configured in
// setWebhook in a header, so nobody else can post fake updates.
func (s *Server) webhook(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
	if subtle.ConstantTimeCompare([]byte(token), []byte(s.secret)) != 1 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var update models.Update
	body := http.MaxBytesReader(w, r.Body, maxUpdateSize)
	if err := json.NewDecoder(body).Decode(&update); err != nil {
		// Always acknowledge, otherwise Telegram keeps re-sending the same broken update
		slog.Error("could not decode webhook update", "error", err)
		return
	}
	s.onUpdate(r.Context(), &update)
}
