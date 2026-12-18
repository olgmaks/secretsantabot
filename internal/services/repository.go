package services

import (
	"context"

	"github.com/olgmaks/secretsantabot/internal/models"
)

// Repository persists users and events. FirestoreService is the production implementation.
//
// Lookups return models.ErrNotFound for unknown ids. UpdateEvent must be atomic: it reads the event,
// calls update and, if update returns true, writes the changed event, so concurrent joins and draws
// cannot overwrite each other. update may run more than once (transactions retry) and must not have
// side effects beyond the event it is given.
type Repository interface {
	User(ctx context.Context, id int64) (models.SecretSantaUser, error)
	SaveUser(ctx context.Context, u models.SecretSantaUser) error

	Event(ctx context.Context, id string) (models.SecretSantaEvent, error)
	// EventsOf returns up to limit events userID takes part in, newest first.
	EventsOf(ctx context.Context, userID int64, limit int) ([]models.SecretSantaEvent, error)
	// CreateEvent stores e under e.ID and returns models.ErrAlreadyExists if that id is taken.
	CreateEvent(ctx context.Context, e models.SecretSantaEvent) error
	UpdateEvent(
		ctx context.Context,
		id string,
		update func(e *models.SecretSantaEvent) (bool, error),
	) error
}
