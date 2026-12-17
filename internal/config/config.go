// Package config reads the app's settings from environment variables (documented in ENV.md).
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port        string
	PublicURL   string
	BotToken    string
	BotUsername string
	// TelegramAPIURL is the Bot API server, e.g. a self-hosted one; empty means api.telegram.org.
	TelegramAPIURL string
	CreatorID      int64

	// FirebaseCredentials is a service-account key as JSON, already decoded from base64 if needed.
	// Empty means Application Default Credentials (e.g. GOOGLE_APPLICATION_CREDENTIALS).
	FirebaseCredentials []byte
	FirebaseProjectID   string
	FirebaseDatabaseID  string
	EmulatorHost        string

	UsersCollection  string
	EventsCollection string
	InitDataMaxAge   time.Duration
}

// FromEnv reads the configuration from the environment via getenv (os.Getenv in production).
func FromEnv(getenv func(string) string) (Config, error) {
	get := func(key, fallback string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return fallback
	}
	c := Config{
		Port:               get("PORT", "8080"),
		PublicURL:          get("PUBLIC_URL", ""),
		BotToken:           get("TELEGRAM_BOT_API_TOKEN", ""),
		BotUsername:        get("TELEGRAM_BOT_API_USERNAME", "SecretSaintNicholasBot"),
		TelegramAPIURL:     get("TELEGRAM_API_URL", ""),
		FirebaseProjectID:  get("FIREBASE_PROJECT_ID", ""),
		FirebaseDatabaseID: get("FIREBASE_DATABASE_ID", "default"),
		EmulatorHost:       get("FIRESTORE_EMULATOR_HOST", ""),
		UsersCollection:    get("FIRESTORE_USERS_COLLECTION", "users"),
		EventsCollection:   get("FIRESTORE_EVENTS_COLLECTION", "events"),
	}
	if c.BotToken == "" {
		return c, errors.New("TELEGRAM_BOT_API_TOKEN is not set")
	}

	var err error
	if c.CreatorID, err = strconv.ParseInt(get("TELEGRAM_BOT_CREATOR_ID", "428951355"), 10, 64); err != nil {
		return c, fmt.Errorf("TELEGRAM_BOT_CREATOR_ID: %w", err)
	}
	if c.InitDataMaxAge, err = time.ParseDuration(get("INIT_DATA_MAX_AGE", "24h")); err != nil {
		return c, fmt.Errorf("INIT_DATA_MAX_AGE: %w", err)
	}
	if creds := get("FIREBASE_CREDENTIALS", ""); creds != "" {
		if c.FirebaseCredentials, err = decodeCredentials(creds); err != nil {
			return c, fmt.Errorf("FIREBASE_CREDENTIALS: %w", err)
		}
	}
	return c, nil
}

// decodeCredentials accepts raw JSON or base64-encoded JSON.
func decodeCredentials(s string) ([]byte, error) {
	if strings.HasPrefix(s, "{") {
		return []byte(s), nil
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}
	return nil, errors.New("neither JSON nor base64")
}
