package views

import "github.com/olgmaks/secretsantabot/internal/models"

// Template names.
const (
	AppTemplate      = "app.html"
	HomeTemplate     = "home.html"
	NewTemplate      = "new.html"
	EventTemplate    = "event.html"
	JoinTemplate     = "join.html"
	ClosedTemplate   = "closed.html"
	ReceiverTemplate = "receiver.html"
	NotFoundTemplate = "not-found.html"
	ErrorTemplate    = "error.html"
)

// Banner is a message shown on top of a screen. Kind is a CSS modifier, Haptic a Telegram haptic type.
type Banner struct {
	Kind, Text, Haptic string
}

func SuccessBanner(text string) *Banner {
	return &Banner{
		Kind:   "success",
		Text:   text,
		Haptic: "success",
	}
}

func WarningBanner(text string) *Banner {
	return &Banner{
		Kind:   "warning",
		Text:   text,
		Haptic: "warning",
	}
}

func InfoBanner(text string) *Banner {
	return &Banner{
		Kind: "info",
		Text: text,
	}
}

func ErrorBanner(text string) *Banner {
	return &Banner{
		Kind:   "error",
		Text:   text,
		Haptic: "error",
	}
}

// Page models, one per template.
type (
	AppPage struct {
		BotURL string
	}
	HomePage struct {
		Me     models.SecretSantaUser
		Events []models.SecretSantaEvent
	}
	NewPage struct {
		MaxLength    int
		Title, Error string
	}
	// EventOnlyPage is for the join and closed screens.
	EventOnlyPage struct {
		Event models.SecretSantaEvent
	}
	ReceiverPage struct {
		Event    models.SecretSantaEvent
		Receiver models.SecretSantaUser
	}
	EventPage struct {
		Event                             models.SecretSantaEvent
		IsAdmin, CanDraw                  bool
		InviteLink, ShareURL              string
		Banner                            *Banner
		MainText, MainAction, MainConfirm string
	}
)
