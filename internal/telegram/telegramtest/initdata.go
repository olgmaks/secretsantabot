package telegramtest

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// InitData describes a Mini App launch to sign.
type InitData struct {
	UserID          int64
	FirstName       string
	Username        string
	AllowsWriteToPM bool
	StartParam      string
	// AuthDate defaults to now.
	AuthDate time.Time
}

// Sign builds the initData string Telegram would pass to the Mini App, signed for botToken
// (https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app).
func Sign(botToken string, d InitData) string {
	user := map[string]any{
		"id":                 d.UserID,
		"first_name":         d.FirstName,
		"language_code":      "uk",
		"allows_write_to_pm": d.AllowsWriteToPM,
	}
	if d.Username != "" {
		user["username"] = d.Username
	}
	userJSON, _ := json.Marshal(user)
	authDate := d.AuthDate
	if authDate.IsZero() {
		authDate = time.Now()
	}
	fields := map[string]string{
		"auth_date": strconv.FormatInt(authDate.Unix(), 10),
		"query_id":  "AAHtest" + strconv.FormatInt(d.UserID, 10),
		"user":      string(userJSON),
	}
	if d.StartParam != "" {
		fields["start_param"] = d.StartParam
	}

	var lines []string
	for _, k := range slices.Sorted(maps.Keys(fields)) {
		lines = append(lines, k+"="+fields[k])
	}
	secret := hmacSHA256([]byte("WebAppData"), botToken)
	q := url.Values{}
	for k, v := range fields {
		q.Set(k, v)
	}
	q.Set("hash", hex.EncodeToString(hmacSHA256(secret, strings.Join(lines, "\n"))))
	return q.Encode()
}

// SignUser signs a launch by a user who allows the bot to write, authenticated now.
func SignUser(botToken string, userID int64, firstName string) string {
	return Sign(botToken, InitData{UserID: userID, FirstName: firstName, AllowsWriteToPM: true})
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}
