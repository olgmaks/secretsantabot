package config_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/olgmaks/secretsantabot/internal/config"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestDefaults(t *testing.T) {
	c, err := config.FromEnv(env(map[string]string{"TELEGRAM_BOT_API_TOKEN": "123:abc"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != "8080" || c.PublicURL != "" || c.BotUsername != "SecretSaintNicholasBot" ||
		c.CreatorID != 428951355 || c.FirebaseDatabaseID != "default" || c.InitDataMaxAge != 24*time.Hour ||
		c.FirebaseCredentials != nil {
		t.Errorf("defaults: %+v", c)
	}
}

func TestDocumentedVariables(t *testing.T) {
	c, err := config.FromEnv(env(map[string]string{
		"TELEGRAM_BOT_API_TOKEN":    "123:abc",
		"PUBLIC_URL":                "https://santa.example.com",
		"TELEGRAM_BOT_API_USERNAME": "OtherBot",
		"TELEGRAM_BOT_CREATOR_ID":   "42",
		"FIREBASE_CREDENTIALS":      "e30=",
		"FIREBASE_PROJECT_ID":       "my-project",
		"FIREBASE_DATABASE_ID":      "other-db",
		"PORT":                      "9000",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.BotToken != "123:abc" || c.PublicURL != "https://santa.example.com" || c.BotUsername != "OtherBot" ||
		c.CreatorID != 42 || !bytes.Equal(c.FirebaseCredentials, []byte("{}")) || c.FirebaseProjectID != "my-project" ||
		c.FirebaseDatabaseID != "other-db" || c.Port != "9000" {
		t.Errorf("%+v", c)
	}
}

func TestCredentialsAsRawJSON(t *testing.T) {
	c, err := config.FromEnv(env(map[string]string{"TELEGRAM_BOT_API_TOKEN": "t", "FIREBASE_CREDENTIALS": ` {"type":"service_account"} `}))
	if err != nil || string(c.FirebaseCredentials) != `{"type":"service_account"}` {
		t.Errorf("%q %v", c.FirebaseCredentials, err)
	}
}

func TestErrors(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"no token":    {},
		"bad creator": {"TELEGRAM_BOT_API_TOKEN": "t", "TELEGRAM_BOT_CREATOR_ID": "x"},
		"bad creds":   {"TELEGRAM_BOT_API_TOKEN": "t", "FIREBASE_CREDENTIALS": "%%%"},
		"bad max age": {"TELEGRAM_BOT_API_TOKEN": "t", "INIT_DATA_MAX_AGE": "1 day"},
	} {
		if _, err := config.FromEnv(env(vars)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}
