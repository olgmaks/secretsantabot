package controllers

import (
	"context"
	"time"

	"github.com/go-telegram/bot"

	"github.com/olgmaks/secretsantabot/internal/config"
	"github.com/olgmaks/secretsantabot/internal/models"
)

// InitDataHeader carries Telegram's signed initData on every Mini App request (no cookies:
// Telegram Web runs Mini Apps in an iframe where cookies are often blocked).
const InitDataHeader = "X-Telegram-Init-Data"

// InitData is the verified identity of a Mini App user.
type InitData struct {
	User models.SecretSantaUser
	// CanWriteToPM tells whether the bot may send this user private messages.
	CanWriteToPM bool
	// StartParam is the "startapp" parameter of the link that opened the app (an event code), may be empty.
	StartParam string
	AuthDate   int64
}

// InitDataValidator verifies the initData string Telegram passes to a Mini App
// (https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app)
// and rejects data older than maxAge.
type InitDataValidator struct {
	token  string
	maxAge time.Duration
}

// NewInitDataValidator checks initData against cfg's bot token and accepts it for cfg.InitDataMaxAge.
func NewInitDataValidator(cfg config.Config) *InitDataValidator {
	return &InitDataValidator{token: cfg.BotToken, maxAge: cfg.InitDataMaxAge}
}

// Validate returns the verified user, or false if the data is missing, forged, malformed or too old.
func (v *InitDataValidator) Validate(raw string) (InitData, bool) {
	return v.ValidateAt(raw, time.Now())
}

// ValidateAt is Validate as of the time now.
func (v *InitDataValidator) ValidateAt(
	raw string,
	now time.Time,
) (InitData, bool) {
	if raw == "" {
		return InitData{}, false
	}
	data, err := bot.ValidateWebAppInitData(raw, v.token)
	if err != nil || data.User == nil || data.User.ID == 0 {
		return InitData{}, false
	}
	age := now.Unix() - int64(data.AuthDate)
	if age > int64(v.maxAge/time.Second) || age < -300 {
		return InitData{}, false
	}
	u := data.User
	return InitData{
		User: models.SecretSantaUser{
			ID:        u.ID,
			FirstName: u.FirstName,
			LastName:  u.LastName,
			Username:  u.Username,
		},
		CanWriteToPM: u.AllowsWriteToPM,
		StartParam:   data.StartParam,
		AuthDate:     int64(data.AuthDate),
	}, true
}

type initDataKey struct{}

func withInitData(ctx context.Context, d InitData) context.Context {
	return context.WithValue(ctx, initDataKey{}, d)
}

// currentUser is the verified Mini App user of the request.
func currentUser(ctx context.Context) models.SecretSantaUser {
	d, _ := ctx.Value(initDataKey{}).(InitData)
	return d.User
}
