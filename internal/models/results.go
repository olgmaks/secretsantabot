package models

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
