package controllers_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/olgmaks/secretsantabot/internal/config"
	"github.com/olgmaks/secretsantabot/internal/controllers"
	"github.com/olgmaks/secretsantabot/test/telegramtest"
)

const (
	unitToken = "123456:TEST-token_for-unit-tests"
	authDate  = 1765800000
	// Signed independently with a Python implementation of Telegram's algorithm.
	reference = "auth_date=1765800000&query_id=AAHdF6IQAAAAAN0XohDhrOrc" +
		"&start_param=Kx7mP2qRzA&user=%7B%22id%22%3A279058397%2C%22first_name%22%3A%22%D0%9C%D0%B0%D1%80%D1%96%D1%8F%22" +
		"%2C%22last_name%22%3A%22%D0%9F%D0%B5%D1%82%D1%80%D0%B5%D0%BD%D0%BA%D0%BE%22%2C%22username%22%3A%22maria%22" +
		"%2C%22language_code%22%3A%22uk%22%2C%22allows_write_to_pm%22%3Atrue%7D" +
		"&hash=da3b7cace022a8c51060f0c74952af160bee83ae05783842ece4d5803e181d47"
)

// clockedValidator validates as of a fixed time.
type clockedValidator struct {
	v   *controllers.InitDataValidator
	now time.Time
}

func (c clockedValidator) Validate(raw string) (controllers.InitData, bool) {
	return c.v.ValidateAt(raw, c.now)
}

func validatorAt(token string, unix int64) clockedValidator {
	return clockedValidator{v: controllers.NewInitDataValidator(config.Config{BotToken: token, InitDataMaxAge: 24 * time.Hour}), now: time.Unix(unix, 0)}
}

func TestAcceptsDataSignedByTelegramAlgorithm(t *testing.T) {
	d, ok := validatorAt(unitToken, authDate+60).Validate(reference)
	if !ok {
		t.Fatal("reference initData rejected")
	}
	if d.User.ID != 279058397 || d.User.FirstName != "Марія" || d.User.LastName != "Петренко" ||
		d.User.Username != "maria" || !d.CanWriteToPM || d.StartParam != "Kx7mP2qRzA" || d.AuthDate != authDate {
		t.Errorf("%+v", d)
	}
}

func TestRejectsTampering(t *testing.T) {
	v := validatorAt(unitToken, authDate+60)
	for name, data := range map[string]string{
		"changed user id":     strings.Replace(reference, "279058397", "279058398", 1),
		"changed start param": strings.Replace(reference, "Kx7mP2qRzA", "OtherEvent", 1),
		"wrong hash":          strings.Replace(reference, "hash=da3b", "hash=0000", 1),
		"no hash":             regexp.MustCompile(`&hash=[0-9a-f]+`).ReplaceAllString(reference, ""),
		"non-hex hash":        strings.Replace(reference, "hash=da3b", "hash=zz3b", 1),
	} {
		if _, ok := v.Validate(data); ok {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRejectsOtherBotsToken(t *testing.T) {
	if _, ok := validatorAt("999:other", authDate+60).Validate(reference); ok {
		t.Error("accepted data signed for another bot")
	}
}

func TestRejectsExpiredOrFutureData(t *testing.T) {
	if _, ok := validatorAt(unitToken, authDate+25*3600).Validate(reference); ok {
		t.Error("too old accepted")
	}
	if _, ok := validatorAt(unitToken, authDate-3600).Validate(reference); ok {
		t.Error("from the future accepted")
	}
	if _, ok := validatorAt(unitToken, authDate+23*3600).Validate(reference); !ok {
		t.Error("23h old rejected")
	}
	if _, ok := validatorAt(unitToken, authDate-60).Validate(reference); !ok {
		t.Error("small clock skew rejected")
	}
}

func TestRejectsGarbage(t *testing.T) {
	v := validatorAt(unitToken, authDate)
	for _, data := range []string{"", "hello", "user=%7Bbroken&hash=00", "&&&", "hash=", "=x"} {
		if _, ok := v.Validate(data); ok {
			t.Errorf("%q accepted", data)
		}
	}
	// correctly signed, but without a real user
	noUser := telegramtest.Sign(unitToken, telegramtest.InitData{AuthDate: time.Unix(authDate, 0)})
	if _, ok := v.Validate(noUser); ok {
		t.Error("data without a user id accepted")
	}
}

func TestSignerMatchesTelegramFormat(t *testing.T) {
	d, ok := validatorAt(unitToken, authDate).Validate(telegramtest.Sign(unitToken, telegramtest.InitData{
		UserID:     42,
		FirstName:  "Іван",
		Username:   "ivan",
		StartParam: "ABC",
		AuthDate:   time.Unix(authDate, 0),
	}))
	if !ok || d.User.ID != 42 || d.User.FirstName != "Іван" || d.User.Username != "ivan" || d.CanWriteToPM || d.StartParam != "ABC" {
		t.Errorf("%+v %v", d, ok)
	}
}
