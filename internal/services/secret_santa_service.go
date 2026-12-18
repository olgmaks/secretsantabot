package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/olgmaks/secretsantabot/internal/models"
)

// eventsLimit is how many events the home screen lists.
const eventsLimit = 20

// SecretSantaService applies the Secret Santa rules on top of a Repository.
type SecretSantaService struct {
	repo Repository
	now  func() time.Time
}

func NewSecretSantaService(repo Repository) *SecretSantaService {
	return &SecretSantaService{repo: repo, now: time.Now}
}

// WelcomeUser returns the stored user, creating it on first contact and refreshing
// the name if it changed in Telegram since.
func (s *SecretSantaService) WelcomeUser(
	ctx context.Context,
	current models.SecretSantaUser,
) (models.SecretSantaUser, error) {
	existing, err := s.repo.User(ctx, current.ID)
	switch {
	case err == nil && existing == current:
		return current, nil
	case err == nil:
		slog.Info("updating user", "id", current.ID)
	case errors.Is(err, models.ErrNotFound):
		slog.Info("creating new user", "id", current.ID)
	default:
		return models.SecretSantaUser{}, err
	}
	return current, s.repo.SaveUser(ctx, current)
}

// Event returns models.ErrNotFound if there is no event with this id.
func (s *SecretSantaService) Event(ctx context.Context, id string) (models.SecretSantaEvent, error) {
	if !models.ValidEventID(id) {
		return models.SecretSantaEvent{}, models.ErrNotFound
	}
	return s.repo.Event(ctx, id)
}

// EventsOf lists the events a user takes part in, newest first.
func (s *SecretSantaService) EventsOf(ctx context.Context, userID int64) ([]models.SecretSantaEvent, error) {
	return s.repo.EventsOf(ctx, userID, eventsLimit)
}

// CreateEvent creates an open event with the admin as its first participant and a fresh invite code.
func (s *SecretSantaService) CreateEvent(
	ctx context.Context,
	title string,
	admin models.SecretSantaUser,
) (models.SecretSantaEvent, error) {
	e := models.SecretSantaEvent{
		Title:          title,
		Admin:          admin,
		Participants:   []models.SecretSantaUser{admin},
		ParticipantIDs: []int64{admin.ID},
		Status:         models.StatusOpen,
		CreatedAt:      s.now().UnixMilli(),
	}
	for range 5 {
		e.ID = newCode()
		err := s.repo.CreateEvent(ctx, e)
		if err == nil {
			return e, nil
		}
		if !errors.Is(err, models.ErrAlreadyExists) {
			return models.SecretSantaEvent{}, err
		}
	}
	return models.SecretSantaEvent{}, errors.New("could not generate a unique event code")
}

// Join adds u to the event. It returns the event as it is after the attempt
// (unset when the result is models.JoinNotFound).
func (s *SecretSantaService) Join(
	ctx context.Context,
	eventID string,
	u models.SecretSantaUser,
) (models.JoinResult, models.SecretSantaEvent, error) {
	if !models.ValidEventID(eventID) {
		return models.JoinNotFound, models.SecretSantaEvent{}, nil
	}
	var (
		result models.JoinResult
		event  models.SecretSantaEvent
	)
	err := s.repo.UpdateEvent(ctx, eventID, func(e *models.SecretSantaEvent) (bool, error) {
		result = join(e, u)
		event = *e
		return result == models.Joined, nil
	})
	if errors.Is(err, models.ErrNotFound) {
		return models.JoinNotFound, models.SecretSantaEvent{}, nil
	}
	if err != nil {
		return 0, models.SecretSantaEvent{}, fmt.Errorf("join event %s: %w", eventID, err)
	}
	return result, event, nil
}

// Draw assigns everyone a receiver and closes the event, if adminID organises it.
func (s *SecretSantaService) Draw(ctx context.Context, eventID string, adminID int64) (models.DrawResult, error) {
	if !models.ValidEventID(eventID) {
		return models.DrawResult{Status: models.DrawNotFound}, nil
	}
	var result models.DrawResult
	err := s.repo.UpdateEvent(ctx, eventID, func(e *models.SecretSantaEvent) (bool, error) {
		result = draw(e, adminID, AssignPairs)
		return result.Status == models.DrawDone, nil
	})
	if errors.Is(err, models.ErrNotFound) {
		return models.DrawResult{Status: models.DrawNotFound}, nil
	}
	if err != nil {
		return models.DrawResult{}, fmt.Errorf("draw event %s: %w", eventID, err)
	}
	return result, nil
}
