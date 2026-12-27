package api

var (
	// BotsCatalog is the bot templates the catalog lists, asked of its server
	// each time: it fails only when it cannot be read and no earlier copy is held.
	BotsCatalog = define[None, BotCatalog]("bots.Catalog")
	// BotsSetUp makes a session just born a bot, before its first turn.
	BotsSetUp = define[SetUpBotOptions, None]("bots.SetUp")
	// BotsCheckEvents looks once for each event in the checkout at Path, and
	// fails with why a routine on it could not.
	BotsCheckEvents = define[CheckBotEventsOptions, None]("bots.CheckEvents")
)

// BotCatalog is catalog.json of github.com/lichdotdev/bots.
type BotCatalog struct {
	FormatVersion int           `json:"formatVersion"`
	Bots          []BotTemplate `json:"bots"`
}

// BotTemplate is a bot ready to be made. Its words are English in every
// language. It carries no check command, access switch, secret, model or
// provider: a catalog field naming one is ignored.
type BotTemplate struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Role         string            `json:"role"`
	Category     string            `json:"category"`
	Line         string            `json:"line"`
	Look         string            `json:"look"`
	Instructions string            `json:"instructions"`
	Routines     []TemplateRoutine `json:"routines,omitempty"`
}

// TemplateRoutine is a Routine without what a catalog may not carry.
type TemplateRoutine struct {
	Name   string        `json:"name"`
	Prompt string        `json:"prompt"`
	Event  string        `json:"event,omitempty"`
	Filter RoutineFilter `json:"filter,omitzero"`
	Every  int           `json:"every,omitempty"`
	Clock  string        `json:"clock,omitempty"`
	Days   []int         `json:"days,omitempty"`
}

// Routine is t as bot sessionID's own.
func (t TemplateRoutine) Routine(sessionID string) Routine {
	every := t.Every
	if t.Event != "" && every == 0 {
		every = EventEveryDefault
	}
	return Routine{SessionID: sessionID, Name: t.Name, Prompt: t.Prompt, Event: t.Event, Filter: t.Filter,
		Every: every, Clock: t.Clock, Days: t.Days}
}

// SetUpBotOptions gives session SessionID its role, its look ("" for the one
// its project uses least) and, when given, its INSTRUCTIONS.md.
type SetUpBotOptions struct {
	SessionID    string `json:"sessionId"`
	Role         string `json:"role"`
	Look         string `json:"look"`
	Instructions string `json:"instructions"`
}

// CheckBotEventsOptions names events of RoutineEvents and a checkout.
type CheckBotEventsOptions struct {
	Path   string   `json:"path"`
	Events []string `json:"events"`
}
