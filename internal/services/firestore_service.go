package services

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/option"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/olgmaks/secretsantabot/internal/config"
	"github.com/olgmaks/secretsantabot/internal/models"
)

// Collection names.
const (
	UsersCollection  = "users"
	EventsCollection = "events"
)

// FirestoreService persists the state in Firestore: users in one collection (keyed by Telegram id)
// and events in another (keyed by invite code). It implements Repository.
type FirestoreService struct {
	client *firestore.Client
	users  *firestore.CollectionRef
	events *firestore.CollectionRef
}

// OpenFirestoreService connects to the Firestore database in cfg with the default collections.
// An empty project id is taken from the credentials; empty credentials mean Application Default
// Credentials (e.g. GOOGLE_APPLICATION_CREDENTIALS). Close it when done.
func OpenFirestoreService(ctx context.Context, cfg config.Config) (*FirestoreService, error) {
	var opts []option.ClientOption
	if len(cfg.FirebaseCredentials) > 0 {
		opts = append(opts, option.WithAuthCredentialsJSON(option.ServiceAccount, cfg.FirebaseCredentials))
	} else {
		slog.Info("no Firebase credentials given, using Application Default Credentials")
	}
	projectID := cmp.Or(cfg.FirebaseProjectID, firestore.DetectProjectID)
	client, err := firestore.NewClientWithDatabase(ctx, projectID, cfg.FirebaseDatabaseID, opts...)
	if err != nil {
		return nil, fmt.Errorf("connect to Firestore: %w", err)
	}
	slog.Info("using Firestore", "database", cfg.FirebaseDatabaseID)
	return NewFirestoreService(client, UsersCollection, EventsCollection), nil
}

// NewFirestoreService uses an existing client and the given collections.
func NewFirestoreService(
	client *firestore.Client,
	usersCollection string,
	eventsCollection string,
) *FirestoreService {
	return &FirestoreService{
		client: client,
		users:  client.Collection(usersCollection),
		events: client.Collection(eventsCollection),
	}
}

// NewFirestoreRepository returns db as the Repository, so the Repository bean is the
// FirestoreService instance, not a second connection.
func NewFirestoreRepository(db *FirestoreService) Repository { return db }

// Close closes the client.
func (f *FirestoreService) Close() error { return f.client.Close() }

func (f *FirestoreService) User(ctx context.Context, id int64) (models.SecretSantaUser, error) {
	var u models.SecretSantaUser
	if err := get(ctx, f.users.Doc(strconv.FormatInt(id, 10)), &u); err != nil {
		return models.SecretSantaUser{}, fmt.Errorf("get user %d: %w", id, err)
	}
	return u, nil
}

func (f *FirestoreService) SaveUser(ctx context.Context, u models.SecretSantaUser) error {
	if _, err := f.users.Doc(strconv.FormatInt(u.ID, 10)).Set(ctx, u); err != nil {
		return fmt.Errorf("save user %d: %w", u.ID, err)
	}
	return nil
}

func (f *FirestoreService) Event(ctx context.Context, id string) (models.SecretSantaEvent, error) {
	var e models.SecretSantaEvent
	if err := get(ctx, f.events.Doc(id), &e); err != nil {
		return models.SecretSantaEvent{}, fmt.Errorf("get event %s: %w", id, err)
	}
	e.ID = id
	return e, nil
}

func (f *FirestoreService) EventsOf(ctx context.Context, userID int64, limit int) ([]models.SecretSantaEvent, error) {
	snaps, err := f.events.Where("participantIds", "array-contains", userID).Documents(ctx).GetAll()
	if err != nil {
		return nil, fmt.Errorf("events of %d: %w", userID, err)
	}
	events := make([]models.SecretSantaEvent, 0, len(snaps))
	for _, snap := range snaps {
		var e models.SecretSantaEvent
		if err := snap.DataTo(&e); err != nil {
			return nil, fmt.Errorf("decode event %s: %w", snap.Ref.ID, err)
		}
		e.ID = snap.Ref.ID
		events = append(events, e)
	}
	// Sorted here rather than in the query, which would need a composite index
	slices.SortStableFunc(events, func(a, b models.SecretSantaEvent) int {
		return cmp.Compare(b.CreatedAt, a.CreatedAt)
	})
	return events[:min(limit, len(events))], nil
}

func (f *FirestoreService) CreateEvent(ctx context.Context, e models.SecretSantaEvent) error {
	_, err := f.events.Doc(e.ID).Create(ctx, e)
	if status.Code(err) == codes.AlreadyExists {
		return models.ErrAlreadyExists
	}
	if err != nil {
		return fmt.Errorf("create event %s: %w", e.ID, err)
	}
	return nil
}

// UpdateEvent runs update in a transaction, which Firestore retries on contention.
func (f *FirestoreService) UpdateEvent(
	ctx context.Context,
	id string,
	update func(e *models.SecretSantaEvent) (bool, error),
) error {
	ref := f.events.Doc(id)
	err := f.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		var e models.SecretSantaEvent
		if err := snap.DataTo(&e); err != nil {
			return fmt.Errorf("decode event: %w", err)
		}
		e.ID = id
		write, err := update(&e)
		if err != nil || !write {
			return err
		}
		return tx.Set(ref, e)
	})
	if errors.Is(err, models.ErrNotFound) {
		return models.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("update event %s: %w", id, err)
	}
	return nil
}

// get reads a document into v, translating "not found" into models.ErrNotFound.
func get(ctx context.Context, ref *firestore.DocumentRef, v any) error {
	snap, err := ref.Get(ctx)
	if status.Code(err) == codes.NotFound {
		return models.ErrNotFound
	}
	if err != nil {
		return err
	}
	return snap.DataTo(v)
}
