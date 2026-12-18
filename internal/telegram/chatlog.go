package telegram

import (
	"context"

	"github.com/olgmaks/secretsantabot/internal/model"
)

// ChatLog posts what happened in the Mini App into the users' chats with the bot: a compact log
// without buttons. The event name links back into the app where possible (see Links.EventLink),
// and the chat's menu button always opens it.
type ChatLog struct {
	sender *Sender
	links  *Links
}

func NewChatLog(sender *Sender, links *Links) *ChatLog {
	return &ChatLog{sender: sender, links: links}
}

func (c *ChatLog) EventCreated(ctx context.Context, e model.SecretSantaEvent) {
	text := EventCreatedText(e, c.links.EventLink(e.ID), c.links.Invite(e.ID))
	c.sender.Send(ctx, e.Admin.ID, text, nil)
}

func (c *ChatLog) Joined(ctx context.Context, e model.SecretSantaEvent, participant model.SecretSantaUser) {
	link := c.links.EventLink(e.ID)
	c.sender.Send(ctx, participant.ID, YouJoinedText(e, link), nil)
	if !e.IsAdmin(participant.ID) {
		c.sender.Send(ctx, e.Admin.ID, NewParticipantText(e, link, participant), nil)
	}
}

// Drawn sends everyone their receiver and the organiser a summary. It returns the participants
// who could not be messaged (for example, they never allowed the bot to write).
func (c *ChatLog) Drawn(ctx context.Context, r model.DrawResult) []model.SecretSantaUser {
	e := r.Event
	link := c.links.EventLink(e.ID)
	var notDelivered []model.SecretSantaUser
	for _, p := range r.Pairs {
		if !c.sender.Send(ctx, p.Giver.ID, YourReceiverText(e, link, p.Giver, p.Receiver), nil) {
			notDelivered = append(notDelivered, p.Giver)
		}
	}
	delivered := len(r.Pairs) - len(notDelivered)
	c.sender.Send(ctx, e.Admin.ID, DrawSummaryText(e, link, delivered, notDelivered), nil)
	return notDelivered
}
