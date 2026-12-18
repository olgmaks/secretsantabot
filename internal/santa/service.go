// Package santa implements the Secret Santa rules: events, joining and the draw.
package santa

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/olgmaks/secretsantabot/internal/model"
)

// eventsLimit is how many events the home screen lists.
const eventsLimit = 20

// Store persists users and events.
//
// Lookups return model.ErrNotFound for unknown ids. UpdateEvent must be atomic: it reads the event,
// calls update and, if update returns true, writes the changed event, so concurrent joins and draws
// cannot overwrite each other. update may run more than once (transactions retry) and must not have
// side effects beyond the event it is given.
type Store interface {
	User(ctx context.Context, id int64) (model.SecretSantaUser, error)
	SaveUser(ctx context.Context, u model.SecretSantaUser) error

	Event(ctx context.Context, id string) (model.SecretSantaEvent, error)
	// EventsOf returns up to limit events userID takes part in, newest first.
	EventsOf(ctx context.Context, userID int64, limit int) ([]model.SecretSantaEvent, error)
	// CreateEvent stores e under e.ID and returns model.ErrAlreadyExists if that id is taken.
	CreateEvent(ctx context.Context, e model.SecretSantaEvent) error
	UpdateEvent(ctx context.Context, id string, update func(e *model.SecretSantaEvent) (bool, error)) error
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
func (s *Service) WelcomeUser(
	ctx context.Context,
	current model.SecretSantaUser,
) (model.SecretSantaUser, error) {
	existing, err := s.store.User(ctx, current.ID)
	switch {
	case err == nil && existing == current:
		return current, nil
	case err == nil:
		slog.Info("updating user", "id", current.ID)
	case errors.Is(err, model.ErrNotFound):
		slog.Info("creating new user", "id", current.ID)
	default:
		return model.SecretSantaUser{}, err
	}
	return current, s.store.SaveUser(ctx, current)
}

// Event returns model.ErrNotFound if there is no event with this id.
func (s *Service) Event(ctx context.Context, id string) (model.SecretSantaEvent, error) {
	if !model.ValidEventID(id) {
		return model.SecretSantaEvent{}, model.ErrNotFound
	}
	return s.store.Event(ctx, id)
}

// EventsOf lists the events a user takes part in, newest first.
func (s *Service) EventsOf(ctx context.Context, userID int64) ([]model.SecretSantaEvent, error) {
	return s.store.EventsOf(ctx, userID, eventsLimit)
}

// CreateEvent creates an open event with the admin as its first participant and a fresh invite code.
func (s *Service) CreateEvent(
	ctx context.Context,
	title string,
	admin model.SecretSantaUser,
) (model.SecretSantaEvent, error) {
	e := model.SecretSantaEvent{
		Title:          title,
		Admin:          admin,
		Participants:   []model.SecretSantaUser{admin},
		ParticipantIDs: []int64{admin.ID},
		Status:         model.StatusOpen,
		CreatedAt:      s.now().UnixMilli(),
	}
	for range 5 {
		e.ID = newCode()
		err := s.store.CreateEvent(ctx, e)
		if err == nil {
			return e, nil
		}
		if !errors.Is(err, model.ErrAlreadyExists) {
			return model.SecretSantaEvent{}, err
		}
	}
	return model.SecretSantaEvent{}, errors.New("could not generate a unique event code")
}

// Join adds u to the event. It returns the event as it is after the attempt
// (unset when the result is model.JoinNotFound).
func (s *Service) Join(
	ctx context.Context,
	eventID string,
	u model.SecretSantaUser,
) (model.JoinResult, model.SecretSantaEvent, error) {
	if !model.ValidEventID(eventID) {
		return model.JoinNotFound, model.SecretSantaEvent{}, nil
	}
	var (
		result model.JoinResult
		event  model.SecretSantaEvent
	)
	err := s.store.UpdateEvent(ctx, eventID, func(e *model.SecretSantaEvent) (bool, error) {
		result = join(e, u)
		event = *e
		return result == model.Joined, nil
	})
	if errors.Is(err, model.ErrNotFound) {
		return model.JoinNotFound, model.SecretSantaEvent{}, nil
	}
	if err != nil {
		return 0, model.SecretSantaEvent{}, fmt.Errorf("join event %s: %w", eventID, err)
	}
	return result, event, nil
}

// Draw assigns everyone a receiver and closes the event, if adminID organises it.
func (s *Service) Draw(ctx context.Context, eventID string, adminID int64) (model.DrawResult, error) {
	if !model.ValidEventID(eventID) {
		return model.DrawResult{Status: model.DrawNotFound}, nil
	}
	var result model.DrawResult
	err := s.store.UpdateEvent(ctx, eventID, func(e *model.SecretSantaEvent) (bool, error) {
		result = draw(e, adminID, AssignPairs)
		return result.Status == model.DrawDone, nil
	})
	if errors.Is(err, model.ErrNotFound) {
		return model.DrawResult{Status: model.DrawNotFound}, nil
	}
	if err != nil {
		return model.DrawResult{}, fmt.Errorf("draw event %s: %w", eventID, err)
	}
	return result, nil
}
