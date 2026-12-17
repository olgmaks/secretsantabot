// Package integration tests the Firestore store against a real Firestore database.
//
// The tests only build with the integration tag and need credentials:
//
//	GOOGLE_APPLICATION_CREDENTIALS=key.json FIREBASE_DATABASE_ID=default go test -tags integration ./test/integration
//
// They use throwaway "it_*" collections and delete them afterwards.
package integration
