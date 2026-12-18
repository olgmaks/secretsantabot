// Package storetest provides an in-memory Repository and a contract test for Repository implementations.
package storetest

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/olgmaks/secretsantabot/internal/models"
)

// Memory is an in-process store with the same semantics as the Firestore one.
// It implements services.Repository.
type Memory struct {
	mu     sync.Mutex
	users  map[int64]models.SecretSantaUser
	events map[string]models.SecretSantaEvent
}

func NewMemory() *Memory {
	return &Memory{users: map[int64]models.SecretSantaUser{}, events: map[string]models.SecretSantaEvent{}}
}

func (m *Memory) User(_ context.Context, id int64) (models.SecretSantaUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return models.SecretSantaUser{}, models.ErrNotFound
	}
	return u, nil
}

func (m *Memory) SaveUser(_ context.Context, u models.SecretSantaUser) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.users[u.ID] = u
	return nil
}

func (m *Memory) Event(_ context.Context, id string) (models.SecretSantaEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.events[id]
	if !ok {
		return models.SecretSantaEvent{}, models.ErrNotFound
	}
	return clone(e), nil
}

func (m *Memory) EventsOf(_ context.Context, userID int64, limit int) ([]models.SecretSantaEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var events []models.SecretSantaEvent
	for _, e := range m.events {
		if slices.Contains(e.ParticipantIDs, userID) {
			events = append(events, clone(e))
		}
	}
	slices.SortStableFunc(events, func(a, b models.SecretSantaEvent) int {
		return cmp.Compare(b.CreatedAt, a.CreatedAt)
	})
	return events[:min(limit, len(events))], nil
}

func (m *Memory) CreateEvent(_ context.Context, e models.SecretSantaEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, taken := m.events[e.ID]; taken {
		return models.ErrAlreadyExists
	}
	m.events[e.ID] = clone(e)
	return nil
}

func (m *Memory) UpdateEvent(
	_ context.Context,
	id string,
	update func(e *models.SecretSantaEvent) (bool, error),
) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	stored, ok := m.events[id]
	if !ok {
		return models.ErrNotFound
	}
	e := clone(stored)
	write, err := update(&e)
	if err != nil || !write {
		return err
	}
	m.events[id] = clone(e)
	return nil
}

// clone copies an event so callers never share slices or maps with the store.
func clone(e models.SecretSantaEvent) models.SecretSantaEvent {
	e.Participants = slices.Clone(e.Participants)
	e.ParticipantIDs = slices.Clone(e.ParticipantIDs)
	e.Assignments = maps.Clone(e.Assignments)
	return e
}
