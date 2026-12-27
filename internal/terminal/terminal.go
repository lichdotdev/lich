// Package terminal spawns PTY-backed shell sessions and bridges their I/O to the
// window over the local WebSocket transport (transport.go), falling back to
// the /events channel. Sessions are keyed by an opaque session ID and run
// independently of the window, so navigating away from a project (or hiding
// its terminal) never kills its shell. A project may own several sessions.
package terminal

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/awake"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/pricing"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/quota"
	"github.com/lichdotdev/lich/internal/store"
	"github.com/lichdotdev/lich/internal/subagent"
)

type duplicateEvent = api.SessionDuplicate

type statusEvent = api.SessionStatus

type titleEvent = api.SessionTitle

type touchedEvent = api.SessionTouched

type exitEvent = api.SessionExit

// exitPayload turns what Wait reaped into that payload. Every negative code is
// noExitStatus, not only the constant: a process cannot exit negative, so a
// negative is the seam saying it has nothing to report.
func exitPayload(code int) exitEvent {
	if code < 0 {
		return exitEvent{}
	}
	return exitEvent{Code: &code}
}

type agentEvent = api.SessionAgent

type conversationEvent = api.SessionConversation

// setConversation writes the conversation session id's row names, then tells
// the window. A cut turn belongs to the conversation it ran in: another one has
// nothing of it to continue, while a resume reports the id it was given and
// keeps the mark.
func (s *Service) setConversation(id, providerSessionID string) error {
	was, err := s.store.ProviderSession(id)
	if err != nil {
		return err
	}
	if err := s.store.SetProviderSession(id, providerSessionID); err != nil {
		return err
	}
	if was != providerSessionID {
		s.dropCut(id)
	}
	events.Send(s.hub.Emit, api.SessionConversationEvent, conversationEvent{ID: id, ProviderSessionID: providerSessionID})
	return nil
}

// ForgetConversation has session id's next start open a new conversation:
// Restart and a chat's launch resume the one its row names.
func (s *Service) ForgetConversation(id string) error {
	return s.setConversation(id, "")
}

type sandboxEvent = api.SessionSandbox

type mcpEvent = api.SessionMCP

// session is a single running PTY-backed shell. done closes when the session
// is reaped (by stream or Close — whichever removes it from the map), stopping
// its cwd watcher. replay holds a capped tail of the PTY's output so a
// window attaching to the session can reseed its scrollback. outbox carries
// the coalesced output to the window off the PTY read path.
type session struct {
	pty  ptyHandle
	out  *coalescer
	done chan struct{}
	// reaped closes once stream has waited the child out, which is what
	// StopTerminal waits on; nil on a PTY nobody waits for (StartService).
	reaped chan struct{}
	// stopHookCheck ends the Codex hook check running beside the PTY
	// (codexhook.go); nil on every other session.
	stopHookCheck func()
	replay        *replayBuffer
	outbox        *outbox
	// feed holds a PTY read between its append to replay and its write to
	// out, so a Replay never takes a tail that holds a read out has yet to
	// emit.
	feed sync.Mutex
	// lastOut is when this PTY last produced output, and ready records that it
	// has since gone quiet once — that its program finished drawing itself and
	// is waiting on input. Both guarded by the service's mu.
	lastOut time.Time
	ready   bool
	// draftAt is when the user last typed something at this prompt without
	// sending it, and zero when there is nothing of theirs on the line.
	// escPending is the beginning of an escape sequence a PTY write split, held
	// until the rest of it arrives. pasting is whether the bytes arriving now
	// are inside a bracketed paste, which is what keeps a pasted Ctrl+C or
	// Escape from reading as the user interrupting the turn. All three guarded
	// by the service's mu. See draft.go.
	draftAt    time.Time
	escPending []byte
	pasting    bool
	// holds is how many relayed deliveries own this prompt until the Enter each
	// sends behind its paste is through, and held is what the user typed while
	// they did — replayed at the fresh prompt rather than submitted with
	// somebody else's message. Both guarded by the service's mu. See HoldInput.
	holds int
	held  []byte
	// confined records whether this PTY was spawned inside the sandbox, so Start
	// can report it once the spawn is out of the lock. sandboxLinks rides with
	// it: what that sandbox skipped for being a symlink, resolved by the same
	// call and reported in the same event.
	confined     bool
	sandboxLinks []string
	// isCard and card are what spawnLaunch says of it, reported once the
	// spawn is out of the lock as confined is.
	isCard bool
	card   subagent.Card
	// awaitsStart is whether Ready holds this session until its provider
	// reports session-start, and started whether it has. Both guarded by the
	// service's mu. See startgate.go.
	awaitsStart bool
	started     bool
	// service is set on a PTY StartService spawned, nil on a session's.
	service *ServiceCommand
	// progScan, prog and progReplies read and answer OSC 7501 off this PTY's
	// output (progwire.go).
	progScan    progScanner
	prog        programStatus
	progReplies progReplies
}

// Store is the persistence the terminal service depends on: the binary to spawn
// for a provider in a project (empty return spawns the provider's default),
// whether that spawn drops the provider's permission prompts, turns ultracode on
// and runs confined, that project's own directory, the dev-server port reserved
// for each checkout, where to record the provider session id a PTY reports through its
// session-start hook, where to record a finished turn nobody has read yet, and
// the running cost accounting behind the footer readout (CostReadout gates it —
// off, none of the rest is called). The store implements them all.
type Store interface {
	ProviderBin(providerID, projectID string) string
	SkipPermissions(providerID, projectID, cwd string) bool
	Ultracode(providerID string) bool
	PasteUnfold(providerID string) bool
	ProjectPath(projectID string) string
	WorktreePorts() map[string]int
	SetWorktreePort(path string, port int) error
	SetProviderSession(sessionID, providerSessionID string) error
	ConversationHolder(providerSessionID, sessionID string) (string, error)
	ProviderSession(sessionID string) (string, error)
	SessionModel(sessionID string) string
	SessionEffort(sessionID string) string
	SessionProfile(sessionID string) (string, error)
	SessionKind(sessionID string) string
	SetSessionProfile(sessionID, profile string) error
	SessionUltracode(sessionID string) bool
	SessionLean(sessionID string) bool
	SessionSubagentDepth(sessionID string) int
	SessionFilesKey(sessionID string) string
	SessionView(sessionID string) string
	InheritUltracode(sessionID, forkedFrom string) error
	InheritSubagent(sessionID, forkedFrom string) error
	SessionSandbox(sessionID string) string
	SetSessionSandbox(sessionID, sandbox string) error
	SetSessionMCPServers(sessionID string, servers []string) error
	SetSessionSandboxLinks(sessionID string, links []string) error
	SetSessionBrought(sessionID string, items []string) error
	SubagentCards(providerID string) bool
	SandboxDefault(providerID, projectID, cwd string) bool
	SandboxSSHAgent(projectID string) bool
	SandboxGHToken(projectID string) bool
	GHAccountForPath(path string) string
	SetSessionTitle(sessionID, title string) (bool, error)
	SetSessionUnread(_ context.Context, opts api.SessionUnreadOptions) (api.None, error)
	MarkTurn(sessionID string, open bool) (cut bool, err error)
	TakeCut(sessionID string) (bool, error)
	CostReadout() bool
	TokenLedger() bool
	CostLedger(sessionID, transcriptID string) (store.Ledger, error)
	SaveCostLedger(sessionID, transcriptID string, l store.Ledger) error
	ResetCostLedger(sessionID, transcriptID string, l store.Ledger) error
	HistoryCounted(conversation string) error
	RecountPriced(sessionID, conversation string) error
	HistoryUnpriced(sessionID, transcriptID string) bool
	CountedBeforeTokens(conversation string) (bool, error)
	OwedTokens(sessionID, transcriptID string) ([]store.Owed, error)
	CountedElsewhere(sessionID, transcriptID, responseID string) (bool, error)
	SaveCostResponses(sessionID, transcriptID string, responseIDs []string) error
	ReplaceConversationCost(sessionID, conversationID string, l store.Ledger) error
	SessionCost(sessionID string) (float64, error)
	SaveForkCostOffset(sessionID, forkedFrom string) error
	SaveForkHistoryOffset(sessionID, forkedFrom string, read store.Ledger) error
	ForkHistoryTokens(sessionID string) (store.Tokens, bool, error)
	PriceForkHistory(sessionID string, cost float64) error
	AddHandsOn(sessionID string, seconds int64) error
	HandsOn(sessionID string) (int64, error)
}

// Service manages PTY-backed shell sessions keyed by session ID.
type Service struct {
	// library hands a spawn the items lich's library has on (SetLibrary); nil
	// hands nothing.
	library Librarian
	// cards is what a card spawn brings (SetCards); nil brings everything.
	cards func(provider string) subagent.Card
	// seatCard is what a lean session brings (SetSeatCard); nil leaves it as
	// any other.
	seatCard func(provider string) subagent.Card
	// ensurePlugin sets the plugin up when a spawn finds it missing
	// (SetPluginEnsure); nil does nothing.
	ensurePlugin func(kind string)
	// codexHookChecked is whether a Codex session already read whether Codex
	// runs lich-plugin's PreToolUse hook (codexhook.go): once per run.
	codexHookChecked atomic.Bool
	mu               sync.Mutex
	sessions         map[string]*session
	store            Store
	// hub pushes app events to the window over /events; see internal/events.
	hub *events.Hub
	// env is the environment every spawned session inherits: the launch
	// environment cleaned of AppImage runtime leakage (see childEnv), plus TERM.
	env []string
	// promptLang is the language of the text lich hands a spawn (SetPromptLanguage).
	promptLang func() prompt.Lang
	// ws is the local WebSocket transport for terminal I/O (see transport.go);
	// nil when it failed to start, leaving /events and the RPC as the path.
	ws *transport
	// wsErr is why ws is nil. Kept because a failed bind of the pinned port is
	// how the app fails to launch at all, and the OS error is the only thing
	// telling a port somebody else holds apart from a port the OS refuses to
	// hand over — Windows answers WSAEACCES for a port inside an excluded
	// range, with nothing listening on it.
	wsErr error
	// prices resolves what a session's tokens cost. Nil disables the cost
	// readout outright — the state a test that builds a bare Service is in.
	prices rateSource
	// onState, when set, receives every session-state report. The relay watches
	// it to notice a target that worked through a request and ended its turn
	// without answering (internal/relay). Guarded by mu: wired after the
	// transport is already serving.
	onState func(id, state string)
	// onTool, when set, receives the tool each PreToolUse report names, and
	// onTyped every line a person sends at a session's prompt: the relay's
	// ping-pong breaker reads both. Guarded by mu like onState.
	onTool  func(id, tool, detail string)
	onTyped func(id string)
	// startReports answers whether a provider's sessions run lich's hooks, so
	// whether a session-start report can be waited for (startgate.go).
	startReports func(provider string) bool
	// onClosed, when set, is told about every session Close takes down and who
	// closed it, before its process dies: the relay ends a closed worker's
	// errand there, ahead of the SessionEnd the dying CLI reports. Guarded by mu
	// like onState.
	onClosed func(id, closerID string)
	// onCardClosed, when set, is told about every card Close takes down.
	onCardClosed func(id string)
	// onExited, when set, is told about every session whose process ended on
	// its own and was reaped: the relay drops the state that process reported.
	// Guarded by mu like onState.
	onExited func(id string)
	// onLimit, when set, is told about every turn a usage limit ended that names
	// its reset (limit.go). Guarded by mu like onState.
	onLimit func(id string, resetsAt int64)
	// quotaLeft, when set, answers whether a profile can take a turn now
	// (limit_switch.go). Guarded by mu like onState.
	quotaLeft func(kind, slug string) bool
	// chat, when set, is the chat service the relay's prompts reach a session
	// drawn as a chat through (chatprompt.go).
	chat ChatSink
	// resumeNow, when set, sends the continuation of a session the person moved
	// off a limit (limit_switch.go). Guarded by mu like onState.
	resumeNow func(id string)
	// spentUntil is when each profile a usage limit stopped a turn in resets,
	// in unix seconds, keyed by provider and slug (limit_switch.go). Guarded
	// by mu.
	spentUntil map[string]int64
	// profileOffers is the profile each session was offered and has not
	// answered, by session id (limit_switch.go). Guarded by mu.
	profileOffers map[string]profileOffer
	// spawns is how each live session's PTY was started — what it runs and where
	// — keyed by session id. Read by providerKind, which is what stops a
	// session-start report from repainting a card lich itself chose the provider
	// for, by the state report's own filter, and by the cost readout, which asks
	// where Crush keeps the database for this checkout.
	//
	// Deliberately not under mu, and that is the whole reason it is not simply a
	// field on session: spawnSession holds mu across the PTY spawn, so a report
	// that had to ask mu what a session runs would queue behind another
	// session's spawn — which is exactly what the note on turns below forbids.
	// Written once per spawn and read on every report, which is what sync.Map
	// is for.
	spawns sync.Map
	// chatProcs holds each session's last *ChatProcess (processOf).
	chatProcs sync.Map
	views     viewRecord
	// turns is which sessions have a turn open right now, which is what tells a
	// `waiting` report that a human is blocking from one that only says the
	// session is sitting at its prompt (see turnLog). It carries its own lock:
	// nothing else about a report needs mu, and a hook must never queue behind a
	// PTY spawn.
	turns turnLog
	// chatAnswers is the final message of each chat's last turn to end in this
	// run, "" for one that wrote none (ReportChatAnswer). It outlives the
	// chat's process.
	chatAnswers sync.Map
	// flushWait waits out what is left of turnEndFlushLag.
	flushWait func(ctx context.Context, d time.Duration) error
	// turnRows is which sessions' rows say a turn is open (markTurn): busy is
	// reported once per tool, and only the first of a turn is a write.
	turnRows struct {
		mu   sync.Mutex
		open map[string]bool
	}
	// unread is the last unread mark written for each session, so the `busy`
	// reported per tool call never reaches the database (see noteUnread). Not
	// under mu for the reason spawns is not: it is read on every hook report,
	// which must never queue behind a PTY spawn.
	unread sync.Map
	// background is whether each terminal session's last `done` said its agent
	// left work running in the background (BackgroundWork). Not under mu for
	// the reason unread is not.
	background sync.Map
	// wakingChats holds each session whose chat ChatOpened is starting.
	wakingChats sync.Map
	// hands is how long each session has been worked on, measured off the same
	// three signals the card is already drawing — a state report, a keystroke,
	// output while the agent is busy (see handsOn). It carries its own lock for
	// the reason turns does: a hook must never queue behind a PTY spawn.
	hands handsOn
	// recap is where each session's provider transcript was last read to, so
	// the Review panel's band walks what has been appended since rather than
	// re-reading a bounded tail every poll (see saidCursors).
	recap saidCursors
	// todos is the same reading for the task list an agent writes for itself,
	// kept apart from recap because the two are read on different clocks (see
	// todoCursors). todoEmit orders what comes out of it: that event is emitted
	// only when the count moves, so two reports landing out of order would
	// leave the older count on the card (see emitTodo).
	todos    todoCursors
	todoEmit sync.Mutex
	// names is the same reading for the name each session's agent answers to
	// in the roster (agentname.go).
	names nameCursors
	// lastCols/lastRows is the last terminal size the window reported, and the
	// size a session spawned with none of its own is started at. See
	// sizeFor. Guarded by mu.
	lastCols, lastRows int
	// dropDir is where copies of dropped files live (internal/drop). Wired at
	// startup; empty leaves a confined session without the copies dropped into
	// it, never without a spawn. See SetDropDir.
	dropDir string
	// artifactDir holds every session's artifact directory (internal/artifact).
	// Wired at startup; empty spawns sessions without one. See SetArtifactDir.
	artifactDir string
	// bot is the home a spawning session writes and the library servers of
	// the bot it works for (internal/bots), nothing for one of no bot. Wired at
	// startup.
	bot func(sessionID string) (home string, mcp []string)
	// botEnv is the environment variables of the bot a spawning session works
	// for. Wired at startup (SetBotEnv).
	botEnv func(sessionID string) []string
	// usageReports is the latest figures each session's CLI gave, off a chat's
	// own protocol (ReportChatUsage) or a terminal's hooks (applyState), which
	// the footer's readout prefers to what lich derives. rateLimitReports is where their rate
	// limits go, wired by SetRateLimitReports and guarded by rateLimitsMu.
	usageReports     usageReports
	reread           rereadCounts
	codexScans       codexScans
	blocked          blockedLines
	rateLimitsMu     sync.Mutex
	rateLimitReports func(sessionID string, limits []quota.ReportedLimit)
	// statuses is the last session-status payload of each live session, which
	// TurnStates hands a window that attached after it was published.
	statuses statusBook
	// cwds is the last session-cwd payload of each live session, for the same.
	cwds cwdBook
	// shellIntegrationDir holds the shell scripts that mark a shell session's
	// prompt (SetShellIntegrationDir); "" spawns shells without them.
	shellIntegrationDir string
}

// SetDropDir names the directory holding the copies of dropped files
// (internal/drop). A confined session binds its own subdirectory of it at spawn
// — the copy is written by lich, outside the sandbox, so without the bind the
// path pasted at the prompt names a file the session cannot open.
//
// Startup wiring, called before anything spawns.
func (s *Service) SetDropDir(dir string) {
	s.dropDir = dir
}

// SetArtifactDir names the directory holding every session's artifacts
// (internal/artifact). Each spawn gets its own subdirectory, created then and
// named in its environment, and bound writable when the session is confined.
//
// Startup wiring, called before anything spawns.
func (s *Service) SetArtifactDir(dir string) {
	s.artifactDir = dir
}

// SetBot wires what a spawning session gets from the bot it works for
// (bots.Service.SpawnOf): the home it must write besides its artifacts, bound
// writable when the session is confined, and the library servers the bot
// switched on.
//
// Startup wiring, called before anything spawns.
func (s *Service) SetBot(fn func(sessionID string) (home string, mcp []string)) {
	s.bot = fn
}

// SetBotEnv wires the environment variables of the bot a spawning session works
// for (bots.Service.EnvOf), none for any other. Startup wiring, like SetBot.
func (s *Service) SetBotEnv(fn func(sessionID string) []string) {
	s.botEnv = fn
}

// SetPluginEnsure wires what a spawn, and a report from a plugin release this
// lich does not speak, call to set the plugin up when it is missing
// (agentplugin.Service.EnsureFor). Startup wiring, before any spawn.
func (s *Service) SetPluginEnsure(fn func(kind string)) {
	s.ensurePlugin = fn
	if s.ws != nil {
		s.ws.plugins.setOnIncompatible(func(string, string) { fn("") })
	}
}

// readySettle is how long a session's PTY must stay quiet before lich hands it
// work: long enough that a provider drawing its opening screen is not mistaken
// for one waiting at a prompt, short enough to sit inside the wait an agent
// gives a tool call. Measured against Claude Code, whose splash lands in
// several bursts.
const readySettle = 600 * time.Millisecond

// turnEndFlushLag is how long after `done` a transcript may still be missing
// the turn's end: the readouts are read a second time past it, and
// LastTurnSaid waits it out. Claude Code writes a turn's last assistant line
// after its Stop hook fires (85–110ms measured on 2.1.306, 73–133ms on
// 2.1.358), so a read taken at `done` still finds the previous turn's line.
// Several times the measured lag, still short enough to read as instant.
const turnEndFlushLag = 500 * time.Millisecond

// The size a session is started at when nothing has ever measured a terminal —
// no window has opened yet, so there is no real one to copy. A conventional
// terminal, which every TUI draws itself into.
const (
	fallbackCols = 80
	fallbackRows = 24
)

// sizeFor resolves the size to start a PTY at. A caller that measured a
// terminal passes it and gets it back; one that has no terminal to measure
// (internal/spawn, opening a session for an agent) passes zero and gets the
// last size the window reported.
//
// Copying that size is what keeps such a session readable. Its provider draws
// its whole conversation into whatever grid it is given, and the window replays
// those exact bytes into the terminal it builds when somebody finally opens the
// card. Started at a size the window does not have, the session is redrawn on
// the first view — at which point the TUI repaints and what it had already
// written is gone from the screen. The conversation survives in the provider,
// not on the screen the user came to read.
//
// Called under s.mu.
func (s *Service) sizeFor(cols, rows int) (int, int) {
	if cols > 0 && rows > 0 {
		s.lastCols, s.lastRows = cols, rows
		return cols, rows
	}
	if s.lastCols > 0 && s.lastRows > 0 {
		return s.lastCols, s.lastRows
	}
	return fallbackCols, fallbackRows
}

// New returns a ready-to-use terminal service that resolves the binary to spawn
// through store. env is the process environment to derive session environments
// from — callers pass a snapshot taken before any os.Setenv tweaks (main.go
// forces GDK_BACKEND on Linux) so those never leak into spawned shells.
// hub receives every app event the service pushes to the UI.
func New(store Store, env []string, hub *events.Hub) *Service {
	s := &Service{
		flushWait: sleepCtx,
		sessions:  make(map[string]*session),
		store:     store,
		hub:       hub,
		env:       sessionBaseEnv(env),
		prices:    pricing.New(),
	}
	// While any turn is open the machine is kept from idling into sleep, the
	// way a playing media player keeps it: a locked screen no longer pauses
	// the agents (internal/awake).
	s.turns.onOpen = awake.New().Set
	ws, err := newTransport(s.onInput, s.onHookState, s.onSessionStart, s.onTitle, s.onTouched)
	s.ws, s.wsErr = ws, err
	if ws != nil {
		// The transport is built before the service that owns the bridge, so the
		// path output takes when the socket cannot carry it is wired here.
		ws.setFallback(s.emitData)
		ws.setTyped(s.programTyped)
		ws.setAntigravityStatus(s.onAntigravityStatus)
	}
	return s
}

// onInput is the transport's keyboard callback. Only this path, never
// writeBytes, beats hands-on: what arrives here is the window's own input
// frames, which is a person at the keyboard. A relayed message another session
// pasted through Write is that session's work, not this one's.
func (s *Service) onInput(id string, data []byte) {
	if s.serviceInput(id, data) {
		return
	}
	s.beatHandsOn(id, 0)
	// Held first, and before the beat is spent on nothing: a delivery in flight
	// owns this prompt until its Enter is through, and what was typed at it
	// reaches the PTY from releaseInput instead (see HoldInput).
	if s.holdKeys(id, data) {
		return
	}
	if s.noteInput(id, data) {
		s.noteInterrupt(id)
	}
	// Keys typed at a terminal whose process ended have no PTY to reach, and
	// its pane already says it ended: one line per key is noise.
	switch err := s.writeBytes(id, data); {
	case errors.Is(err, errNoTerminal):
		slog.Debug("terminal: input with no terminal", "session", id)
	case err != nil:
		slog.Warn("terminal: input write failed", "session", id, "err", err)
	}
}

func (s *Service) onAntigravityStatus(req antigravityStatusRequest) {
	if req.ConversationID == "" || !s.fromBoundConversation(req.SessionID, req.ConversationID) {
		return
	}
	s.ReportChatUsage(req.SessionID, ChatUsage{
		Conversation: req.ConversationID,
		Window:       req.Window,
		Context:      req.Context,
		CostUSD:      req.CostUSD,
	})
}

// onHookState is the transport's state-report callback, one per hook a
// session's provider fires.
func (s *Service) onHookState(req hookRequest) {
	if s.spawnOf(req.SessionID).chat {
		s.beatHandsOn(req.SessionID, 0)
		return
	}
	s.applyState(req)
}

// applyState is one state report of session req.SessionID, from its hooks or
// from its chat (ReportChatState).
func (s *Service) applyState(req hookRequest) {
	// Ahead of every filter below, because a beat is not about what the
	// card can draw: any hook naming a session is proof that session was
	// being worked, whatever endpoint it arrived on and whether or not
	// lich publishes it. That is why the other three callbacks beat too
	// — a provider whose hooks report no state has no other way to say
	// its agent is running.
	s.beatHandsOn(req.SessionID, 0)
	if !s.fromBoundConversation(req.SessionID, req.ProviderSessionID) {
		return
	}
	if req.Window > 0 && req.ProviderSessionID != "" {
		s.usageReports.setWindow(req.SessionID, req.ProviderSessionID, req.Model, req.Window)
	}
	// Dropped before the turn log and the relay see it: one ending told
	// twice is still one turn.
	if s.repeatedEnding(req.SessionID, req.State) {
		return
	}
	if req.State == statusBusy {
		s.withdrawLimitOffer(req.SessionID)
	}
	// Read before the report closes the turn: a `done` with none open (a
	// /compact at an idle prompt) leaves no new conversation to move.
	turnEnded := req.State == statusDone && s.turns.busy(req.SessionID)
	// The window is told what the report means, not what it said: a
	// `waiting` outside a turn is a session idle at its prompt, and the
	// card would draw it as a human being blocked (see turnLog).
	if s.turns.report(req.SessionID, req.State) {
		s.noteUnread(req.SessionID, req.State == statusDone)
		s.publishHookStatus(statusEvent{
			ID:     req.SessionID,
			State:  req.State,
			Tool:   req.Tool,
			Detail: req.Detail,
			Reason: req.Reason,
		})
	}
	switch {
	case req.State == statusBusy:
		s.markTurn(req.SessionID, true)
	case req.State == statusDone && !req.cut:
		s.markTurn(req.SessionID, false)
	}
	if turnEnded {
		s.showHeldOffer(req.SessionID)
	}
	if req.State == statusBusy && req.Tool != "" {
		if watch := s.toolWatcher(); watch != nil {
			watch(req.SessionID, req.Tool, req.Detail)
		}
	}
	switch req.State {
	case statusDone:
		s.background.Store(req.SessionID, req.Background)
	case statusIdle:
		s.background.Delete(req.SessionID)
	}
	// The relay reads the stream raw: it keeps its own turn accounting,
	// and a report held back from the window still moves an errand.
	if watch := s.stateWatcher(); watch != nil {
		watch(req.SessionID, req.State)
	}
	// Every non-idle state is a point where a fresh assistant usage line
	// may have landed — a tool call mid-turn (busy), a prompt (waiting),
	// or the turn's end (done) — so refresh the context window then, and
	// off-thread so a stalled emit never blocks the hook's response. Skip
	// idle (SessionEnd): the session is ending, nothing new to read.
	if req.State != statusIdle {
		// Both readouts taken off the transcript go out together, on one
		// resolution of it: the context window, and the list the agent wrote
		// itself. A `TodoWrite` lands mid-turn like a usage line, and the card
		// that draws the count is looking at a session that has gone quiet, so
		// the read has to have happened before the turn ends.
		go s.emitReadouts(req.SessionID)
	}
	// A Kiro, Cursor or Crush session's name is read here rather than reported,
	// because none hands its hooks a file the title is in while each files
	// one of its own (title_filed.go). `done` is the turn end they raise, and
	// the read is off-thread for the same reason the usage one is.
	if req.State == statusDone {
		time.AfterFunc(turnEndFlushLag, func() { s.emitReadouts(req.SessionID) })
		go s.applyFiledTitle(req.SessionID)
		// Claude Code ends a turn a usage limit stopped with StopFailure, which
		// the plugin reports as `done`; whether it was a limit is in the
		// transcript, off-thread like every other read of it.
		go s.noteLimit(req.SessionID)
	}
}

// noteUnread persists whether this session's card is holding a finished turn
// nobody has read, so the mark survives the window reopening (docs/ceilings.md).
// It is written from here rather than from the window because a turn can end
// with no window attached at all: closed, or between a restart and its
// successor's window.
//
// Only the clear is deduped, and it is the whole hot path: `busy` is reported
// once per tool call, and without this every one of them would take the
// workspace database's write lock to change nothing. The mark itself is written
// on every finished turn, because the window clears that same column when the
// card is read and this process never sees it: a memo of the mark would swallow
// the next turn to end.
func (s *Service) noteUnread(id string, unread bool) {
	last, written := s.unread.Load(id)
	if !unread && written && last == unread {
		return
	}
	s.unread.Store(id, unread)
	if _, err := s.store.SetSessionUnread(context.Background(), api.SessionUnreadOptions{SessionID: id, Unread: unread}); err != nil {
		slog.Warn("terminal: record unread", "session", id, "err", err)
	}
}

// markTurn persists whether a turn is open in session id, so the next start
// knows which ones lich ended under (store.CutOpenTurns). `idle` is left out
// on purpose: with a turn open it is the CLI being killed, at a logout say,
// and that turn was cut too. Reports race, so each writes only what the turn
// log still says.
func (s *Service) markTurn(id string, open bool) {
	s.turnRows.mu.Lock()
	defer s.turnRows.mu.Unlock()
	if s.turns.busy(id) != open || s.turnRows.open[id] == open {
		return
	}
	if s.turnRows.open == nil {
		s.turnRows.open = map[string]bool{}
	}
	if open {
		s.turnRows.open[id] = true
	} else {
		delete(s.turnRows.open, id)
	}
	cut, err := s.store.MarkTurn(id, open)
	if err != nil {
		slog.Warn("terminal: record a turn", "session", id, "err", err)
		return
	}
	if cut {
		events.Send(s.hub.Emit, api.SessionCutEvent, api.SessionCut{ID: id})
	}
}

// TurnStopped is the person's Stop on the turn of session id's chat: lich may
// end before the agent confirms it, and a turn the person stopped was not cut.
// Only the row closes, and the busy reports still to come do not open it
// again: the turn itself goes on until its `done`.
func (s *Service) TurnStopped(id string) {
	s.turnRows.mu.Lock()
	defer s.turnRows.mu.Unlock()
	if !s.turns.busy(id) {
		return
	}
	if s.turnRows.open == nil {
		s.turnRows.open = map[string]bool{}
	}
	s.turnRows.open[id] = true
	if _, err := s.store.MarkTurn(id, false); err != nil {
		slog.Warn("terminal: record a stopped turn", "session", id, "err", err)
	}
}

// dropTurn forgets the turn a session started fresh left behind: the new
// conversation has nothing of it to continue.
func (s *Service) dropTurn(id string) {
	s.markTurn(id, false)
	s.dropCut(id)
}

func (s *Service) dropCut(id string) {
	cut, err := s.store.TakeCut(id)
	if err != nil {
		slog.Warn("terminal: drop a cut turn", "session", id, "err", err)
		return
	}
	if cut {
		events.Send(s.hub.Emit, api.SessionCutEvent, api.SessionCut{ID: id})
	}
}

// onSessionStart is the transport's session-start callback: the provider's
// CLI reporting which conversation it runs.
func (s *Service) onSessionStart(sessionID, providerSessionID, provider string) error {
	// The beat above, on the one report Crush can make. Its only hook
	// event is PreToolUse and neither script it registers there reports
	// a state (docs/hooks/session-state.md), so this arrives once per
	// tool call — measured 2026.09.03 against Crush 0.88.0 — and is the
	// only proof a Crush turn is running.
	s.beatHandsOn(sessionID, 0)
	nested, err := s.nestedStart(sessionID, providerSessionID)
	if err != nil {
		return err
	}
	if nested {
		slog.Debug("terminal: session-start from a nested CLI dropped",
			"session", sessionID, "provider_session", providerSessionID)
		return nil
	}
	s.markStarted(sessionID)
	if err := s.setConversation(sessionID, providerSessionID); err != nil {
		return err
	}
	s.reportDuplicate(sessionID, providerSessionID)
	// A SessionStart report is proof that *a* provider's CLI is running
	// in this PTY, and for a shell session that report is the only thing
	// that knows which — so its icon wears the reported mark.
	//
	// For a session lich spawned as a provider, the kind is the better
	// answer and it wins. A harness can run another harness's hooks:
	// Cursor CLI executes every Claude Code hook on the machine, the
	// user's own and each installed plugin's (measured on 2026.08.11,
	// `hookSource: claude-plugin`), so the lich plugin's own script
	// reports `claude` from inside a Cursor session and the card wore
	// Claude's mark one turn in. What a hook says is a claim; what lich
	// spawned is a fact.
	kind := s.providerKind(sessionID, provider)
	if kind == providers.Antigravity {
		if sess := s.sessionOf(sessionID); sess != nil {
			sess.prog.setAllowBlocked()
		}
	}
	events.Send(s.hub.Emit, api.SessionAgentEvent, agentEvent{ID: sessionID, Agent: kind})
	return nil
}

// reportDuplicate tells the window when the conversation sessionID just
// reported is already open in another card. A failed lookup costs the warning,
// never the report it rides on.
func (s *Service) reportDuplicate(sessionID, providerSessionID string) {
	holder, err := s.store.ConversationHolder(providerSessionID, sessionID)
	if err != nil {
		slog.Warn("terminal: find the conversation's other card", "session", sessionID, "err", err)
		return
	}
	if holder != "" {
		events.Send(s.hub.Emit, api.SessionDuplicateEvent, duplicateEvent{ID: sessionID, HeldBy: holder})
	}
}

// onTitle is the transport's ai-title callback.
func (s *Service) onTitle(id, title string) error {
	s.beatHandsOn(id, 0)
	applied, err := s.store.SetSessionTitle(id, title)
	if err != nil {
		return err
	}
	if applied {
		events.Send(s.hub.Emit, api.SessionTitleEvent, titleEvent{ID: id, Label: title})
	}
	return nil
}

// SetTitle names session id after title the way a provider's reported one does:
// only while the name is still automatic.
func (s *Service) SetTitle(id, title string) error { return s.onTitle(id, title) }

// onTouched is the transport's callback for a hook that names a session and
// reports nothing else.
func (s *Service) onTouched(id string) {
	s.beatHandsOn(id, 0)
	events.Send(s.hub.Emit, api.SessionTouchedEvent, touchedEvent{ID: id})
}

// emitData puts one session's output on the /events bridge — where terminal
// output goes whenever the /ws transport cannot carry it, whether because no
// client is connected or because the socket refused the frame.
func (s *Service) emitData(id string, data []byte) {
	events.Send(s.hub.Emit, api.TerminalDataEvents.Of(id), base64.StdEncoding.EncodeToString(data))
}

// Mount exposes an extra handler (the RPC dispatcher, the events push socket)
// on the transport listener, behind its token. No-op when the transport
// failed to start — those surfaces then simply don't exist, like /ws.
func (s *Service) Mount(pattern string, handler http.Handler) {
	if s.ws == nil {
		return
	}
	s.ws.mount(pattern, handler)
}

// noteInterrupt publishes the end of a turn the user stopped at the PTY: a lone
// Ctrl+C or Escape while lich has a turn open for that session (see noteInput
// and turnLog.interrupt). It is the fallback for the three providers that raise
// no event of their own when a turn is interrupted — Claude Code, Codex and
// oh-my-pi all skip the hook that would end it, so without this the card spins
// until some later turn finishes. A Codex turn a usage limit ended is closed
// here too (watchCodexLimits): Codex skips that hook for it as well. It
// publishes "interrupted" rather than "done" because stopping a turn is not
// finishing one, and it never opens a turn, so
// nothing is invented for a session lich never heard start. Whatever the
// provider reports next overwrites it: an event from inside the session always
// outranks a guess made from its keystrokes.
func (s *Service) noteInterrupt(id string) {
	if !s.turns.interrupt(id) {
		return
	}
	s.markTurn(id, false)
	s.publishStatus(statusEvent{ID: id, State: statusInterrupted})
	// The relay keeps its own turn accounting off the same stream, and a turn
	// that ended has to read as ended there too — a queued delivery waits on the
	// target's prompt being free.
	if watch := s.stateWatcher(); watch != nil {
		watch(id, statusInterrupted)
	}
	// An interrupted turn spent tokens like any other, and it may be the last
	// one for a while: refresh the readouts off the transcript, off the
	// caller's thread the way the hook path does. The task list goes with the
	// context window: an interrupted turn is exactly the one whose progress is
	// worth reading.
	go s.emitReadouts(id)
}

// SetSessionState wires fn to every session-state report the hooks deliver.
// Only one watcher: the relay is the only thing that needs the stream, and the
// window gets the same reports over its own event channel.
func (s *Service) SetSessionState(fn func(id, state string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onState = fn
}

// SetToolUse wires fn to the tool every PreToolUse report names. Only one
// watcher, the relay.
func (s *Service) SetToolUse(fn func(id, tool, detail string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onTool = fn
}

// SetUserTyped wires fn to every line a person sends at a session's prompt
// from the window. Only one watcher, the relay.
func (s *Service) SetUserTyped(fn func(id string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onTyped = fn
}

func (s *Service) toolWatcher() func(id, tool, detail string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.onTool
}

// SetSessionClosed wires fn to every session Close or ContinueIn takes down, called before
// its process is killed with the session that closed it (CloseBy), empty for a
// close the window made. Only one watcher, the relay (relay.SessionClosed).
func (s *Service) SetSessionClosed(fn func(id, closerID string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onClosed = fn
}

// SetCardClosed wires fn to every card Close takes down, after its process is
// gone. Unlike SetSessionClosed, a process ContinueIn ends and spawns again
// under the same card is not one.
func (s *Service) SetCardClosed(fn func(id string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onCardClosed = fn
}

// SetSessionExited wires fn to every session whose process ended on its own,
// called once lich has reaped it. Only one watcher, the relay
// (relay.SessionExited).
func (s *Service) SetSessionExited(fn func(id string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onExited = fn
}

// stateWatcher reads the watcher under the lock, so a report arriving while it
// is being wired sees one function or none, never a torn read.
func (s *Service) stateWatcher() func(id, state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.onState
}

// SetRestart wires the POST /restart endpoint to fn, the in-place relaunch the
// update flow triggers after replacing the binary. No-op when the transport
// failed to start — /restart then simply reports unavailable.
func (s *Service) SetRestart(fn func() error) {
	if s.ws == nil {
		return
	}
	s.ws.setRestart(fn)
}

// CloseTransport frees the loopback port for the next lich, before the slow
// part of quitting. No-op when the transport failed to start.
func (s *Service) CloseTransport() error {
	if s.ws == nil {
		return nil
	}
	return s.ws.close()
}

// sessionBaseEnv is what every session starts from: the process environment
// cleaned of AppImage runtime leakage, plus TERM. Clipped before the append —
// outside an AppImage childEnv hands back the caller's own slice, and appending
// into its spare capacity would write TERM into the array the caller still
// holds.
func sessionBaseEnv(env []string) []string {
	return append(slices.Clip(childEnv(env)), "TERM=xterm-256color")
}

// SetEnv replaces what a session spawned from now on inherits, after a re-read
// of the login shell replaced the environment lich booted with
// (internal/providers.Service.RefreshPath). A session already running keeps the
// environment it was born with: its PTY was handed a copy at spawn, and there
// is no way to reach into a live process's environment anyway.
func (s *Service) SetEnv(env []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.env = sessionBaseEnv(env)
}

// SetPromptLanguage wires where a spawn reads the language of the text lich
// hands it: the briefing on its command line, and prompt.EnvVar for whatever
// composes text inside the session. Read at every spawn, so a change in
// Settings reaches the sessions started after it. Without it every spawn is
// English, the default. Called at startup, before any session spawns.
func (s *Service) SetPromptLanguage(lang func() prompt.Lang) {
	s.promptLang = lang
}

func (s *Service) promptLanguage() prompt.Lang {
	if s.promptLang == nil {
		return prompt.English
	}
	return s.promptLang()
}

// sessionEnv is the environment for one PTY: the shared base, the project this
// session belongs to, the dev-server port its checkout owns, and the loopback
// coordinates a provider's hook needs to report this session's status back to
// lich. All of it is per-session, so this returns a fresh slice rather than
// aliasing (and appending to) the shared s.env.
//
// LICH_PROJECT_DIR and LICH_WORKTREE_PORT belong to the checkout rather than to
// the transport, so they are exported even when the transport failed to start.
// The rest are the transport's: with none there is nowhere to report, so a hook
// spawned in this PTY sees no LICH_PORT and no-ops, and the `lich` CLI it would
// have called has nothing to call.
func (s *Service) sessionEnv(id, projectID, cwd string) []string {
	env := make([]string, len(s.env), len(s.env)+6)
	copy(env, s.env)
	if dir := s.store.ProjectPath(projectID); dir != "" {
		env = append(env, "LICH_PROJECT_DIR="+dir)
	}
	if port := s.reserveWorktreePort(cwd); port > 0 {
		env = append(env, "LICH_WORKTREE_PORT="+strconv.Itoa(port))
	}
	if s.ws == nil {
		return env
	}
	env = append(env,
		"LICH_PORT="+strconv.Itoa(s.ws.port),
		"LICH_TOKEN="+s.ws.token,
		"LICH_SESSION_ID="+id,
		prompt.EnvVar+"="+string(s.promptLanguage()),
	)
	if bin := lichBin(); bin != "" {
		env = append(env, "LICH_BIN="+bin)
	}
	return env
}

// lichBin is the path of the running lich binary, exported as LICH_BIN so a
// session can call the `lich` CLI back (internal/cli) — which is how one
// session reaches another. The path rather than the name: an installed lich is
// on $PATH and a `task dev` build is not, and on a machine running both, the
// name would resolve to whichever came first rather than to the lich this
// session belongs to. Empty when the path cannot be resolved; nothing is
// exported then and a caller falls back to $PATH.
var lichBin = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		slog.Warn("resolve executable — LICH_BIN unset in sessions", "err", err)
		return ""
	}
	return exe
})

// Close terminates a session's shell, if any. It is the window's close, so no
// session is named as the one that asked for it.
func (s *Service) Close(_ context.Context, opts api.SessionIDOptions) (api.None, error) {
	return api.None{}, s.CloseBy(opts.ID, "")
}

// CloseBy is Close on behalf of closerID, the session that asked for it.
func (s *Service) CloseBy(id, closerID string) error {
	err := s.endProcess(id, closerID)
	s.mu.Lock()
	cardClosed := s.onCardClosed
	s.mu.Unlock()
	if cardClosed != nil {
		cardClosed(id)
	}
	return err
}

// endProcess ends a session's process and everything lich counted for it,
// leaving the card to whoever comes next under the same id: ContinueIn's
// respawn, or nothing when CloseBy closes the card.
func (s *Service) endProcess(id, closerID string) error {
	s.mu.Lock()
	sess, ok := s.sessions[id]
	if ok {
		delete(s.sessions, id)
		close(sess.done)
	}
	closed := s.onClosed
	s.mu.Unlock()
	if closed != nil {
		closed(id, closerID)
	}
	s.spawns.Delete(id)
	s.forgetProfileOffer(id)
	// A turn dies with its session, and an open one left behind would keep the
	// machine awake for a card that no longer exists.
	s.forgetTurn(id)
	s.markTurn(id, false)

	s.recap.cursors.forget(id)
	s.todos.cursors.forget(id)
	s.names.cursors.forget(id)
	// Synchronously, and before the row that the window is about to delete goes:
	// a write that loses that race is dropped silently (store.AddHandsOn), and
	// this is the last chance a closed card gets to keep what it was worked.
	s.FlushHandsOn()
	s.hands.forget(id)
	s.reread.forget(id)
	s.codexScans.forget(id)
	s.blocked.forget(id)
	var err error
	if ok {
		sess.endHookCheck()
		err = sess.pty.Close()
	}
	// After the process is gone: until then its hooks may still report.
	s.usageReports.forget(id)
	if s.ws != nil {
		s.ws.plugins.forget(id)
		s.ws.revokeScoped(id)
	}
	return err
}

// HandsOn is how long session opts.ID has been worked on, in whole seconds: the time
// it was reporting, being typed at or producing output for an open turn, minus
// every silence longer than handsOnIdleGap (see handsOn). Zero for a session
// nothing has been counted for yet, and up to handsOnFlush behind what has
// actually been measured — the readout is in minutes, so the debounce never
// shows.
func (s *Service) HandsOn(_ context.Context, opts api.SessionIDOptions) (int64, error) {
	return s.store.HandsOn(opts.ID)
}

// FlushHandsOn writes what every session has been worked since the last write.
// Called off the debounce, when a card closes and once on the way out, so a
// session's hours outlive the process that counted them.
func (s *Service) FlushHandsOn() {
	for id, seconds := range s.hands.drain() {
		if err := s.store.AddHandsOn(id, seconds); err != nil {
			s.hands.restore(id, seconds)
			slog.Warn("terminal: save hands-on time", "session", id, "err", err)
		}
	}
}

// beatHandsOn records activity in session id, and writes the arrears off the
// caller's goroutine once the debounce is up — a hook must never wait on
// SQLite, and neither must the PTY reader.
func (s *Service) beatHandsOn(id string, minGap time.Duration) {
	if s.hands.beat(id, minGap) {
		go s.FlushHandsOn()
	}
}

// Live answers live over RPC.
func (s *Service) Live(_ context.Context, opts api.SessionIDOptions) (bool, error) {
	return s.live(opts.ID), nil
}

// live reports whether a session has a process running right now. It is the
// difference between a card and a PTY: a session the user has not opened since
// lich started has a row in the store and nothing behind it to type at, so it can
// be listed but never addressed (internal/relay).
func (s *Service) live(id string) bool {
	return s.ptyOf(id) != nil
}

// LiveCount answers liveCount over RPC.
func (s *Service) LiveCount(_ context.Context, _ api.None) (int, error) {
	return s.liveCount(), nil
}

// liveCount is how many sessions have a process running right now, what the
// tray says a windowless lich is keeping alive.
func (s *Service) liveCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	live := 0
	for _, sess := range s.sessions {
		if sess.pty != nil && sess.service == nil {
			live++
		}
	}
	return live
}

// ptyOf returns the PTY for a session, or nil if it is not running.
func (s *Service) ptyOf(id string) ptyHandle {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.sessions[id]; ok {
		return sess.pty
	}
	return nil
}
