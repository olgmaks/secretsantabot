package models

// SecretSantaUser is a Telegram user as the bot remembers them.
type SecretSantaUser struct {
	ID        int64  `firestore:"id"`
	FirstName string `firestore:"firstName,omitempty"`
	LastName  string `firestore:"lastName,omitempty"`
	Username  string `firestore:"username,omitempty"`
}
