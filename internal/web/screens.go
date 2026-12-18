package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/olgmaks/secretsantabot/internal/model"
	"github.com/olgmaks/secretsantabot/internal/santa"
	"github.com/olgmaks/secretsantabot/internal/telegram"
)

// Banner is a message shown on top of a screen. Kind is a CSS modifier, Haptic a Telegram haptic type.
type Banner struct {
	Kind, Text, Haptic string
}

func success(text string) *Banner {
	return &Banner{
		Kind:   "success",
		Text:   text,
		Haptic: "success",
	}
}

func info(text string) *Banner {
	return &Banner{
		Kind: "info",
		Text: text,
	}
}

func failure(text string) *Banner {
	return &Banner{
		Kind:   "error",
		Text:   text,
		Haptic: "error",
	}
}

// Template data.
type (
	homePage struct {
		Me     model.SecretSantaUser
		Events []model.SecretSantaEvent
	}
	newPage struct {
		MaxLength    int
		Title, Error string
	}
	eventOnly struct {
		Event model.SecretSantaEvent
	}
	receiverPage struct {
		Event    model.SecretSantaEvent
		Receiver model.SecretSantaUser
	}
	eventPage struct {
		Event                             model.SecretSantaEvent
		IsAdmin, CanDraw                  bool
		InviteLink, ShareURL              string
		Banner                            *Banner
		MainText, MainAction, MainConfirm string
	}
)

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	me, err := s.service.WelcomeUser(r.Context(), initDataFrom(r.Context()).User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	events, err := s.service.EventsOf(r.Context(), me.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "home.html", homePage{Me: me, Events: events})
}

func (s *Server) newEvent(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "new.html", newPage{MaxLength: santa.MaxTitleLength})
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	raw := r.PostFormValue("title")
	title, ok := santa.NormalizeTitle(raw)
	if !ok {
		s.render(w, r, "new.html", newPage{
			MaxLength: santa.MaxTitleLength,
			Title:     raw,
			Error: "Назва має бути від 1 до " + strconv.Itoa(santa.MaxTitleLength) +
				" символів і не починатися з «/»",
		})
		return
	}
	admin, err := s.service.WelcomeUser(r.Context(), initDataFrom(r.Context()).User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	e, err := s.service.CreateEvent(r.Context(), title, admin)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.chatLog.EventCreated(r.Context(), e)
	s.eventScreen(w, r, e, admin.ID, success("🎉 Подію створено! Надішліть друзям запрошення"))
}

func (s *Server) event(w http.ResponseWriter, r *http.Request) {
	me := initDataFrom(r.Context()).User
	e, err := s.service.Event(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, model.ErrNotFound):
		s.render(w, r, "not-found.html", nil)
	case err != nil:
		s.fail(w, r, err)
	case e.HasParticipant(me.ID):
		s.eventScreen(w, r, e, me.ID, nil)
	case e.IsOpen():
		s.render(w, r, "join.html", eventOnly{e})
	default:
		s.render(w, r, "closed.html", eventOnly{e})
	}
}

func (s *Server) join(w http.ResponseWriter, r *http.Request) {
	user, err := s.service.WelcomeUser(r.Context(), initDataFrom(r.Context()).User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	result, e, err := s.service.Join(r.Context(), r.PathValue("id"), user)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	switch result {
	case model.Joined:
		s.chatLog.Joined(r.Context(), e, user)
		s.eventScreen(w, r, e, user.ID, success("🎉 Ви в грі! Чекаємо на жеребкування"))
	case model.AlreadyParticipant:
		s.eventScreen(w, r, e, user.ID, nil)
	case model.EventClosed:
		s.render(w, r, "closed.html", eventOnly{e})
	default:
		s.render(w, r, "not-found.html", nil)
	}
}

func (s *Server) draw(w http.ResponseWriter, r *http.Request) {
	me := initDataFrom(r.Context()).User
	result, err := s.service.Draw(r.Context(), r.PathValue("id"), me.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	e := result.Event
	if result.Status == model.DrawNotFound || !e.HasParticipant(me.ID) {
		s.render(w, r, "not-found.html", nil)
		return
	}
	var b *Banner
	switch result.Status {
	case model.DrawDone:
		b = s.announceDraw(r, result)
	case model.DrawNotAdmin:
		b = failure("Провести жеребкування може лише організатор 👑")
	case model.DrawAlreadyClosed:
		b = info("Жеребкування вже проведено 🔒")
	case model.DrawTooFewParticipants:
		b = failure("Потрібно щонайменше " + strconv.Itoa(santa.MinParticipants) + " учасники — запросіть друзів")
	}
	s.eventScreen(w, r, e, me.ID, b)
}

// announceDraw messages everyone their receiver and describes how that went.
func (s *Server) announceDraw(r *http.Request, result model.DrawResult) *Banner {
	notDelivered := s.chatLog.Drawn(r.Context(), result)
	total := len(result.Pairs)
	delivered := total - len(notDelivered)
	if len(notDelivered) == 0 {
		return success("✅ Жеребкування проведено! Усі " + strconv.Itoa(delivered) + " отримали повідомлення")
	}
	names := make([]string, len(notDelivered))
	for i, u := range notDelivered {
		names[i] = telegram.PlainName(u)
	}
	return &Banner{
		Kind:   "warning",
		Haptic: "warning",
		Text: "✅ Жеребкування проведено. Надіслано " + strconv.Itoa(delivered) + " з " + strconv.Itoa(total) +
			". Не вдалося написати: " + strings.Join(names, ", ") + " — вони побачать результат тут, у застосунку",
	}
}

func (s *Server) receiver(w http.ResponseWriter, r *http.Request) {
	me := initDataFrom(r.Context()).User
	e, err := s.service.Event(r.Context(), r.PathValue("id"))
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	if err != nil || !e.HasParticipant(me.ID) {
		s.render(w, r, "not-found.html", nil)
		return
	}
	receiver, ok := e.ReceiverOf(me.ID)
	if !ok {
		s.eventScreen(w, r, e, me.ID, info("Жеребкування ще не проведено"))
		return
	}
	s.render(w, r, "receiver.html", receiverPage{Event: e, Receiver: receiver})
}

// eventScreen shows an event to one of its participants.
func (s *Server) eventScreen(
	w http.ResponseWriter,
	r *http.Request,
	e model.SecretSantaEvent,
	viewerID int64,
	b *Banner,
) {
	invite := s.links.Invite(e.ID)
	isAdmin := e.IsAdmin(viewerID)
	data := eventPage{
		Event:      e,
		IsAdmin:    isAdmin,
		CanDraw:    e.IsOpen() && isAdmin && e.ParticipantCount() >= santa.MinParticipants,
		InviteLink: invite,
		ShareURL:   telegram.ShareURL(invite, telegram.ShareText(e)),
		Banner:     b,
	}
	// Telegram's main button at the bottom: the one next step for this viewer
	switch {
	case data.CanDraw:
		data.MainText = "🎲 Провести жеребкування"
		data.MainAction = "post:/app/ui/events/" + e.ID + "/draw"
		data.MainConfirm = "Провести жеребкування для " + telegram.Participants(e.ParticipantCount()) +
			"? Після цього реєстрацію буде закрито, а кожен отримає ім'я свого підопічного."
	case !e.IsOpen():
		data.MainText = "🎁 Кому я дарую?"
		data.MainAction = "get:/app/ui/events/" + e.ID + "/receiver"
	}
	s.render(w, r, "event.html", data)
}
