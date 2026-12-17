package telegram

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/go-telegram/bot"
)

// MainAppStatus tells whether the bot has a Main Mini App configured in BotFather
// (Bot Settings → Configure Mini App). Only then do t.me/<bot>?startapp=<code> links open
// the app; otherwise Telegram silently opens the plain chat and drops the code. The answer
// is cached briefly, so enabling it in BotFather takes effect without a restart.
type MainAppStatus struct {
	api *bot.Bot
	ttl time.Duration

	mu        sync.Mutex
	enabled   bool
	checkedAt time.Time
}

func NewMainAppStatus(api *bot.Bot) *MainAppStatus {
	return &MainAppStatus{api: api, ttl: 5 * time.Minute}
}

// Enabled reports the cached status, refreshing it with getMe when it is stale.
func (m *MainAppStatus) Enabled() bool {
	m.mu.Lock()
	if time.Since(m.checkedAt) <= m.ttl {
		defer m.mu.Unlock()
		return m.enabled
	}
	m.checkedAt = time.Now() // other callers keep the cached answer while this one asks Telegram
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	me, err := m.api.GetMe(ctx)

	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		slog.Warn("could not check the bot's Main Mini App", "error", err)
		return m.enabled
	}
	if me.HasMainWebApp != m.enabled {
		if me.HasMainWebApp {
			slog.Info("Main Mini App is configured: invite links open the app directly")
		} else {
			slog.Info("no Main Mini App configured in BotFather: invite links go through the chat")
		}
	}
	m.enabled = me.HasMainWebApp
	return m.enabled
}
