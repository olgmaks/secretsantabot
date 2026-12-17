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

// User is a Telegram user as the bot remembers them.
type User struct {
	ID        int64  `firestore:"id"`
	FirstName string `firestore:"firstName,omitempty"`
	LastName  string `firestore:"lastName,omitempty"`
	Username  string `firestore:"username,omitempty"`
}

// Event is a Secret Santa event. Its id is a short random code used in invite links.
type Event struct {
	ID           string `firestore:"-"`
	Title        string `firestore:"title"`
	Admin        User   `firestore:"admin"`
	Participants []User `firestore:"participants"`
	// ParticipantIDs duplicates Participants so Firestore can query "events of a user".
	ParticipantIDs []int64 `firestore:"participantIds"`
	Status         string  `firestore:"status"`
	// CreatedAt is in Unix milliseconds.
	CreatedAt int64 `firestore:"createdAt"`
	// Assignments maps giver id -> receiver id once the draw is done.
	// Keys are strings because Firestore map keys are.
	Assignments map[string]int64 `firestore:"assignments,omitempty"`
}

// IsOpen reports whether people can still join.
func (e Event) IsOpen() bool { return e.Status == StatusOpen }

// IsAdmin reports whether userID organises the event.
func (e Event) IsAdmin(userID int64) bool { return e.Admin.ID == userID }

// HasParticipant reports whether userID takes part.
func (e Event) HasParticipant(userID int64) bool {
	for _, p := range e.Participants {
		if p.ID == userID {
			return true
		}
	}
	return false
}

// ParticipantCount is the number of people taking part.
func (e Event) ParticipantCount() int { return len(e.Participants) }

// ReceiverOf returns who giverID gives a present to, once the draw is done.
func (e Event) ReceiverOf(giverID int64) (User, bool) {
	receiverID, ok := e.Assignments[strconv.FormatInt(giverID, 10)]
	if !ok {
		return User{}, false
	}
	for _, p := range e.Participants {
		if p.ID == receiverID {
			return p, true
		}
	}
	return User{}, false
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
	Giver    User
	Receiver User
}

// DrawResult is the outcome of a draw. Event is the event after the attempt (unset when
// Status is DrawNotFound); Pairs is set only when Status is DrawDone.
type DrawResult struct {
	Status DrawStatus
	Event  Event
	Pairs  []Pair
}
