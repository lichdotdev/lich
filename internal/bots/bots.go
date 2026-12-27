// Package bots wakes sessions on their own: a session with a role is a bot,
// lich types its routines at it when they come due, and sessions share
// channels where only the member a message names is woken.
//
// Nothing here delivers or reads a terminal. A routine and a channel message
// reach a session the way a relayed task does (internal/relay, Deliver), and
// a turn's end and final message come from the hooks every provider runs.
package bots

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/botenv"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/store"
	"github.com/lichdotdev/lich/internal/terminal"
)

// Store is the persistence bots read and write; internal/store implements it.
type Store interface {
	LoadState(context.Context, api.None) ([]store.Project, error)
	SessionLabel(sessionID string) string
	SessionProject(sessionID string) (string, bool)
	SessionFilesKey(sessionID string) string
	SessionKind(sessionID string) string
	SessionView(sessionID string) string
	SessionModel(sessionID string) string
	SessionEffort(sessionID string) string
	SetSessionModel(sessionID, model string) error
	SetSessionEffort(sessionID, effort string) error
	SessionProfile(sessionID string) (string, error)
	RenameSession(context.Context, api.LabelSessionOptions) (api.None, error)

	Bots() ([]api.Bot, error)
	TouchBot(sessionID string) (bool, error)
	Bot(sessionID string) (api.Bot, bool, error)
	SetBotRole(sessionID, role string, dailyLimit int) (bool, error)
	SetBotPause(sessionID string, until int64, reason string) error
	SetBotFailures(sessionID string, n int) error
	SetBotLimit(sessionID string, limit int) error
	BotSpends(day string) (map[string]api.BotSpend, error)
	SetBotSpendLimit(sessionID string, limit float64, unit string) error
	ResumeBotSpend(sessionID, day string) error
	SetBotHome(sessionID, home string) error
	BotHomes(projectID string) ([]string, error)
	SetBotLook(sessionID, look string) error
	BotMCP(sessionID string) ([]string, error)
	BotFor(sessionID string) (store.BotShare, bool, error)
	BotEnvID(sessionID string) (id string, ok bool, err error)
	EnsureBotEnvID(sessionID, fresh string) (id string, ok bool, err error)
	BotEnvIDs() ([]string, error)
	SetBotMCP(sessionID string, names []string) error
	SetBotGit(sessionID string, git api.BotGit) error
	KeepBotGit(sessionID string) error
	ForgetBotGit(sessionID string) error
	GitBotOf(sessionID string) (bot string, git api.BotGit, ok bool, err error)
	MoveBot(from, to string, keepModels bool) error
	Routines() ([]store.StoredRoutine, error)
	Routine(id string) (store.StoredRoutine, bool, error)
	SaveRoutine(store.StoredRoutine) error
	DeleteRoutine(id string) error
	SetRoutineDue(id string, due int64) error
	SwitchRoutine(id string, on bool, now int64) error
	SetRoutineSeen(id string, keys []string) error
	SetRoutineSeat(id, seat string) error
	RoutineSeatOf(seat string) (bot string, ok bool, err error)
	StartRun(api.RoutineRun) (int64, error)
	EndRun(id, ended int64, outcome, summary string) error
	Runs(sessionID string, limit int) ([]api.RoutineRun, error)
	RunsSince(sessionID string, since int64) (int, error)
	PruneRuns(sessionID string, before int64, keep int) error

	Channels() ([]api.Channel, error)
	SaveChannel(api.SaveChannelOptions) (store.MemberChange, error)
	EditChannel(store.ChannelEdit) (store.MemberChange, error)
	ReorderChannel(channelID string, members []string) error
	LeaveChannels(member string) (store.MemberChange, error)
	DeleteChannel(id string) error
	ChannelWaits() ([]store.ChannelWait, error)
	SetChannelWait(store.ChannelWait) error
	DropChannelWait(channelID, member string) error
	AddMessage(api.ChannelMessage) (int64, error)
	AddWorked(api.ChannelMessage, []store.ChannelChange) (int64, error)
	ChannelDiff(api.ChannelDiffOptions) (api.ChannelDiff, error)
	Messages(channelID string, before int64, limit int) ([]api.ChannelMessage, error)
	TakeUnread(channelID, sessionID string, limit int) ([]api.ChannelMessage, error)
	Unread(channelID, sessionID string, limit int) ([]api.ChannelMessage, error)
	CountUnread(channelID, sessionID string) (int, error)
	MarkRead(channelID, sessionID string, upTo int64) error
	MarkPersonRead(channelID string, upTo int64) error
	SetSeat(channelID, member, seat string) error
	SeatOf(seat string) (channelID, member string, ok bool, err error)
	Seats(member string) ([]string, error)
}

// Relay is how a message reaches a session (internal/relay).
type Relay interface {
	Deliver(sessionID, text string, files []api.DropAttachment) error
	Deliverable(sessionID string) (bool, error)
	// Working is whether a session's hooks last reported a turn running.
	Working(sessionID string) bool
	// Owes is whether a session holds an errand its asker still waits on.
	Owes(sessionID string) bool
	// Awaits is whether a session sent an errand still out, or has its
	// outcome waiting to be typed at its prompt.
	Awaits(sessionID string) bool
	Lang() prompt.Lang
}

// Terminal answers what a session is doing (internal/terminal).
type Terminal interface {
	Reachable(context.Context, api.SessionIDOptions) (bool, error)
	FinalMessage(id string) (string, bool)
	// TurnEdits are the calls of a session's last turn that changed a file and
	// the checkout they ran in, none for a session in its terminal.
	TurnEdits(id string) (dir string, edits []api.ChatToolCall)
	// TurnWasStopped is whether the person stopped the last turn in its chat,
	// which reports done like any other.
	TurnWasStopped(id string) bool
	// TurnFault is how a session's last turn failed, settled false while its
	// provider has not recorded that turn's end yet.
	TurnFault(id string) (fault terminal.TurnFault, settled bool)
	// CloseBy ends a session's process and keeps its row: an idle seat.
	CloseBy(id, closerID string) error
	// ForgetConversation has a session's next start open a new conversation.
	ForgetConversation(id string) error
	// ContextTokens is how many tokens a session's conversation holds, false
	// where its provider records none.
	ContextTokens(id string) (int, bool)
	// ContinueIn moves a session's conversation to another profile and carries
	// on there.
	ContinueIn(context.Context, api.ContinueInOptions) (api.None, error)
	// PluginRelease is the lich-plugin release a session's hooks last named,
	// "" when none reported.
	PluginRelease(id string) string
	// BotEnvGiven is what of its bot's variables a session's process was
	// started with, false for a session with none running.
	BotEnvGiven(id string) (terminal.EnvSum, bool)
}

// Window is what bots tell the person: events for the window, and a desktop
// notification when no window is there to raise one.
type Window interface {
	Emit(name string, data any)
	Attached() bool
}

const (
	// tick is the resolution a routine's time has, the relay's own
	// (internal/relay, scheduleTick).
	tick = 30 * time.Second
	// defaultDailyLimit lets a half-hour heartbeat run around the clock.
	defaultDailyLimit = 48
	// failureLimit failed runs in a row pause a bot until the person resumes
	// it: past it something is broken that another run will not fix, and every
	// run spends from the person's plan.
	failureLimit = 5
	// runRetention and runKeep bound a bot's history: a month, or the newest
	// 500 runs, whichever is less.
	runRetention = 30 * 24 * time.Hour
	runKeep      = 500
	// summaryLimit is how much of a turn's final message a run keeps: the
	// whole report the Today list opens, short of a runaway one.
	summaryLimit = 4000
	// tellLimit is how much of it a desktop notification carries, and how much
	// of a post the window's wait does.
	tellLimit = 280
	// pausedForever is the pause a failure streak sets: until resumed.
	pausedForever = int64(1) << 62
	// maxRunLength ends a run whose turn end never came: a provider that
	// reports none (docs/ceilings.md) would otherwise hold its bot's routines
	// for good. The time it waits on the person is left out (heldTime).
	maxRunLength = 3 * time.Hour
	// turnSettle is how long a finished turn's end may take to be on record
	// before its run is ended without it (relay's defaultFinalSettle).
	turnSettle = 1500 * time.Millisecond
)

// Service runs routines and channels.
type Service struct {
	store  Store
	relay  Relay
	term   Terminal
	window Window
	notify func(summary, detail string)
	// root is where bots keep their homes (home.go), "" for none.
	root string
	// files is a session's artifacts folder, where a bot with no home
	// keeps its notes.
	files func(sessionID string) string
	// env holds the bots' environment variables (env.go).
	env *botenv.Store
	// envMu orders the BotEnvEvents, and holds envPending, the bots last told
	// to hold a change not every process of theirs has.
	envMu      sync.Mutex
	envPending map[string]bool
	check      func(ctx context.Context, dir, command string) checkResult
	now        func() time.Time
	// after is the clock a fresh wake waits wakeDebounce on, and a finished
	// turn turnSettle (time.After).
	after func(time.Duration) <-chan time.Time
	// quit closes when Run returns, ending a fresh wake's wait.
	quit chan struct{}

	mu sync.Mutex
	// runs is the routine run in flight per session.
	runs map[string]*run
	// pending is the occurrence a routine is waiting to deliver, per routine:
	// a session busy past the next occurrence skips the older one.
	pending map[string]int64
	spawner Spawner
	forge   Forge
	// The bot catalog: where it is read from, the last good copy and the ETag
	// it came with, catalogMu serializing the reads.
	catalogURL string
	catalogMu  sync.Mutex
	catalog    *api.BotCatalog
	catalogTag string
	library    Library
	// mcpMu holds a bot's server list from its read to its write (SetMCP).
	mcpMu sync.Mutex
	// homeMu holds a new home from its choice to its record (nameHome).
	homeMu sync.Mutex
	drops  Drops
	// looks is the last look per checkout and event (lookKey), shared by the
	// routines that ask the same within eventShare.
	looks map[string]look
	// facts is what was last read of each checkout's repository (factFor).
	facts map[string]fact
	// wakes is the channel wake in flight per channel and member (wakeKey).
	wakes map[string]*wake
	// states is the last state each session reported (noteActive).
	states map[string]string
	// delivering is the wake deliveries running (deliverWake), and the runs
	// waiting for their turn's end on record (finish). Shutdown does
	// not wait for them: one may sit on a seat's spawn or the relay's wait
	// for its first poll, and quitting must not stall on that.
	delivering sync.WaitGroup
	// agentPosts counts the messages agents posted per request of the person.
	// shortcut: never pruned, a few bytes per request; prune with the thread
	// if a long-lived lich ever shows it.
	agentPosts map[int64]int
	// returned is the newest post per channel and member (wakeKey) whose
	// answer handed it what it had unread: a held task keeps the thread
	// unread, and a later post must not hand the same messages back.
	returned map[string]int64
	// idle is when each seat's last turn ended, for stopIdleSeats.
	idle map[string]time.Time
	// briefed is the seats whose running conversation was handed the seat's
	// brief (seatBrief): later wakes there leave it out.
	briefed map[string]bool
	// queued is the wakes a channel holds back while channelParallel of its
	// members work.
	queued map[string][]wake
	// asker runs the triage (triage.go); nil wakes every member of a round.
	asker Asker
	// triages is the person's messages waiting on their triage, by channel,
	// present while a triage runs there.
	triages map[string][]round
	// rounds is the person's message going round a channel's members, by
	// channel, until its last member's turn ends.
	rounds map[string]*round
	// waits is what each member's last post in a channel left it waiting on
	// (waiting_on), by wakeKey, until the one it waits on posts there.
	waits map[string]*channelWait
	// followAfterTurn is the profile each seat moves to once its turn ends:
	// its bot moved while it worked, and Continue in refuses a turn in progress.
	followAfterTurn map[string]string
	// retuneAfterTurn is the seats whose agent refused their bot's new model or
	// effort, tried again as each of their turns ends.
	retuneAfterTurn map[string]bool
	// refs reads what a push names in its checkout (access.go).
	refs refs
	// releases is the plugin release each session last reported, to emit
	// the bots once one changes (noteRelease).
	releases map[string]string
	// memory is the digest of each bot home's changed files as last emitted
	// (memory.go), keyed by home.
	memory map[string]string
	// spent is each bot's spend as the last tick saw it (noteSpend).
	spent map[string]api.BotSpend
}

// New wires the service. notify raises a desktop notification; root is
// where bots keep their homes (project.BotsRoot), files a session's artifacts
// folder and env the bots' environment variables.
func New(st Store, rl Relay, term Terminal, window Window, notify func(summary, detail string), root string, files func(sessionID string) string, env *botenv.Store) *Service {
	s := &Service{
		store: st, relay: rl, term: term, window: window, notify: notify, root: root, files: files, env: env, envPending: map[string]bool{},
		check: runCheck, now: time.Now, after: time.After, quit: make(chan struct{}),
		runs: map[string]*run{}, pending: map[string]int64{}, wakes: map[string]*wake{}, queued: map[string][]wake{}, rounds: map[string]*round{}, triages: map[string][]round{}, looks: map[string]look{}, facts: map[string]fact{},
		agentPosts: map[int64]int{}, returned: map[string]int64{}, idle: map[string]time.Time{},
		briefed: map[string]bool{}, followAfterTurn: map[string]string{}, retuneAfterTurn: map[string]bool{}, waits: map[string]*channelWait{},
		refs: checkoutRefs{}, catalogURL: catalogURL, releases: map[string]string{}, memory: map[string]string{}, states: map[string]string{},
	}
	s.loadWaits()
	return s
}

// Run starts the routine clock; it returns when ctx ends.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(tick)
	defer t.Stop()
	defer close(s.quit)
	s.resumeWaits()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.tick()
		}
	}
}

// Observe takes a session's state report (docs/hooks/session-state.md).
func (s *Service) Observe(sessionID, state string) {
	s.observeRun(sessionID, state)
	s.observeWake(sessionID, state)
	s.followAfter(sessionID, state)
	s.retuneAfter(sessionID, state)
	s.noteRelease(sessionID)
	s.noteActive(sessionID, state)
	if state == stateDone {
		s.noteMemory(sessionID)
	}
}

// CardClosed forgets what a closed session last reported.
func (s *Service) CardClosed(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.states, sessionID)
}

// noteActive stamps the bot session id works as when its state changes, a
// repeat of the state it was in being no news.
func (s *Service) noteActive(sessionID, state string) {
	s.mu.Lock()
	same := s.states[sessionID] == state
	s.states[sessionID] = state
	s.mu.Unlock()
	if same {
		return
	}
	bot, err := s.store.TouchBot(sessionID)
	if err != nil {
		slog.Warn("bots: record activity", "session", sessionID, "err", err)
		return
	}
	if bot {
		s.emitBots()
	}
}

// emitBots sends every bot as it now stands.
func (s *Service) emitBots() {
	bots, err := s.list()
	if err != nil {
		slog.Warn("bots: read bots", "err", err)
		return
	}
	events.Send(s.window.Emit, api.BotsEvent, bots)
}

// tell reaches the person outside the window: the window raises its own
// notifications while it is attached, from the events this sends.
func (s *Service) tell(sessionID, detail string) {
	if s.window.Attached() || s.notify == nil {
		return
	}
	s.notify(s.store.SessionLabel(sessionID), detail)
}

func (s *Service) reachable(sessionID string) bool {
	ok, err := s.term.Reachable(context.Background(), api.SessionIDOptions{ID: sessionID})
	return err == nil && ok
}
