// Package storetest provides stores for tests: always in memory, and Firestore when available.
//
// Firestore tests run against the emulator (FIRESTORE_EMULATOR_HOST) or, with FIRESTORE_IT=true,
// against the real project using throwaway "it_*" collections that are deleted afterwards.
package storetest

import (
	"context"
	"crypto/rand"
	"os"
	"testing"

	"cloud.google.com/go/firestore"

	"github.com/olgmaks/secretsantabot/internal/santa"
	"github.com/olgmaks/secretsantabot/internal/store"
)

// FirestoreEnabled reports whether Firestore tests should run.
func FirestoreEnabled() bool {
	return os.Getenv("FIRESTORE_EMULATOR_HOST") != "" || os.Getenv("FIRESTORE_IT") == "true"
}

// Stores returns the stores to run a test against, by name.
func Stores() map[string]func(t *testing.T) santa.Store {
	stores := map[string]func(t *testing.T) santa.Store{
		"memory": func(*testing.T) santa.Store { return store.NewMemory() },
	}
	if FirestoreEnabled() {
		stores["firestore"] = func(t *testing.T) santa.Store {
			client := Client(t)
			users, events := Collection("users"), Collection("events")
			t.Cleanup(func() { DeleteAll(t, client, users, events) })
			return store.NewFirestore(client, users, events)
		}
	}
	return stores
}

// Client connects to the emulator or the project from the environment and closes on cleanup.
func Client(t *testing.T) *firestore.Client {
	t.Helper()
	project, database := os.Getenv("FIREBASE_PROJECT_ID"), os.Getenv("FIREBASE_DATABASE_ID")
	if os.Getenv("FIRESTORE_EMULATOR_HOST") != "" {
		project = "demo-santa"
	}
	if project == "" {
		project = firestore.DetectProjectID
	}
	if database == "" {
		database = firestore.DefaultDatabaseID
	}
	client, err := firestore.NewClientWithDatabase(context.Background(), project, database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

// Collection returns a unique throwaway collection name.
func Collection(name string) string { return "it_" + name + "_" + rand.Text()[:8] }

// DeleteAll removes every document in the collections.
func DeleteAll(t *testing.T, client *firestore.Client, collections ...string) {
	ctx := context.Background()
	for _, c := range collections {
		refs, err := client.Collection(c).DocumentRefs(ctx).GetAll()
		if err != nil {
			t.Errorf("list %s: %v", c, err)
			continue
		}
		for _, ref := range refs {
			if _, err := ref.Delete(ctx); err != nil {
				t.Errorf("delete %s: %v", ref.Path, err)
			}
		}
	}
}
