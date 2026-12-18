package services

import (
	"context"

	"github.com/olgmaks/secretsantabot/internal/models"
)

// NotificationService posts what happened in the Mini App into the users' chats with the bot:
// a compact log without buttons. The event name links back into the app where possible,
// and the chat's menu button always opens it.
type NotificationService struct {
	telegram *TelegramService
	texts    *TextMessageService
}

func NewNotificationService(
	telegram *TelegramService,
	texts *TextMessageService,
) *NotificationService {
	return &NotificationService{telegram: telegram, texts: texts}
}

// EventCreated tells the organiser the event exists and how to invite people.
func (n *NotificationService) EventCreated(ctx context.Context, e models.SecretSantaEvent) {
	n.telegram.Send(ctx, e.Admin.ID, n.texts.EventCreated(e), nil)
}

// Joined confirms the join to the participant and tells the organiser.
func (n *NotificationService) Joined(ctx context.Context, e models.SecretSantaEvent, participant models.SecretSantaUser) {
	n.telegram.Send(ctx, participant.ID, n.texts.YouJoined(e), nil)
	if !e.IsAdmin(participant.ID) {
		n.telegram.Send(ctx, e.Admin.ID, n.texts.NewParticipant(e, participant), nil)
	}
}

// Drawn sends everyone their receiver and the organiser a summary. It returns the participants
// who could not be messaged (for example, they never allowed the bot to write).
func (n *NotificationService) Drawn(ctx context.Context, r models.DrawResult) []models.SecretSantaUser {
	var notDelivered []models.SecretSantaUser
	for _, p := range r.Pairs {
		if !n.telegram.Send(ctx, p.Giver.ID, n.texts.YourReceiver(r.Event, p.Giver, p.Receiver), nil) {
			notDelivered = append(notDelivered, p.Giver)
		}
	}
	delivered := len(r.Pairs) - len(notDelivered)
	n.telegram.Send(ctx, r.Event.Admin.ID, n.texts.DrawSummary(r.Event, delivered, notDelivered), nil)
	return notDelivered
}
