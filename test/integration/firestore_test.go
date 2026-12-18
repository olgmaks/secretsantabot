//go:build integration

package integration_test

import (
	"cmp"
	"context"
	"crypto/rand"
	"os"
	"testing"

	"cloud.google.com/go/firestore"

	"github.com/olgmaks/secretsantabot/internal/models"
	"github.com/olgmaks/secretsantabot/internal/services"
	"github.com/olgmaks/secretsantabot/test/storetest"
)

func TestFirestoreStore(t *testing.T) {
	client := connect(t)
	storetest.TestRepository(t, func(t *testing.T) services.Repository {
		users, events := collection(t, client, "users"), collection(t, client, "events")
		return services.NewFirestoreService(client, users, events)
	})
}

// Documents written by the Java version (null fields, Long numbers) must still load and update.
func TestReadsDocumentsWrittenByJavaVersion(t *testing.T) {
	ctx := context.Background()
	client := connect(t)
	users, events := collection(t, client, "users"), collection(t, client, "events")

	admin := map[string]any{"id": int64(7), "firstName": "Олена", "lastName": nil, "username": nil}
	guest := map[string]any{"id": int64(8), "firstName": "Марія", "lastName": "Петренко", "username": "maria"}
	write(t, client.Collection(users).Doc("7"), admin)
	write(t, client.Collection(events).Doc("JavaEvent1"), map[string]any{
		"title": "Java", "admin": admin, "participants": []any{admin, guest}, "participantIds": []int64{7, 8},
		"status": "CLOSED", "createdAt": int64(1765800000000),
		"assignments": map[string]any{"7": int64(8), "8": int64(7)},
	})
	write(t, client.Collection(events).Doc("JavaEvent2"), map[string]any{
		"title": "Open", "admin": admin, "participants": []any{admin}, "participantIds": []int64{7},
		"status": "OPEN", "createdAt": int64(1765800000001), "assignments": nil,
	})

	st := services.NewFirestoreService(client, users, events)
	if u, err := st.User(ctx, 7); err != nil || u != (models.SecretSantaUser{ID: 7, FirstName: "Олена"}) {
		t.Errorf("user %+v %v", u, err)
	}
	svc := services.NewSecretSantaService(st)
	e, err := svc.Event(ctx, "JavaEvent1")
	if r, ok := e.ReceiverOf(7); err != nil || !ok || r.Username != "maria" || e.IsOpen() {
		t.Errorf("event %+v %v", e, err)
	}
	if list, err := svc.EventsOf(ctx, 7); err != nil || len(list) != 2 || list[0].ID != "JavaEvent2" {
		t.Errorf("events of 7: %+v %v", list, err)
	}
	newcomer := models.SecretSantaUser{ID: 9, FirstName: "Go"}
	if r, _, err := svc.Join(ctx, "JavaEvent2", newcomer); err != nil || r != models.Joined {
		t.Errorf("join a Java event: %v %v", r, err)
	}
	if r, err := svc.Draw(ctx, "JavaEvent2", 7); err != nil || r.Status != models.DrawDone {
		t.Errorf("draw a Java event: %v %v", r.Status, err)
	}
}

// connect uses Application Default Credentials (GOOGLE_APPLICATION_CREDENTIALS).
func connect(t *testing.T) *firestore.Client {
	t.Helper()
	project := cmp.Or(os.Getenv("FIREBASE_PROJECT_ID"), firestore.DetectProjectID)
	database := cmp.Or(os.Getenv("FIREBASE_DATABASE_ID"), "default")
	client, err := firestore.NewClientWithDatabase(context.Background(), project, database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

// collection returns a throwaway collection name whose documents are deleted after the test.
func collection(t *testing.T, client *firestore.Client, name string) string {
	t.Helper()
	c := "it_" + name + "_" + rand.Text()[:8]
	t.Cleanup(func() {
		ctx := context.Background()
		refs, err := client.Collection(c).DocumentRefs(ctx).GetAll()
		if err != nil {
			t.Errorf("list %s: %v", c, err)
			return
		}
		for _, ref := range refs {
			if _, err := ref.Delete(ctx); err != nil {
				t.Errorf("delete %s: %v", ref.Path, err)
			}
		}
	})
	return c
}

func write(t *testing.T, ref *firestore.DocumentRef, data map[string]any) {
	t.Helper()
	if _, err := ref.Set(context.Background(), data); err != nil {
		t.Fatal(err)
	}
}
