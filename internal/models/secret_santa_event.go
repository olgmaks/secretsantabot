package models

import (
	"regexp"
	"strconv"
)

// Event statuses.
const (
	StatusOpen   = "OPEN"
	StatusClosed = "CLOSED"
)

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
