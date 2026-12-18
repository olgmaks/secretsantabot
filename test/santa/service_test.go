package santa_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sync"
	"testing"

	"github.com/olgmaks/secretsantabot/internal/model"
	"github.com/olgmaks/secretsantabot/internal/santa"
	"github.com/olgmaks/secretsantabot/test/storetest"
)

func newService() *santa.Service { return santa.NewService(storetest.NewMemory()) }

func welcome(t *testing.T, svc *santa.Service, id int64) model.SecretSantaUser {
	t.Helper()
	u, err := svc.WelcomeUser(context.Background(), model.SecretSantaUser{
		ID:        id,
		FirstName: fmt.Sprintf("User%d", id),
	})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func create(
	t *testing.T,
	svc *santa.Service,
	title string,
	admin model.SecretSantaUser,
) model.SecretSantaEvent {
	t.Helper()
	e, err := svc.CreateEvent(context.Background(), title, admin)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func join(
	t *testing.T,
	svc *santa.Service,
	id string,
	u model.SecretSantaUser,
	want model.JoinResult,
) model.SecretSantaEvent {
	t.Helper()
	got, e, err := svc.Join(context.Background(), id, u)
	if err != nil || got != want {
		t.Fatalf("Join(%s, %d) = %v, %v; want %v", id, u.ID, got, err, want)
	}
	return e
}

func draw(t *testing.T, svc *santa.Service, id string, adminID int64, want model.DrawStatus) model.DrawResult {
	t.Helper()
	r, err := svc.Draw(context.Background(), id, adminID)
	if err != nil || r.Status != want {
		t.Fatalf("Draw(%s, %d) = %v, %v; want %v", id, adminID, r.Status, err, want)
	}
	return r
}

func TestWelcomeUser(t *testing.T) {
	ctx := context.Background()
	svc := newService()
	first := welcome(t, svc, 1)
	if again := welcome(t, svc, 1); again != first {
		t.Errorf("returns the stored user: %+v", again)
	}
	renamed, err := svc.WelcomeUser(ctx, model.SecretSantaUser{ID: 1, FirstName: "Renamed", Username: "r"})
	if err != nil || renamed.FirstName != "Renamed" {
		t.Errorf("rename: %+v %v", renamed, err)
	}
}

func TestFullEventFlow(t *testing.T) {
	ctx := context.Background()
	svc := newService()
	admin := welcome(t, svc, 1)

	created := create(t, svc, "Офіс 2026 🎄", admin)
	code := created.ID
	if !regexp.MustCompile(`^[A-Za-z0-9]{10}$`).MatchString(code) {
		t.Fatalf("code %q", code)
	}
	stored, err := svc.Event(ctx, code)
	if err != nil || stored.Title != "Офіс 2026 🎄" || !slices.Equal(stored.ParticipantIDs, []int64{1}) ||
		stored.Admin != admin || !stored.IsOpen() || stored.CreatedAt == 0 || stored.ID != code {
		t.Fatalf("stored %+v %v", stored, err)
	}

	join(t, svc, code, admin, model.AlreadyParticipant)
	join(t, svc, code, welcome(t, svc, 2), model.Joined)
	e := join(t, svc, code, welcome(t, svc, 3), model.Joined)
	if !slices.Equal(e.ParticipantIDs, []int64{1, 2, 3}) {
		t.Errorf("Join returns the updated event: %v", e.ParticipantIDs)
	}
	join(t, svc, code, welcome(t, svc, 2), model.AlreadyParticipant)
	join(t, svc, "missing000", welcome(t, svc, 2), model.JoinNotFound)
	join(t, svc, "../bad/id", welcome(t, svc, 2), model.JoinNotFound)
	if _, err := svc.Event(ctx, "../bad/id"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("invalid id: %v", err)
	}

	if events, _ := svc.EventsOf(ctx, 3); len(events) != 1 {
		t.Errorf("user 3 sees %d events", len(events))
	}

	if r := draw(t, svc, code, 2, model.DrawNotAdmin); r.Event.ID != code {
		t.Error("a refused draw still returns the event")
	}
	result := draw(t, svc, code, 1, model.DrawDone)
	if len(result.Pairs) != 3 || result.Event.IsOpen() {
		t.Fatalf("draw: %+v", result)
	}
	draw(t, svc, code, 1, model.DrawAlreadyClosed)
	draw(t, svc, "missing000", 1, model.DrawNotFound)

	closed, _ := svc.Event(ctx, code)
	if closed.IsOpen() {
		t.Error("event still open after the draw")
	}
	for _, p := range result.Pairs {
		receiver, ok := closed.ReceiverOf(p.Giver.ID)
		if !ok || receiver.ID != p.Receiver.ID {
			t.Errorf("giver %d: stored %+v, sent %d", p.Giver.ID, receiver, p.Receiver.ID)
		}
	}

	join(t, svc, code, welcome(t, svc, 4), model.EventClosed)
	join(t, svc, code, welcome(t, svc, 2), model.AlreadyParticipant)
}

func TestTooFewParticipantsCannotDraw(t *testing.T) {
	svc := newService()
	e := create(t, svc, "Solo", welcome(t, svc, 50))
	draw(t, svc, e.ID, 50, model.DrawTooFewParticipants)
	if stored, _ := svc.Event(context.Background(), e.ID); !stored.IsOpen() {
		t.Error("event should stay open")
	}
}

func TestConcurrentJoinsAreNotLost(t *testing.T) {
	ctx := context.Background()
	svc := newService()
	code := create(t, svc, "Busy", welcome(t, svc, 100)).ID
	const joiners = 10
	var wg sync.WaitGroup
	for i := range joiners {
		u := welcome(t, svc, int64(101+i))
		wg.Go(func() {
			if r, _, err := svc.Join(ctx, code, u); err != nil || r != model.Joined {
				t.Errorf("joiner %d: %v %v", u.ID, r, err)
			}
		})
	}
	wg.Wait()
	e, _ := svc.Event(ctx, code)
	if len(e.Participants) != joiners+1 || len(e.ParticipantIDs) != joiners+1 {
		t.Errorf("%d participants, %d ids", len(e.Participants), len(e.ParticipantIDs))
	}
}

func TestConcurrentDrawsDrawOnce(t *testing.T) {
	ctx := context.Background()
	svc := newService()
	code := create(t, svc, "Double tap", welcome(t, svc, 200)).ID
	join(t, svc, code, welcome(t, svc, 201), model.Joined)
	join(t, svc, code, welcome(t, svc, 202), model.Joined)
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		done int
	)
	for range 5 {
		wg.Go(func() {
			r, err := svc.Draw(ctx, code, 200)
			if err != nil {
				t.Error(err)
				return
			}
			if r.Status == model.DrawDone {
				mu.Lock()
				done++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if done != 1 {
		t.Errorf("%d draws succeeded, want exactly 1", done)
	}
}

func TestEventsOfIsLimited(t *testing.T) {
	svc := newService()
	u := welcome(t, svc, 300)
	for i := range 22 {
		create(t, svc, fmt.Sprintf("E%d", i), u)
	}
	if events, _ := svc.EventsOf(context.Background(), 300); len(events) != 20 {
		t.Errorf("%d events, want the 20 newest", len(events))
	}
}
