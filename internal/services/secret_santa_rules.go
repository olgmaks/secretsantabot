package services

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/olgmaks/secretsantabot/internal/models"
)

const (
	// MaxTitleLength counts UTF-16 code units, like the HTML maxlength attribute of the title input.
	MaxTitleLength = 60
	// MinParticipants is the smallest group that can be drawn.
	MinParticipants = 2

	codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	codeLength   = 10
)

// join adds u to e if they may join.
func join(e *models.SecretSantaEvent, u models.SecretSantaUser) models.JoinResult {
	switch {
	case e.HasParticipant(u.ID):
		return models.AlreadyParticipant
	case !e.IsOpen():
		return models.EventClosed
	}
	e.Participants = append(e.Participants, u)
	e.ParticipantIDs = append(e.ParticipantIDs, u.ID)
	return models.Joined
}

// draw assigns pairs with assign and closes e, if adminID may draw it.
func draw(
	e *models.SecretSantaEvent,
	adminID int64,
	assign func([]models.SecretSantaUser) []models.Pair,
) models.DrawResult {
	switch {
	case !e.IsAdmin(adminID):
		return models.DrawResult{Status: models.DrawNotAdmin, Event: *e}
	case !e.IsOpen():
		return models.DrawResult{Status: models.DrawAlreadyClosed, Event: *e}
	}
	pairs := assign(e.Participants)
	if len(pairs) == 0 {
		return models.DrawResult{Status: models.DrawTooFewParticipants, Event: *e}
	}
	e.Status = models.StatusClosed
	e.Assignments = make(map[string]int64, len(pairs))
	for _, p := range pairs {
		e.Assignments[strconv.FormatInt(p.Giver.ID, 10)] = p.Receiver.ID
	}
	return models.DrawResult{Status: models.DrawDone, Event: *e, Pairs: pairs}
}

// NormalizeTitle cleans up a user-typed event title. It returns false if the title is
// blank, too long or looks like a bot command.
func NormalizeTitle(raw string) (string, bool) {
	title := strings.Join(strings.Fields(raw), " ")
	if title == "" || utf16Len(title) > MaxTitleLength || strings.HasPrefix(title, "/") {
		return "", false
	}
	return title, true
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// AssignPairs gives every participant exactly one receiver: shuffle, then each person
// gives to the next one in the list and the last gives to the first. It always terminates,
// nobody draws themselves, and everyone receives exactly one gift. It returns nil if there
// are too few participants and never modifies its input.
func AssignPairs(participants []models.SecretSantaUser) []models.Pair {
	if len(participants) < MinParticipants {
		return nil
	}
	shuffled := append([]models.SecretSantaUser(nil), participants...)
	for i := len(shuffled) - 1; i > 0; i-- { // Fisher–Yates with a cryptographic source
		j := randIntN(i + 1)
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	}
	pairs := make([]models.Pair, len(shuffled))
	for i, giver := range shuffled {
		pairs[i] = models.Pair{Giver: giver, Receiver: shuffled[(i+1)%len(shuffled)]}
	}
	return pairs
}

// newCode returns 10 characters from an alphabet without look-alikes (0/O, 1/l/I):
// about 58 bits of entropy, safe for deep links.
func newCode() string {
	var b strings.Builder
	for range codeLength {
		b.WriteByte(codeAlphabet[randIntN(len(codeAlphabet))])
	}
	return b.String()
}

func randIntN(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic(fmt.Sprintf("crypto/rand: %v", err)) // crypto/rand does not fail on supported platforms
	}
	return int(v.Int64())
}
