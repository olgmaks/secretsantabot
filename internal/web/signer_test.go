package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// signInitData builds initData signed the way Telegram does, so tests can act as Mini App users.
func signInitData(botToken string, userID int64, firstName, username string, allowsWrite bool,
	startParam string, authDate int64) string {
	user := map[string]any{"id": userID, "first_name": firstName, "language_code": "uk", "allows_write_to_pm": allowsWrite}
	if username != "" {
		user["username"] = username
	}
	userJSON, _ := json.Marshal(user)
	fields := map[string]string{
		"auth_date": strconv.FormatInt(authDate, 10),
		"query_id":  "AAHtest" + strconv.FormatInt(userID, 10),
		"user":      string(userJSON),
	}
	if startParam != "" {
		fields["start_param"] = startParam
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	lines := make([]string, len(keys))
	for i, k := range keys {
		lines[i] = k + "=" + fields[k]
	}
	secret := hmacSHA256([]byte("WebAppData"), botToken)
	q := url.Values{}
	for k, v := range fields {
		q.Set(k, v)
	}
	q.Set("hash", hex.EncodeToString(hmacSHA256(secret, strings.Join(lines, "\n"))))
	return q.Encode()
}

func signedNow(botToken string, userID int64, firstName string) string {
	return signInitData(botToken, userID, firstName, "", true, "", time.Now().Unix())
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}
