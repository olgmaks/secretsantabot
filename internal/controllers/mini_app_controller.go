package controllers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/olgmaks/secretsantabot/internal/models"
	"github.com/olgmaks/secretsantabot/internal/services"
	"github.com/olgmaks/secretsantabot/internal/views"
)

// MiniAppController handles the Mini App's screens. GET /app is a static shell; it loads screens
// from /app/ui/... as server-rendered HTML fragments, sending Telegram's signed initData with
// every request (checked by the router before these handlers run).
type MiniAppController struct {
	secretSanta   *services.SecretSantaService
	notifications *services.NotificationService
	links         *services.LinkService
	texts         *services.TextMessageService
	views         *views.Views
}

func NewMiniAppController(
	secretSanta *services.SecretSantaService,
	notifications *services.NotificationService,
	links *services.LinkService,
	texts *services.TextMessageService,
	views *views.Views,
) *MiniAppController {
	return &MiniAppController{
		secretSanta:   secretSanta,
		notifications: notifications,
		links:         links,
		texts:         texts,
		views:         views,
	}
}

// Shell is the Mini App page that loads the screens.
func (c *MiniAppController) Shell(w http.ResponseWriter, r *http.Request) {
	c.views.Render(w, r, views.AppTemplate, views.AppPage{BotURL: c.links.Bot()})
}

// Home lists the user's events.
func (c *MiniAppController) Home(w http.ResponseWriter, r *http.Request) {
	me, err := c.secretSanta.WelcomeUser(r.Context(), currentUser(r.Context()))
	if err != nil {
		c.views.Fail(w, r, err)
		return
	}
	events, err := c.secretSanta.EventsOf(r.Context(), me.ID)
	if err != nil {
		c.views.Fail(w, r, err)
		return
	}
	c.views.Render(w, r, views.HomeTemplate, views.HomePage{Me: me, Events: events})
}

// NewEvent shows the form for a new event.
func (c *MiniAppController) NewEvent(w http.ResponseWriter, r *http.Request) {
	c.views.Render(w, r, views.NewTemplate, views.NewPage{MaxLength: services.MaxTitleLength})
}

// CreateEvent creates an event from the form.
func (c *MiniAppController) CreateEvent(w http.ResponseWriter, r *http.Request) {
	raw := r.PostFormValue("title")
	title, ok := services.NormalizeTitle(raw)
	if !ok {
		c.views.Render(w, r, views.NewTemplate, views.NewPage{
			MaxLength: services.MaxTitleLength,
			Title:     raw,
			Error: "Назва має бути від 1 до " + strconv.Itoa(services.MaxTitleLength) +
				" символів і не починатися з «/»",
		})
		return
	}
	admin, err := c.secretSanta.WelcomeUser(r.Context(), currentUser(r.Context()))
	if err != nil {
		c.views.Fail(w, r, err)
		return
	}
	e, err := c.secretSanta.CreateEvent(r.Context(), title, admin)
	if err != nil {
		c.views.Fail(w, r, err)
		return
	}
	c.notifications.EventCreated(r.Context(), e)
	c.eventScreen(w, r, e, admin.ID, views.SuccessBanner("🎉 Подію створено! Надішліть друзям запрошення"))
}

// Event shows an event: to participants the event itself, to others the join or closed screen.
func (c *MiniAppController) Event(w http.ResponseWriter, r *http.Request) {
	me := currentUser(r.Context())
	e, err := c.secretSanta.Event(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, models.ErrNotFound):
		c.views.Render(w, r, views.NotFoundTemplate, nil)
	case err != nil:
		c.views.Fail(w, r, err)
	case e.HasParticipant(me.ID):
		c.eventScreen(w, r, e, me.ID, nil)
	case e.IsOpen():
		c.views.Render(w, r, views.JoinTemplate, views.EventOnlyPage{Event: e})
	default:
		c.views.Render(w, r, views.ClosedTemplate, views.EventOnlyPage{Event: e})
	}
}

// Join adds the user to the event.
func (c *MiniAppController) Join(w http.ResponseWriter, r *http.Request) {
	user, err := c.secretSanta.WelcomeUser(r.Context(), currentUser(r.Context()))
	if err != nil {
		c.views.Fail(w, r, err)
		return
	}
	result, e, err := c.secretSanta.Join(r.Context(), r.PathValue("id"), user)
	if err != nil {
		c.views.Fail(w, r, err)
		return
	}
	switch result {
	case models.Joined:
		c.notifications.Joined(r.Context(), e, user)
		c.eventScreen(w, r, e, user.ID, views.SuccessBanner("🎉 Ви в грі! Чекаємо на жеребкування"))
	case models.AlreadyParticipant:
		c.eventScreen(w, r, e, user.ID, nil)
	case models.EventClosed:
		c.views.Render(w, r, views.ClosedTemplate, views.EventOnlyPage{Event: e})
	default:
		c.views.Render(w, r, views.NotFoundTemplate, nil)
	}
}

// Draw runs the draw, if the user organises the event.
func (c *MiniAppController) Draw(w http.ResponseWriter, r *http.Request) {
	me := currentUser(r.Context())
	result, err := c.secretSanta.Draw(r.Context(), r.PathValue("id"), me.ID)
	if err != nil {
		c.views.Fail(w, r, err)
		return
	}
	e := result.Event
	if result.Status == models.DrawNotFound || !e.HasParticipant(me.ID) {
		c.views.Render(w, r, views.NotFoundTemplate, nil)
		return
	}
	var b *views.Banner
	switch result.Status {
	case models.DrawDone:
		b = c.announceDraw(r, result)
	case models.DrawNotAdmin:
		b = views.ErrorBanner("Провести жеребкування може лише організатор 👑")
	case models.DrawAlreadyClosed:
		b = views.InfoBanner("Жеребкування вже проведено 🔒")
	case models.DrawTooFewParticipants:
		b = views.ErrorBanner("Потрібно щонайменше " + strconv.Itoa(services.MinParticipants) +
			" учасники — запросіть друзів")
	}
	c.eventScreen(w, r, e, me.ID, b)
}

// Receiver shows who the user gives a present to.
func (c *MiniAppController) Receiver(w http.ResponseWriter, r *http.Request) {
	me := currentUser(r.Context())
	e, err := c.secretSanta.Event(r.Context(), r.PathValue("id"))
	if err != nil && !errors.Is(err, models.ErrNotFound) {
		c.views.Fail(w, r, err)
		return
	}
	if err != nil || !e.HasParticipant(me.ID) {
		c.views.Render(w, r, views.NotFoundTemplate, nil)
		return
	}
	receiver, ok := e.ReceiverOf(me.ID)
	if !ok {
		c.eventScreen(w, r, e, me.ID, views.InfoBanner("Жеребкування ще не проведено"))
		return
	}
	c.views.Render(w, r, views.ReceiverTemplate, views.ReceiverPage{Event: e, Receiver: receiver})
}

// announceDraw messages everyone their receiver and describes how that went.
func (c *MiniAppController) announceDraw(r *http.Request, result models.DrawResult) *views.Banner {
	notDelivered := c.notifications.Drawn(r.Context(), result)
	total := len(result.Pairs)
	delivered := total - len(notDelivered)
	if len(notDelivered) == 0 {
		return views.SuccessBanner("✅ Жеребкування проведено! Усі " + strconv.Itoa(delivered) +
			" отримали повідомлення")
	}
	names := make([]string, len(notDelivered))
	for i, u := range notDelivered {
		names[i] = c.texts.PlainName(u)
	}
	return views.WarningBanner("✅ Жеребкування проведено. Надіслано " + strconv.Itoa(delivered) +
		" з " + strconv.Itoa(total) + ". Не вдалося написати: " + strings.Join(names, ", ") +
		" — вони побачать результат тут, у застосунку")
}

// eventScreen shows an event to one of its participants.
func (c *MiniAppController) eventScreen(
	w http.ResponseWriter,
	r *http.Request,
	e models.SecretSantaEvent,
	viewerID int64,
	b *views.Banner,
) {
	invite := c.links.Invite(e.ID)
	isAdmin := e.IsAdmin(viewerID)
	page := views.EventPage{
		Event:      e,
		IsAdmin:    isAdmin,
		CanDraw:    e.IsOpen() && isAdmin && e.ParticipantCount() >= services.MinParticipants,
		InviteLink: invite,
		ShareURL:   c.links.ShareURL(invite, c.texts.Share(e)),
		Banner:     b,
	}
	// Telegram's main button at the bottom: the one next step for this viewer
	switch {
	case page.CanDraw:
		page.MainText = "🎲 Провести жеребкування"
		page.MainAction = "post:/app/ui/events/" + e.ID + "/draw"
		page.MainConfirm = "Провести жеребкування для " + c.texts.Participants(e.ParticipantCount()) +
			"? Після цього реєстрацію буде закрито, а кожен отримає ім'я свого підопічного."
	case !e.IsOpen():
		page.MainText = "🎁 Кому я дарую?"
		page.MainAction = "get:/app/ui/events/" + e.ID + "/receiver"
	}
	c.views.Render(w, r, views.EventTemplate, page)
}
