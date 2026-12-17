// Package store persists users and events.
package store

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/olgmaks/secretsantabot/internal/model"
)

// Default collection names.
const (
	UsersCollection  = "users"
	EventsCollection = "events"
)

// Firestore keeps users in one collection (keyed by Telegram id) and events in
// another (keyed by invite code). Joins and draws run in transactions.
type Firestore struct {
	client *firestore.Client
	users  *firestore.CollectionRef
	events *firestore.CollectionRef
}

func NewFirestore(client *firestore.Client, usersCollection, eventsCollection string) *Firestore {
	return &Firestore{
		client: client,
		users:  client.Collection(usersCollection),
		events: client.Collection(eventsCollection),
	}
}

func (f *Firestore) User(ctx context.Context, id int64) (*model.User, error) {
	snap, err := f.users.Doc(strconv.FormatInt(id, 10)).Get(ctx)
	if status.Code(err) == codes.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get user %d: %w", id, err)
	}
	var u model.User
	if err := snap.DataTo(&u); err != nil {
		return nil, fmt.Errorf("decode user %d: %w", id, err)
	}
	return &u, nil
}

func (f *Firestore) SaveUser(ctx context.Context, u model.User) error {
	if _, err := f.users.Doc(strconv.FormatInt(u.ID, 10)).Set(ctx, u); err != nil {
		return fmt.Errorf("save user %d: %w", u.ID, err)
	}
	return nil
}

func (f *Firestore) Event(ctx context.Context, id string) (*model.Event, error) {
	snap, err := f.events.Doc(id).Get(ctx)
	if status.Code(err) == codes.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get event %s: %w", id, err)
	}
	return decodeEvent(snap)
}

func (f *Firestore) EventsOf(ctx context.Context, userID int64, limit int) ([]model.Event, error) {
	snaps, err := f.events.Where("participantIds", "array-contains", userID).Documents(ctx).GetAll()
	if err != nil {
		return nil, fmt.Errorf("events of %d: %w", userID, err)
	}
	events := make([]model.Event, 0, len(snaps))
	for _, snap := range snaps {
		e, err := decodeEvent(snap)
		if err != nil {
			return nil, err
		}
		events = append(events, *e)
	}
	sortNewestFirst(events)
	return events[:min(limit, len(events))], nil
}

func (f *Firestore) CreateEvent(ctx context.Context, id string, e *model.Event) (bool, error) {
	_, err := f.events.Doc(id).Create(ctx, e)
	if status.Code(err) == codes.AlreadyExists {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("create event %s: %w", id, err)
	}
	return true, nil
}

func (f *Firestore) AddParticipant(ctx context.Context, id string, u model.User) (model.JoinResult, error) {
	ref := f.events.Doc(id)
	var result model.JoinResult
	err := f.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			result = model.JoinNotFound
			return nil
		}
		if err != nil {
			return err
		}
		e, err := decodeEvent(snap)
		if err != nil {
			return err
		}
		result = join(e, u)
		if result != model.Joined {
			return nil
		}
		return tx.Update(ref, []firestore.Update{
			{Path: "participants", Value: e.Participants},
			{Path: "participantIds", Value: e.ParticipantIDs},
		})
	})
	if err != nil {
		return 0, fmt.Errorf("join event %s: %w", id, err)
	}
	return result, nil
}

func (f *Firestore) DrawAndClose(ctx context.Context, id string, adminID int64,
	assign func([]model.User) []model.Pair) (model.DrawResult, error) {
	ref := f.events.Doc(id)
	var result model.DrawResult
	err := f.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			result = model.DrawResult{Status: model.DrawNotFound}
			return nil
		}
		if err != nil {
			return err
		}
		e, err := decodeEvent(snap)
		if err != nil {
			return err
		}
		result = draw(e, adminID, assign)
		if result.Status != model.DrawDone {
			return nil
		}
		return tx.Update(ref, []firestore.Update{
			{Path: "status", Value: e.Status},
			{Path: "assignments", Value: e.Assignments},
		})
	})
	if err != nil {
		return model.DrawResult{}, fmt.Errorf("draw event %s: %w", id, err)
	}
	return result, nil
}

func decodeEvent(snap *firestore.DocumentSnapshot) (*model.Event, error) {
	var e model.Event
	if err := snap.DataTo(&e); err != nil {
		return nil, fmt.Errorf("decode event %s: %w", snap.Ref.ID, err)
	}
	e.ID = snap.Ref.ID
	return &e, nil
}

// join adds u to e if allowed. Shared by the stores so they behave the same.
func join(e *model.Event, u model.User) model.JoinResult {
	switch {
	case e.HasParticipant(u.ID):
		return model.AlreadyParticipant
	case !e.IsOpen():
		return model.EventClosed
	}
	e.Participants = append(e.Participants, u)
	e.ParticipantIDs = make([]int64, len(e.Participants))
	for i, p := range e.Participants {
		e.ParticipantIDs[i] = p.ID
	}
	return model.Joined
}

// draw assigns pairs and closes e if allowed. Shared by the stores so they behave the same.
func draw(e *model.Event, adminID int64, assign func([]model.User) []model.Pair) model.DrawResult {
	switch {
	case !e.IsAdmin(adminID):
		return model.DrawResult{Status: model.DrawNotAdmin}
	case !e.IsOpen():
		return model.DrawResult{Status: model.DrawAlreadyClosed}
	}
	pairs := assign(e.Participants)
	if len(pairs) == 0 {
		return model.DrawResult{Status: model.DrawTooFewParticipants}
	}
	e.Status = model.StatusClosed
	e.Assignments = make(map[string]int64, len(pairs))
	for _, p := range pairs {
		e.Assignments[strconv.FormatInt(p.Giver.ID, 10)] = p.Receiver.ID
	}
	return model.DrawResult{Status: model.DrawDone, Event: e, Pairs: pairs}
}

func sortNewestFirst(events []model.Event) {
	slices.SortStableFunc(events, func(a, b model.Event) int { return cmp.Compare(b.CreatedAt, a.CreatedAt) })
}
