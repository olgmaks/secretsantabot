package store

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/olgmaks/secretsantabot/internal/model"
)

// Memory is an in-process store with the same semantics as Firestore, for tests.
type Memory struct {
	mu     sync.Mutex
	users  map[int64]model.User
	events map[string]model.Event
}

func NewMemory() *Memory {
	return &Memory{users: map[int64]model.User{}, events: map[string]model.Event{}}
}

func (m *Memory) User(_ context.Context, id int64) (*model.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return nil, nil
	}
	return &u, nil
}

func (m *Memory) SaveUser(_ context.Context, u model.User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.users[u.ID] = u
	return nil
}

func (m *Memory) Event(_ context.Context, id string) (*model.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.events[id]
	if !ok {
		return nil, nil
	}
	e = clone(e)
	return &e, nil
}

func (m *Memory) EventsOf(_ context.Context, userID int64, limit int) ([]model.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var events []model.Event
	for _, e := range m.events {
		if slices.Contains(e.ParticipantIDs, userID) {
			events = append(events, clone(e))
		}
	}
	sortNewestFirst(events)
	return events[:min(limit, len(events))], nil
}

func (m *Memory) CreateEvent(_ context.Context, id string, e *model.Event) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, taken := m.events[id]; taken {
		return false, nil
	}
	stored := clone(*e)
	stored.ID = id
	m.events[id] = stored
	return true, nil
}

func (m *Memory) AddParticipant(_ context.Context, id string, u model.User) (model.JoinResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.events[id]
	if !ok {
		return model.JoinNotFound, nil
	}
	e = clone(e)
	result := join(&e, u)
	if result == model.Joined {
		m.events[id] = e
	}
	return result, nil
}

func (m *Memory) DrawAndClose(_ context.Context, id string, adminID int64,
	assign func([]model.User) []model.Pair) (model.DrawResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.events[id]
	if !ok {
		return model.DrawResult{Status: model.DrawNotFound}, nil
	}
	e = clone(e)
	result := draw(&e, adminID, assign)
	if result.Status == model.DrawDone {
		m.events[id] = clone(e)
	}
	return result, nil
}

func clone(e model.Event) model.Event {
	e.Participants = slices.Clone(e.Participants)
	e.ParticipantIDs = slices.Clone(e.ParticipantIDs)
	e.Assignments = maps.Clone(e.Assignments)
	return e
}
