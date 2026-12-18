// Package model holds the Secret Santa domain types and how they are stored in Firestore.
//
// Field names match the documents written by the earlier Java version, so both read the same data.
package model

import (
	"errors"
	"regexp"
	"strconv"
)

// Errors returned by stores.
var (
	ErrNotFound      = errors.New("not found")
	ErrAlreadyExists = errors.New("already exists")
)

// Event statuses.
const (
	StatusOpen   = "OPEN"
	StatusClosed = "CLOSED"
)

// SecretSantaUser is a Telegram user as the bot remembers them.
type SecretSantaUser struct {
	ID        int64  `firestore:"id"`
	FirstName string `firestore:"firstName,omitempty"`
	LastName  string `firestore:"lastName,omitempty"`
	Username  string `firestore:"username,omitempty"`
}

// SecretSantaEvent is a Secret Santa event. Its id is a short random code used in invite links.
type SecretSantaEvent struct {
	ID             string            `firestore:"-"`
	Title          string            `firestore:"title"`
	Admin          SecretSantaUser   `firestore:"admin"`
	Participants   []SecretSantaUser `firestore:"participants"`
	ParticipantIDs []int64           `firestore:"participantIds"`
	Status         string            `firestore:"status"`
	CreatedAt      int64             `firestore:"createdAt"`
	Assignments    map[string]int64  `firestore:"assignments,omitempty"`
}

// IsOpen reports whether people can still join.
func (e SecretSantaEvent) IsOpen() bool { return e.Status == StatusOpen }

// IsAdmin reports whether userID organises the event.
func (e SecretSantaEvent) IsAdmin(userID int64) bool { return e.Admin.ID == userID }

// HasParticipant reports whether userID takes part.
func (e SecretSantaEvent) HasParticipant(userID int64) bool {
	for _, p := range e.Participants {
		if p.ID == userID {
			return true
		}
	}
	return false
}

// ParticipantCount is the number of people taking part.
func (e SecretSantaEvent) ParticipantCount() int { return len(e.Participants) }

// ReceiverOf returns who giverID gives a present to, once the draw is done.
func (e SecretSantaEvent) ReceiverOf(giverID int64) (SecretSantaUser, bool) {
	receiverID, ok := e.Assignments[strconv.FormatInt(giverID, 10)]
	if !ok {
		return SecretSantaUser{}, false
	}
	for _, p := range e.Participants {
		if p.ID == receiverID {
			return p, true
		}
	}
	return SecretSantaUser{}, false
}

var validID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// ValidEventID reports whether id looks like an event code. Ids come from links and
// buttons, so anything else is rejected before it reaches the database.
func ValidEventID(id string) bool { return validID.MatchString(id) }

// JoinResult is the outcome of joining an event.
type JoinResult int

const (
	Joined JoinResult = iota
	AlreadyParticipant
	EventClosed
	JoinNotFound
)

func (r JoinResult) String() string {
	return [...]string{"JOINED", "ALREADY_PARTICIPANT", "EVENT_CLOSED", "NOT_FOUND"}[r]
}

// DrawStatus is the outcome of running the draw.
type DrawStatus int

const (
	DrawDone DrawStatus = iota
	DrawNotFound
	DrawNotAdmin
	DrawAlreadyClosed
	DrawTooFewParticipants
)

func (s DrawStatus) String() string {
	return [...]string{"DONE", "NOT_FOUND", "NOT_ADMIN", "ALREADY_CLOSED", "TOO_FEW_PARTICIPANTS"}[s]
}

// Pair is one gift: Giver gives to Receiver.
type Pair struct {
	Giver    SecretSantaUser
	Receiver SecretSantaUser
}

// DrawResult is the outcome of a draw. Event is the event after the attempt (unset when
// Status is DrawNotFound); Pairs is set only when Status is DrawDone.
type DrawResult struct {
	Status DrawStatus
	Event  SecretSantaEvent
	Pairs  []Pair
}
