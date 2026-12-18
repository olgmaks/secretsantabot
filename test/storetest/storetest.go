package storetest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/olgmaks/secretsantabot/internal/models"
	"github.com/olgmaks/secretsantabot/internal/services"
)

// TestRepository checks that a Repository implementation behaves as services.Repository requires.
// newRepo must return an empty repository.
func TestRepository(t *testing.T, newStore func(t *testing.T) services.Repository) {
	ctx := context.Background()

	t.Run("users", func(t *testing.T) {
		s := newStore(t)
		if _, err := s.User(ctx, 1); !errors.Is(err, models.ErrNotFound) {
			t.Fatalf("unknown user: %v, want ErrNotFound", err)
		}
		u := models.SecretSantaUser{ID: 1, FirstName: "Марія", LastName: "Петренко", Username: "maria"}
		if err := s.SaveUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		u.Username = ""
		if err := s.SaveUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		if got, err := s.User(ctx, 1); err != nil || got != u {
			t.Errorf("User = %+v, %v; want %+v", got, err, u)
		}
	})

	t.Run("events", func(t *testing.T) {
		s := newStore(t)
		if _, err := s.Event(ctx, "missing"); !errors.Is(err, models.ErrNotFound) {
			t.Fatalf("unknown event: %v, want ErrNotFound", err)
		}
		admin := models.SecretSantaUser{ID: 1, FirstName: "Олена"}
		e := models.SecretSantaEvent{
			ID:             "Code000001",
			Title:          "Офіс 🎄",
			Admin:          admin,
			Participants:   []models.SecretSantaUser{admin},
			ParticipantIDs: []int64{1},
			Status:         models.StatusOpen,
			CreatedAt:      1765800000000,
		}
		if err := s.CreateEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
		if err := s.CreateEvent(ctx, e); !errors.Is(err, models.ErrAlreadyExists) {
			t.Errorf("duplicate id: %v, want ErrAlreadyExists", err)
		}
		got, err := s.Event(ctx, e.ID)
		if err != nil || got.ID != e.ID || got.Title != e.Title || got.Admin != admin ||
			!slices.Equal(got.ParticipantIDs, e.ParticipantIDs) || got.CreatedAt != e.CreatedAt ||
			got.Assignments != nil {
			t.Errorf("Event = %+v, %v; want %+v", got, err, e)
		}

		err = s.UpdateEvent(ctx, e.ID, func(e *models.SecretSantaEvent) (bool, error) {
			e.Status = models.StatusClosed
			e.Assignments = map[string]int64{"1": 1}
			return true, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := s.Event(ctx, e.ID); got.IsOpen() || got.Assignments["1"] != 1 {
			t.Errorf("update not written: %+v", got)
		}

		skip := func(e *models.SecretSantaEvent) (bool, error) { e.Title = "skipped"; return false, nil }
		if err := s.UpdateEvent(ctx, e.ID, skip); err != nil {
			t.Errorf("skipped update: %v", err)
		}
		boom := errors.New("boom")
		fail := func(e *models.SecretSantaEvent) (bool, error) { e.Title = "failed"; return true, boom }
		if err := s.UpdateEvent(ctx, e.ID, fail); !errors.Is(err, boom) {
			t.Errorf("failed update: %v, want %v", err, boom)
		}
		if got, _ := s.Event(ctx, e.ID); got.Title != e.Title {
			t.Errorf("title %q: skipped or failed updates must not be written", got.Title)
		}

		called := false
		missing := func(*models.SecretSantaEvent) (bool, error) { called = true; return true, nil }
		if err := s.UpdateEvent(ctx, "missing", missing); !errors.Is(err, models.ErrNotFound) || called {
			t.Errorf("update missing: %v, called=%v", err, called)
		}
	})

	t.Run("events of a user, newest first", func(t *testing.T) {
		s := newStore(t)
		for i := range 5 {
			ids := []int64{7}
			if i%2 == 0 {
				ids = append(ids, 8)
			}
			e := models.SecretSantaEvent{
				ID:             fmt.Sprintf("Event%05d", i),
				Title:          fmt.Sprint(i),
				ParticipantIDs: ids,
				Status:         models.StatusOpen,
				CreatedAt:      int64(1000 + i),
			}
			if err := s.CreateEvent(ctx, e); err != nil {
				t.Fatal(err)
			}
		}
		check := func(userID int64, limit int, want ...string) {
			t.Helper()
			got, err := s.EventsOf(ctx, userID, limit)
			if err != nil {
				t.Fatal(err)
			}
			if titles := titlesOf(got); !slices.Equal(titles, want) {
				t.Errorf("EventsOf(%d, %d) = %v, want %v", userID, limit, titles, want)
			}
		}
		check(7, 3, "4", "3", "2")
		check(8, 10, "4", "2", "0")
		check(9, 10)
	})

	t.Run("concurrent updates are not lost", func(t *testing.T) {
		s := newStore(t)
		busy := models.SecretSantaEvent{ID: "Busy000001", Status: models.StatusOpen}
		if err := s.CreateEvent(ctx, busy); err != nil {
			t.Fatal(err)
		}
		const writers = 10
		var wg sync.WaitGroup
		for i := range writers {
			wg.Go(func() {
				err := s.UpdateEvent(ctx, "Busy000001", func(e *models.SecretSantaEvent) (bool, error) {
					e.ParticipantIDs = append(e.ParticipantIDs, int64(i))
					return true, nil
				})
				if err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if got, _ := s.Event(ctx, "Busy000001"); len(got.ParticipantIDs) != writers {
			t.Errorf("%d of %d updates kept", len(got.ParticipantIDs), writers)
		}
	})
}

func titlesOf(events []models.SecretSantaEvent) []string {
	titles := make([]string, len(events))
	for i, e := range events {
		titles[i] = e.Title
	}
	return titles
}
