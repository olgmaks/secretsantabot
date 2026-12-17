package store_test

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sync"
	"testing"

	"github.com/olgmaks/secretsantabot/internal/model"
	"github.com/olgmaks/secretsantabot/internal/santa"
	"github.com/olgmaks/secretsantabot/internal/store"
	"github.com/olgmaks/secretsantabot/internal/store/storetest"
)

func forEachStore(t *testing.T, test func(t *testing.T, svc *santa.Service)) {
	for name, newStore := range storetest.Stores() {
		t.Run(name, func(t *testing.T) { test(t, santa.NewService(newStore(t))) })
	}
}

func welcome(t *testing.T, svc *santa.Service, id int64) model.User {
	t.Helper()
	u, err := svc.WelcomeUser(context.Background(), model.User{ID: id, FirstName: fmt.Sprintf("User%d", id)})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestFullEventFlow(t *testing.T) {
	forEachStore(t, func(t *testing.T, svc *santa.Service) {
		ctx := context.Background()
		admin := welcome(t, svc, 1)
		if again := welcome(t, svc, 1); again != admin {
			t.Errorf("welcomeUser should return the stored user: %+v", again)
		}
		renamed := must[model.User](t)(svc.WelcomeUser(ctx, model.User{ID: 1, FirstName: "Renamed", Username: "r"}))
		if renamed.FirstName != "Renamed" {
			t.Errorf("rename: %+v", renamed)
		}
		admin = welcome(t, svc, 1)

		created := must[*model.Event](t)(svc.CreateEvent(ctx, "Офіс 2026 🎄", admin))
		code := created.ID
		if !regexp.MustCompile(`^[A-Za-z0-9]{10}$`).MatchString(code) {
			t.Fatalf("code %q", code)
		}
		stored := must[*model.Event](t)(svc.Event(ctx, code))
		if stored == nil || stored.Title != "Офіс 2026 🎄" || !slices.Equal(stored.ParticipantIDs, []int64{1}) ||
			stored.Admin != admin || !stored.IsOpen() || stored.CreatedAt == 0 || stored.ID != code {
			t.Fatalf("stored %+v", stored)
		}

		join := func(id string, u model.User, want model.JoinResult, why string) {
			t.Helper()
			if got := must[model.JoinResult](t)(svc.Join(ctx, id, u)); got != want {
				t.Errorf("%s: join = %v, want %v", why, got, want)
			}
		}
		join(code, admin, model.AlreadyParticipant, "admin joined on create")
		join(code, welcome(t, svc, 2), model.Joined, "user 2")
		join(code, welcome(t, svc, 3), model.Joined, "user 3")
		join(code, welcome(t, svc, 2), model.AlreadyParticipant, "user 2 again")
		join("missing0000", welcome(t, svc, 2), model.JoinNotFound, "missing event")
		join("../bad/id", welcome(t, svc, 2), model.JoinNotFound, "invalid ids rejected")
		if e := must[*model.Event](t)(svc.Event(ctx, "../bad/id")); e != nil {
			t.Error("invalid id found an event")
		}

		if ids := must[*model.Event](t)(svc.Event(ctx, code)).ParticipantIDs; !slices.Equal(ids, []int64{1, 2, 3}) {
			t.Errorf("participant ids %v", ids)
		}
		if n := len(must[[]model.Event](t)(svc.EventsOf(ctx, 3))); n != 1 {
			t.Errorf("user 3 sees %d events", n)
		}
		if n := len(must[[]model.Event](t)(svc.EventsOf(ctx, 99))); n != 0 {
			t.Errorf("user 99 sees %d events", n)
		}

		if r := must[model.DrawResult](t)(svc.Draw(ctx, code, 2)); r.Status != model.DrawNotAdmin {
			t.Errorf("guest draw: %v", r.Status)
		}
		draw := must[model.DrawResult](t)(svc.Draw(ctx, code, 1))
		if draw.Status != model.DrawDone || len(draw.Pairs) != 3 || draw.Event.IsOpen() {
			t.Fatalf("draw: %+v", draw)
		}
		if r := must[model.DrawResult](t)(svc.Draw(ctx, code, 1)); r.Status != model.DrawAlreadyClosed {
			t.Errorf("second draw: %v", r.Status)
		}
		if r := must[model.DrawResult](t)(svc.Draw(ctx, "missing0000", 1)); r.Status != model.DrawNotFound {
			t.Errorf("missing draw: %v", r.Status)
		}

		closed := must[*model.Event](t)(svc.Event(ctx, code))
		if closed.IsOpen() {
			t.Error("event still open after the draw")
		}
		sent := map[int64]int64{}
		for _, p := range draw.Pairs {
			sent[p.Giver.ID] = p.Receiver.ID
		}
		for _, giver := range closed.Participants {
			receiver, ok := closed.ReceiverOf(giver.ID)
			if !ok || receiver.ID == giver.ID || sent[giver.ID] != receiver.ID {
				t.Errorf("giver %d: stored receiver %+v, sent %d", giver.ID, receiver, sent[giver.ID])
			}
		}

		join(code, welcome(t, svc, 4), model.EventClosed, "late joiner")
		join(code, welcome(t, svc, 2), model.AlreadyParticipant, "old participant can still open it")
	})
}

func TestTooFewParticipantsCannotDraw(t *testing.T) {
	forEachStore(t, func(t *testing.T, svc *santa.Service) {
		ctx := context.Background()
		e := must[*model.Event](t)(svc.CreateEvent(ctx, "Solo", welcome(t, svc, 50)))
		if r := must[model.DrawResult](t)(svc.Draw(ctx, e.ID, 50)); r.Status != model.DrawTooFewParticipants {
			t.Errorf("draw: %v", r.Status)
		}
		if !must[*model.Event](t)(svc.Event(ctx, e.ID)).IsOpen() {
			t.Error("event should stay open")
		}
	})
}

func TestConcurrentJoinsAreNotLost(t *testing.T) {
	forEachStore(t, func(t *testing.T, svc *santa.Service) {
		ctx := context.Background()
		code := must[*model.Event](t)(svc.CreateEvent(ctx, "Busy", welcome(t, svc, 100))).ID
		const joiners = 10
		var wg sync.WaitGroup
		results := make([]model.JoinResult, joiners)
		errs := make([]error, joiners)
		for i := range joiners {
			u := welcome(t, svc, int64(101+i))
			wg.Go(func() { results[i], errs[i] = svc.Join(ctx, code, u) })
		}
		wg.Wait()
		for i := range joiners {
			if errs[i] != nil || results[i] != model.Joined {
				t.Errorf("joiner %d: %v %v", i, results[i], errs[i])
			}
		}
		e := must[*model.Event](t)(svc.Event(ctx, code))
		if len(e.Participants) != joiners+1 || len(e.ParticipantIDs) != joiners+1 {
			t.Errorf("%d participants, %d ids", len(e.Participants), len(e.ParticipantIDs))
		}
	})
}

func TestConcurrentDrawsDrawOnce(t *testing.T) {
	forEachStore(t, func(t *testing.T, svc *santa.Service) {
		ctx := context.Background()
		code := must[*model.Event](t)(svc.CreateEvent(ctx, "Double tap", welcome(t, svc, 200))).ID
		must[model.JoinResult](t)(svc.Join(ctx, code, welcome(t, svc, 201)))
		must[model.JoinResult](t)(svc.Join(ctx, code, welcome(t, svc, 202)))
		var wg sync.WaitGroup
		var mu sync.Mutex
		done := 0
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
	})
}

func TestEventsOfNewestFirstAndLimited(t *testing.T) {
	forEachStore(t, func(t *testing.T, svc *santa.Service) {
		ctx := context.Background()
		u := welcome(t, svc, 300)
		for i := range 22 {
			must[*model.Event](t)(svc.CreateEvent(ctx, fmt.Sprintf("E%d", i), u))
		}
		events := must[[]model.Event](t)(svc.EventsOf(ctx, 300))
		if len(events) != 20 {
			t.Fatalf("%d events, want the 20 newest", len(events))
		}
		for i := 1; i < len(events); i++ {
			if events[i-1].CreatedAt < events[i].CreatedAt {
				t.Errorf("not newest first at %d", i)
			}
		}
	})
}

// Documents written by the Java version (null fields, Long numbers) must still load.
func TestReadsDocumentsWrittenByJavaVersion(t *testing.T) {
	if !storetest.FirestoreEnabled() {
		t.Skip("needs Firestore (FIRESTORE_EMULATOR_HOST or FIRESTORE_IT=true)")
	}
	ctx := context.Background()
	client := storetest.Client(t)
	users, events := storetest.Collection("users"), storetest.Collection("events")
	t.Cleanup(func() { storetest.DeleteAll(t, client, users, events) })

	admin := map[string]any{"id": int64(7), "firstName": "Олена", "lastName": nil, "username": nil}
	guest := map[string]any{"id": int64(8), "firstName": "Марія", "lastName": "Петренко", "username": "maria"}
	must[any](t)(client.Collection(users).Doc("7").Set(ctx, admin))
	must[any](t)(client.Collection(events).Doc("JavaEvent1").Set(ctx, map[string]any{
		"title": "Java", "admin": admin, "participants": []any{admin, guest}, "participantIds": []int64{7, 8},
		"status": "CLOSED", "createdAt": int64(1765800000000), "assignments": map[string]any{"7": int64(8), "8": int64(7)},
	}))
	must[any](t)(client.Collection(events).Doc("JavaEvent2").Set(ctx, map[string]any{
		"title": "Open", "admin": admin, "participants": []any{admin}, "participantIds": []int64{7},
		"status": "OPEN", "createdAt": int64(1765800000001), "assignments": nil,
	}))

	svc := santa.NewService(store.NewFirestore(client, users, events))
	u := must[*model.User](t)(store.NewFirestore(client, users, events).User(ctx, 7))
	if u == nil || *u != (model.User{ID: 7, FirstName: "Олена"}) {
		t.Errorf("user %+v", u)
	}
	e := must[*model.Event](t)(svc.Event(ctx, "JavaEvent1"))
	if r, ok := e.ReceiverOf(7); !ok || r.Username != "maria" || e.IsOpen() || e.Admin.ID != 7 {
		t.Errorf("event %+v", e)
	}
	if list := must[[]model.Event](t)(svc.EventsOf(ctx, 7)); len(list) != 2 || list[0].ID != "JavaEvent2" {
		t.Errorf("events of 7: %+v", list)
	}
	if r := must[model.JoinResult](t)(svc.Join(ctx, "JavaEvent2", model.User{ID: 9, FirstName: "Go"})); r != model.Joined {
		t.Errorf("join a Java event: %v", r)
	}
	if r := must[model.DrawResult](t)(svc.Draw(ctx, "JavaEvent2", 7)); r.Status != model.DrawDone {
		t.Errorf("draw a Java event: %v", r.Status)
	}
}
