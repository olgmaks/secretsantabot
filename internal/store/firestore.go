// Package store persists users and events in Firestore.
package store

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

	"github.com/olgmaks/secretsantabot/internal/model"
)

// Collection names.
const (
	UsersCollection  = "users"
	EventsCollection = "events"
)

// Firestore keeps users in one collection (keyed by Telegram id) and events in
// another (keyed by invite code). It implements santa.Store.
type Firestore struct {
	client *firestore.Client
	users  *firestore.CollectionRef
	events *firestore.CollectionRef
}

// FirestoreConfig says which Firestore database to use.
type FirestoreConfig struct {
	// ProjectID may be empty to take it from the credentials.
	ProjectID  string
	DatabaseID string
	// Credentials is a service-account key as JSON; empty means Application Default Credentials
	// (e.g. GOOGLE_APPLICATION_CREDENTIALS).
	Credentials []byte
}

// OpenFirestore connects to Firestore with the default collections. Close it when done.
func OpenFirestore(ctx context.Context, cfg FirestoreConfig) (*Firestore, error) {
	var opts []option.ClientOption
	if len(cfg.Credentials) > 0 {
		opts = append(opts, option.WithAuthCredentialsJSON(option.ServiceAccount, cfg.Credentials))
	} else {
		slog.Info("no Firebase credentials given, using Application Default Credentials")
	}
	projectID := cmp.Or(cfg.ProjectID, firestore.DetectProjectID)
	client, err := firestore.NewClientWithDatabase(ctx, projectID, cfg.DatabaseID, opts...)
	if err != nil {
		return nil, fmt.Errorf("connect to Firestore: %w", err)
	}
	slog.Info("using Firestore", "database", cfg.DatabaseID)
	return NewFirestore(client, UsersCollection, EventsCollection), nil
}

// NewFirestore uses an existing client and the given collections.
func NewFirestore(client *firestore.Client, usersCollection, eventsCollection string) *Firestore {
	return &Firestore{
		client: client,
		users:  client.Collection(usersCollection),
		events: client.Collection(eventsCollection),
	}
}

// Close closes the client.
func (f *Firestore) Close() error { return f.client.Close() }

func (f *Firestore) User(ctx context.Context, id int64) (model.SecretSantaUser, error) {
	var u model.SecretSantaUser
	if err := get(ctx, f.users.Doc(strconv.FormatInt(id, 10)), &u); err != nil {
		return model.SecretSantaUser{}, fmt.Errorf("get user %d: %w", id, err)
	}
	return u, nil
}

func (f *Firestore) SaveUser(ctx context.Context, u model.SecretSantaUser) error {
	if _, err := f.users.Doc(strconv.FormatInt(u.ID, 10)).Set(ctx, u); err != nil {
		return fmt.Errorf("save user %d: %w", u.ID, err)
	}
	return nil
}

func (f *Firestore) Event(ctx context.Context, id string) (model.SecretSantaEvent, error) {
	var e model.SecretSantaEvent
	if err := get(ctx, f.events.Doc(id), &e); err != nil {
		return model.SecretSantaEvent{}, fmt.Errorf("get event %s: %w", id, err)
	}
	e.ID = id
	return e, nil
}

func (f *Firestore) EventsOf(ctx context.Context, userID int64, limit int) ([]model.SecretSantaEvent, error) {
	snaps, err := f.events.Where("participantIds", "array-contains", userID).Documents(ctx).GetAll()
	if err != nil {
		return nil, fmt.Errorf("events of %d: %w", userID, err)
	}
	events := make([]model.SecretSantaEvent, 0, len(snaps))
	for _, snap := range snaps {
		var e model.SecretSantaEvent
		if err := snap.DataTo(&e); err != nil {
			return nil, fmt.Errorf("decode event %s: %w", snap.Ref.ID, err)
		}
		e.ID = snap.Ref.ID
		events = append(events, e)
	}
	// Sorted here rather than in the query, which would need a composite index
	slices.SortStableFunc(events, func(a, b model.SecretSantaEvent) int {
		return cmp.Compare(b.CreatedAt, a.CreatedAt)
	})
	return events[:min(limit, len(events))], nil
}

func (f *Firestore) CreateEvent(ctx context.Context, e model.SecretSantaEvent) error {
	_, err := f.events.Doc(e.ID).Create(ctx, e)
	if status.Code(err) == codes.AlreadyExists {
		return model.ErrAlreadyExists
	}
	if err != nil {
		return fmt.Errorf("create event %s: %w", e.ID, err)
	}
	return nil
}

// UpdateEvent runs update in a transaction, which Firestore retries on contention.
func (f *Firestore) UpdateEvent(
	ctx context.Context,
	id string,
	update func(e *model.SecretSantaEvent) (bool, error),
) error {
	ref := f.events.Doc(id)
	err := f.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return model.ErrNotFound
		}
		if err != nil {
			return err
		}
		var e model.SecretSantaEvent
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
	if errors.Is(err, model.ErrNotFound) {
		return model.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("update event %s: %w", id, err)
	}
	return nil
}

// get reads a document into v, translating "not found" into model.ErrNotFound.
func get(ctx context.Context, ref *firestore.DocumentRef, v any) error {
	snap, err := ref.Get(ctx)
	if status.Code(err) == codes.NotFound {
		return model.ErrNotFound
	}
	if err != nil {
		return err
	}
	return snap.DataTo(v)
}
