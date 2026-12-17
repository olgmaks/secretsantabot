// Package santa implements the Secret Santa rules: events, joining and the draw.
package santa

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/olgmaks/secretsantabot/internal/model"
)

const (
	// MaxTitleLength counts UTF-16 code units, like the HTML maxlength attribute of the title input.
	MaxTitleLength = 60
	// MinParticipants is the smallest group that can be drawn.
	MinParticipants = 2

	codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	codeLength   = 10
	eventsLimit  = 20
)

// Store persists users and events. Read-modify-write operations must be atomic,
// so concurrent joins and draws cannot overwrite each other.
type Store interface {
	// User returns nil if the user is unknown.
	User(ctx context.Context, id int64) (*model.User, error)
	SaveUser(ctx context.Context, u model.User) error

	// Event returns nil if there is no such event.
	Event(ctx context.Context, id string) (*model.Event, error)
	// EventsOf returns the events userID takes part in, newest first.
	EventsOf(ctx context.Context, userID int64, limit int) ([]model.Event, error)
	// CreateEvent stores e under id and returns false if that id is taken.
	CreateEvent(ctx context.Context, id string, e *model.Event) (bool, error)
	AddParticipant(ctx context.Context, id string, u model.User) (model.JoinResult, error)
	// DrawAndClose checks the event can be drawn, assigns pairs from its current participants,
	// stores the assignments and closes it, all atomically, so a double tap cannot draw twice.
	DrawAndClose(ctx context.Context, id string, adminID int64, assign func([]model.User) []model.Pair) (model.DrawResult, error)
}

// Service is the application logic on top of a Store.
type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store) *Service {
	return &Service{store: store, now: time.Now}
}

// WelcomeUser returns the stored user, creating it on first contact and refreshing
// the name if it changed in Telegram since.
func (s *Service) WelcomeUser(ctx context.Context, current model.User) (model.User, error) {
	existing, err := s.store.User(ctx, current.ID)
	if err != nil {
		return model.User{}, err
	}
	if existing != nil && *existing == current {
		return current, nil
	}
	if existing != nil {
		slog.Info("updating user", "id", current.ID)
	} else {
		slog.Info("creating new user", "id", current.ID)
	}
	return current, s.store.SaveUser(ctx, current)
}

// Event returns nil if there is no event with this id.
func (s *Service) Event(ctx context.Context, id string) (*model.Event, error) {
	if !model.ValidEventID(id) {
		return nil, nil
	}
	return s.store.Event(ctx, id)
}

// EventsOf lists the events a user takes part in, newest first.
func (s *Service) EventsOf(ctx context.Context, userID int64) ([]model.Event, error) {
	return s.store.EventsOf(ctx, userID, eventsLimit)
}

// CreateEvent creates an open event with the admin as its first participant and a fresh invite code.
func (s *Service) CreateEvent(ctx context.Context, title string, admin model.User) (*model.Event, error) {
	e := &model.Event{
		Title:          title,
		Admin:          admin,
		Participants:   []model.User{admin},
		ParticipantIDs: []int64{admin.ID},
		Status:         model.StatusOpen,
		CreatedAt:      s.now().UnixMilli(),
	}
	for range 5 {
		id := newCode()
		created, err := s.store.CreateEvent(ctx, id, e)
		if err != nil {
			return nil, err
		}
		if created {
			e.ID = id
			return e, nil
		}
	}
	return nil, errors.New("could not generate a unique event code")
}

func (s *Service) Join(ctx context.Context, eventID string, u model.User) (model.JoinResult, error) {
	if !model.ValidEventID(eventID) {
		return model.JoinNotFound, nil
	}
	return s.store.AddParticipant(ctx, eventID, u)
}

func (s *Service) Draw(ctx context.Context, eventID string, adminID int64) (model.DrawResult, error) {
	if !model.ValidEventID(eventID) {
		return model.DrawResult{Status: model.DrawNotFound}, nil
	}
	return s.store.DrawAndClose(ctx, eventID, adminID, AssignPairs)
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
func AssignPairs(participants []model.User) []model.Pair {
	if len(participants) < MinParticipants {
		return nil
	}
	shuffled := append([]model.User(nil), participants...)
	for i := len(shuffled) - 1; i > 0; i-- { // Fisher–Yates with a cryptographic source
		j := randIntN(i + 1)
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	}
	pairs := make([]model.Pair, len(shuffled))
	for i, giver := range shuffled {
		pairs[i] = model.Pair{Giver: giver, Receiver: shuffled[(i+1)%len(shuffled)]}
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
