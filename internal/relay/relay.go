// Package relay lets one lich session hand a prompt to another and get an
// answer back, for the providers whose own CLI has no cross-session channel of
// its own. Claude Code has one; Codex, opencode, oh-my-pi and Crush do not, and
// this works the same for all five.
//
// The delivery is deliberately dumb: lich hands the message to the target's
// chat where it is drawn as one, and otherwise types it at the target's prompt
// and submits it, exactly as the user would. What it never
// does is read the answer off the terminal — a TUI's output is boxes, spinners
// and ANSI, and parsing it would mean a parser per provider, each hostage to a
// release. Instead the message it delivers asks the agent to report back by
// running `lich reply <ticket>`, so the answer is *written by the agent that
// produced it*. That is what keeps this provider-agnostic: anything that can
// run a shell command can answer.
package relay

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/scope"
	"github.com/lichdotdev/lich/internal/store"
)

const (
	// DefaultWait is how long Send blocks before handing the caller a ticket to
	// come back with. It sits under the 120s an agent's shell tool typically
	// allows a command, so a long errand ends in an answer this side chose —
	// "still working, wait on this ticket" — instead of a killed process and no
	// way back to the conversation.
	DefaultWait = 100 * time.Second
	// MaxWait bounds an explicit timeout. Past this the caller should be
	// polling with Wait, not holding a socket.
	MaxWait = 30 * time.Minute
	// ticketTTL is how long an unanswered ticket stays waitable after anyone
	// last wanted it — its creation, or a caller that stopped waiting on it —
	// and how long an errand that ended without an answer still takes a late
	// one. A target that never replies would otherwise leak one entry per
	// attempt for the life of the process.
	ticketTTL = time.Hour
	// defaultReceiptWindow is how long a task has to be picked up by the agent it
	// was typed at. A provider that read it reports UserPromptSubmit within a
	// second or two; this is generous against a machine under load, and short
	// enough that the sender learns in one tool call rather than at the ticket's
	// expiry an hour later.
	defaultReceiptWindow = 30 * time.Second
	// defaultDeliveryLimit is how long a queued task waits for its target to
	// reach a free prompt before the errand is reported undelivered (see
	// queueDelivery and awaitFree). Generous, because a provider on a loaded
	// machine can take a while to come up; past it the session is broken or
	// waiting on a person, and neither ends by itself. It is well inside ticketTTL on purpose: the
	// sender hears a failure it can act on rather than watching a ticket expire
	// an hour later with nothing said.
	defaultDeliveryLimit = 5 * time.Minute
	// PromptLimit bounds one relayed prompt. The message is typed into a TUI a
	// character at a time; a megabyte of it is a hang, not a prompt.
	PromptLimit = 8192
	// answerLimit bounds one reply. Generous — an answer is a summary, and the
	// caller reads it as command output.
	answerLimit = 64 * 1024
	// readyPoll is how often awaitReady asks whether a target's agent is up. It
	// only has to be quick against a human's patience, not against the machine.
	readyPoll = 250 * time.Millisecond
	// defaultSettleLimit caps how long a delivery waits for the target to finish
	// taking a paste in before it presses Enter anyway (see awaitSettled). It
	// only has to outlast a drain — the whole message is already in the PTY —
	// and it sits well inside the receipt window, so a target that never goes
	// quiet still gets its Enter in time to report reading it.
	defaultSettleLimit = 5 * time.Second
)

// How lich's own MCP server (internal/cli) is registered and what it calls its
// tools. They live here rather than beside the server because two other places
// need them and neither may depend on that one: the message this package
// composes has to name the reply tool, and the spawn path (internal/terminal)
// has to name the command to register. The server itself already depends on
// this package, so this is the only direction that closes no cycle.
const (
	// MCPServerName namespaces the tools in a client's list
	// (`mcp__lich__send_to_session` in Claude Code) and is the key lich
	// registers itself under.
	MCPServerName = "lich"
	// MCPSubcommand is the `lich` subcommand that serves them.
	MCPSubcommand = "mcp"
	// ToolReply answers a relayed message. It is the one tool named in prose,
	// because the receiving agent is told what to call.
	ToolReply = "reply_to_session"
	// ToolCollect drains the results waiting for a sender. Named in prose too:
	// the nudge typed at a sender's prompt is what tells it the tool exists.
	ToolCollect = "wait_for_answer"
	// ToolSend and ToolList are named here for the ping-pong breaker, which
	// reads a turn that only called relay tools as one that did no work.
	ToolSend = "send_to_session"
	ToolList = "list_sessions"
)

// Status values a Result carries.
const (
	// StatusAnswered means the target's agent replied and Answer holds it.
	StatusAnswered = "answered"
	// StatusPending means the message was delivered and the wait ran out first.
	// The ticket is still live: Wait picks the same answer up later.
	StatusPending = "pending"
	// StatusUnread means the task was typed at the target's prompt and nothing
	// there read it: the session never started working. See watchReceipt.
	StatusUnread = "unread"
	// StatusUnanswered means the target worked through the request and ended its
	// turn without replying here. Its answer, if it wrote one, is in that
	// session's own terminal and nowhere lich can read it — which is what
	// happens when an agent answers over a channel of its provider's own.
	StatusUnanswered = "unanswered"
	// StatusUndelivered means the task never reached a prompt: it was held back
	// for a session that was not at one, and that session died or stayed busy
	// past defaultDeliveryLimit. Nothing is queued anymore and nothing was read.
	StatusUndelivered = "undelivered"
	// StatusStopped means a subagent worker was closed before it answered
	// (SessionClosed). A caller that closed it itself hears it only while
	// holding the line, or when it is itself a worker somebody waits on; a
	// worker anyone else closed has it filed in its caller's inbox.
	StatusStopped = "stopped"
	// StatusExpired means nobody answered within ticketTTL and the ticket was
	// dropped (sweep). Only a sender that is itself a worker somebody waits on
	// hears it, filed in its inbox; any other sender finds the ticket unknown.
	StatusExpired = "expired"
)

// Session states the relay watches, spelled as the hook contract reports them
// (docs/hooks/session-state.md).
const (
	stateBusy    = "busy"
	stateDone    = "done"
	stateIdle    = "idle"
	stateWaiting = "waiting"
	// stateCompacting brackets a compaction without moving the turn; the report
	// closing it restates the session's state (internal/terminal).
	stateCompacting = "compacting"
	// stateInterrupted is not a hook report: lich raises it for a turn the user
	// stopped at the PTY (internal/terminal, noteInterrupt).
	stateInterrupted = "interrupted"
)

// Directions a RelayEvent carries. An empty direction clears the mark: the
// request it named is over, answered or expired.
const (
	DirectionOut = "out"
	DirectionIn  = "in"
)

type StalledEvent = api.RelayStalled

type RelayEvent = api.SessionRelay

// Sessions is the persistence the relay reads: every open session, so a label
// can be resolved to the session it names and the caller can be told what it
// may address. The store implements it.
type Sessions interface {
	LoadState(_ context.Context, _ api.None) ([]store.Project, error)
	// SetSessionSchedule clears a scheduled prompt once it has been typed at its
	// session (see deliverDue), and parks or drops the continuation of a turn a
	// usage limit ended (resume.go), and takes the person's own (schedule.go).
	SetSessionSchedule(sessionID string, at int64, prompt string) error
	// SetLichSchedule is SetSessionSchedule for the continuation lich parks
	// (resume.go): the row remembers it is lich's.
	SetLichSchedule(sessionID string, at int64, prompt string) error
	// SetAgentSchedule is SetSessionSchedule for a prompt an agent parked on its
	// own session.
	SetAgentSchedule(sessionID string, at int64, prompt string) error
	// SetSessionWatch writes a session's watch as it now stands (watch.go).
	SetSessionWatch(sessionID string, w api.SessionWatch) error
	// TakeCut takes down the mark of a turn lich ended under and reports
	// whether it was up, and PutCut puts it back and reports whether it did
	// (continueCut).
	TakeCut(sessionID string) (bool, error)
	PutCut(sessionID string) (bool, error)
	// SessionBranch is the branch of the checkout a session runs in, "" when
	// git cannot name one. A subagent's report names it (subagentReport).
	SessionBranch(sessionID string) string
	// SessionSubagentDepth is how deep a session runs as a subagent card, 0
	// for one nobody opened as a subagent (Peer.Subagent).
	SessionSubagentDepth(sessionID string) int
	// BotSession is whether the session works for a bot (store.BotSession).
	BotSession(sessionID string) (bool, error)
}

// Events is where the relay announces a request in flight. The app's event hub
// implements it; a nil one leaves the feature working and silent, which is the
// state a test that only exercises delivery is in.
type Events interface {
	Emit(name string, data any)
}

// Terminal is the PTY side: whether a session has a process running right now,
// whether its agent is at a prompt, and how to type at it. The terminal service implements it.
type Terminal interface {
	Live(_ context.Context, opts api.SessionIDOptions) (bool, error)
	// Reachable is Live or a chat running: whether a message can reach the
	// session at all. Live stays the question before a typed write, which a
	// chat cannot take.
	Reachable(_ context.Context, opts api.SessionIDOptions) (bool, error)
	Ready(_ context.Context, opts api.SessionIDOptions) (bool, error)
	// AtPrompt is Ready without minding what the person has typed there: the
	// question for a write that does not send (Insert).
	AtPrompt(id string) bool
	Write(_ context.Context, opts api.WriteOptions) (api.None, error)
	// QuietFor is how long that session's PTY has produced nothing, which is
	// how a delivery knows the target has finished taking the paste in before
	// it presses Enter behind it (see awaitSettled).
	QuietFor(id string) time.Duration
	// AgentName is the name that session's agent answers to in its provider's
	// peer roster, read out of the provider's own record. Empty when there is
	// none, which is what leaves the roster on the derived name.
	AgentName(id string) string
	// Status is the last session-status report the window was sent for that
	// session, zero when there is none: where the roster reads the tool and
	// the reason the card shows.
	Status(id string) api.SessionStatus
	// HoldInput keeps what the person at that session types out of the
	// submission this delivery is making, and hands it back at the prompt
	// afterwards. The returned release is called once the Enter is through
	// (see typeIn).
	HoldInput(id string) func()
	// ChatPrompt hands text and files to the session's chat as its next
	// message; ErrNoChat when that session is not drawn as one.
	ChatPrompt(id, text string, files []api.DropAttachment) (HandedPrompt, error)
	// ChatSteer sends text into the turn that session's chat is running, and
	// reports whether one was: false for no turn, and for no chat.
	ChatSteer(id, text string) (bool, error)
	// ChatOpened is whether that session's chat has opened its conversation,
	// which takes a prompt without touching anything its user is typing.
	ChatOpened(id string) bool
	// Chat is whether that session is drawn as a chat, which takes a message
	// whole as its next user message (docs/hooks/notification.md, Delivery).
	Chat(id string) bool
	// FinalMessage is the final message of that session's last turn, whole,
	// and whether lich can read one for it at all: its chat driver, or its
	// provider's transcript in a terminal.
	FinalMessage(id string) (string, bool)
	// Took is whether the agent in that session's terminal has read a message
	// holding mark, off its provider's record of the conversation, and whether
	// lich can tell at all.
	Took(id, mark string) (took, known bool)
	// BackgroundWork is whether that session's agent ended its last turn with
	// work of its own still running in the background, a command or a
	// subagent, where its provider says so; false where it cannot tell
	// (docs/ceilings.md).
	BackgroundWork(id string) bool
	// ContextTokens is how many tokens that session's conversation holds in its
	// context, where its provider records it: the footer's context readout.
	ContextTokens(id string) (int, bool)
}

type Peer = api.Peer

type Result = api.SendResult

// ticket is one outstanding errand. answer is written once, before done is
// closed, so every waiter reads it safely after the close.
//
// It carries both ends' ids and labels because the marks raised when it opens
// have to be taken down when it closes, and by then the roster may have moved
// on: a session renamed, or closed altogether, would otherwise leave a mark
// nothing can clear.
type ticket struct {
	fromID string
	sender string
	// extensionID and extensionName are the extension that sent it, when one
	// did: its message is introduced as the extension's rather than as the
	// command line's.
	extensionID   string
	extensionName string
	targetID      string
	target        string
	created       time.Time
	// thread is the target's unread channel thread its first delivery carried
	// (ticketThread).
	thread string
	// delivered is when the message started going into the target's PTY — zero
	// while the ticket is still waiting for the target's prompt. Turn
	// accounting reads it to tell an undelivered message apart from a live one;
	// which of two live ones came first is deliverySeq's question, never this
	// timestamp's.
	delivered time.Time
	// deliverySeq is the order this ticket was handed off in, counting from one.
	// Two errands can share a delivered timestamp — Windows' clock only moves
	// every ~15.6ms, and two messages land inside one tick easily — and "the
	// oldest delivery" then fell to Go's randomised map iteration, closing the
	// wrong errand about one time in ten. A counter is the order itself rather
	// than a reading of it, so no clock's resolution can flatten it.
	deliverySeq uint64
	// asked is the opening of the prompt this errand carried, on one line. It is
	// what names an errand to the agent working it: a session with more than one
	// open request has to be shown which is which before it can pick the ticket
	// its answer belongs to (see errandOfLocked). The whole prompt is not kept —
	// it runs to PromptLimit, and what a reader needs is the line they recognise.
	asked string
	// prompt is the task itself, composed into the message when it is handed
	// over (handOff): whether the target answers by its turn's final message
	// is known only then.
	prompt string
	done   chan struct{}
	answer string

	// attended is how many callers are blocked on this ticket right now. An
	// answer that lands while nobody is waiting has nowhere to be returned, so
	// it is typed at the sender's prompt instead — the same way the request
	// reached the target.
	attended int
	// private is a ticket sent by a caller the sender session's prompt does not
	// speak for: a subagent or workflow step inside it, which lich cannot tell
	// apart from the session itself. Its outcome is held for the ticket alone,
	// never drained by a no-ticket collect, counted or nudged (SendPrivate).
	private bool
	// subagent is a ticket sent with SendSubagent: its worker is the sender's
	// subagent, and its errand lives as long as the worker does.
	subagent bool
	// borrowed is a subagent errand at a session its sender did not open, which
	// its answer does not end (noteWorkerReportedLocked).
	borrowed bool
	// turnAnswers is an errand its worker answers by finishing its turn: the
	// turn's final message is the answer (answerByTurn). saidBefore is that
	// session's final message when the task was handed over, which a turn that
	// wrote nothing new still reads back.
	turnAnswers bool
	saidBefore  string
	// stoppedBy is the label of the session that closed the worker, empty when
	// the window did.
	stoppedBy string
	// loop is a task that continues a ping-pong streak: the loop notice rides
	// behind it (checkPingPong).
	loop bool
	// blockNoted is whether the sender was already told its subagent waits on a
	// permission in the block running now. A busy or done report ends the block.
	blockNoted bool
	// answered records that the answer is in, for the waiter that gave up in the
	// same instant it arrived: it leaves last and has to notice it was the one
	// holding the ticket.
	answered bool

	// stalled closes when the target finished a turn without replying here. See
	// Observe for how a turn is told apart from the one already running when the
	// message arrived.
	stalled chan struct{}
	// stopped is set before stalled closes when the errand ended because its
	// worker was closed (SessionClosed), which a waiter hears as stopped rather
	// than unanswered.
	stopped bool
	// unread closes when the target never reacted to the task at all. See
	// watchReceipt.
	unread chan struct{}
	// redelivered is whether the task was already typed in a second time, which
	// is what bounds watchReceipt's retry at one.
	redelivered bool
	// submitted is whether the Enter that sends the message went in. delivered
	// is stamped before the paste, for turn accounting; until the Enter the
	// agent has not seen the message, so an answer that names no ticket cannot
	// be about it (errandOfLocked).
	submitted bool
	// depth is how many relayed messages led to this one (chain.go).
	depth int
	// waited is when a caller last stopped waiting on this ticket without an
	// outcome. The ticket's hour runs from there as well as from its creation:
	// that caller was just told the errand is still open.
	waited time.Time
	// lapsed is when the errand ended without an answer. Its ticket stays
	// answerable for ticketTTL after that, in Service.lapsed.
	lapsed time.Time
	// lapsedAs is the status the errand ended with: unanswered or unread.
	lapsedAs string
	// undelivered closes when the message never got into the target's PTY at
	// all. See queueDelivery.
	undelivered chan struct{}
	// sawBusy is whether the target has been working since this ticket's turn
	// began; a turn that ends without it never started here.
	sawBusy bool
	// skipTurns is how many turn endings belong to work that was already running
	// when the message was delivered, which say nothing about this request. It
	// decides only where lich cannot tell what the agent has read (readBy).
	skipTurns int
	// began closes when the target's chat starts the turn carrying the message,
	// nil in a terminal.
	began <-chan struct{}
	// begun is whether a turn that read the message has ended. The errand is
	// still open after it when that turn was left waiting (turnCandidates).
	begun bool
	// owns is whether the turn running was already this errand's when another
	// message came in behind it (ownTurnLocked).
	owns bool
	// askedFor is whether the worker was asked for an errand left open that way
	// (leftOpenLocked).
	askedFor bool
}

// Service relays prompts between sessions. Tickets live in memory only: one
// exists for as long as its errand does, and a lich that restarted has no PTY
// left to answer into anyway.
type Service struct {
	mu sync.Mutex
	// announceMu orders the inbox announcements, which are counted and emitted
	// outside s.mu. See announceInbox.
	announceMu sync.Mutex
	tickets    map[string]*ticket
	// deliveries counts hand-offs, and stamps each ticket's deliverySeq.
	deliveries uint64
	// state is the last thing each session reported, so a delivery knows whether
	// it is landing in the middle of a turn. Only sessions the relay has heard
	// about appear; an unknown one is treated as not working, which is what a
	// session with no hooks installed looks like.
	state map[string]string
	// reported is what each session last said out loud, which is what the roster
	// publishes. It is not s.state: that one answers "is a turn running", and
	// there a waiting mid-turn has to keep reading as busy (see Observe). Here
	// waiting has to read as waiting — it is the one state that means a caller
	// must not send work in at all.
	reported map[string]string
	// ready is the inbox: finished errands waiting to be collected, keyed by
	// ticket so a Wait on the original ticket still finds its outcome.
	ready map[string]*inboxEntry
	// held is where the outcomes of private tickets wait, apart from ready, so
	// nothing that reads the inbox for a sender can reach them: only a Wait on
	// their ticket does. A subagent's report waits here too once it was handed
	// to its sender whole (takeNewsLocked).
	held map[string]*inboxEntry
	// lapsed is the errands that ended without an answer — a turn over with no
	// reply, or a task nobody read — kept answerable by their ticket. A worker
	// that hands its work to the background ends its turn before the work is
	// done, and its answer arrives later on the same ticket.
	lapsed map[string]*ticket
	// expired is the tickets sweep dropped unanswered, open, lapsed or held,
	// so a Wait on one says it expired instead of "unknown ticket", which reads
	// as a ticket the caller mistyped. Only that Wait hears of it: nothing is
	// announced or collected. Kept for ticketTTL, then dropped like the rest.
	expired map[string]expiredTicket
	// collectors is who is blocked in Collect right now, per sender. A result
	// stashed while one is registered wakes it instead of arming a nudge.
	collectors map[string][]chan struct{}
	// awaiting is who is blocked on whose answer right now (awaiting.go).
	awaiting awaiting
	// nudgeTimer is the armed debounce per sender, so a burst of results costs
	// one nudge rather than one per result.
	nudgeTimer map[string]*time.Timer
	// nudging serializes flushNudge per sender: it marks an entry nudged before
	// attempting delivery and only unmarks it after a failed attempt, so a second
	// flush racing that window — the debounce timer and Observe's end-of-turn
	// call both reach the same sender — must see the outcome of the first before
	// deciding, or it finds the entry still marked and gives up wrongly silent.
	nudging map[string]*sync.Mutex

	// shown is the card the window has on screen (shown.go).
	shown shownCard

	sessions Sessions
	term     Terminal
	events   Events
	// role is a session's role as a bot (SetRoles), nil while unwired.
	role func(sessionID string) string
	// seatThread is what a channel seat has not read of its channel
	// (SetSeatThread), nil while unwired.
	seatThread func(sessionID string) (string, func())
	now        func() time.Time
	// submitDelay separates the paste from the Enter that sends it (see
	// defaultSubmitDelay). A field so the suite can drop it to zero: the fakes
	// have no TUI to settle, and paying it per test would buy nothing.
	submitDelay time.Duration
	// receiptWindow is how long a delivered task has to be picked up before it
	// is called unread (see watchReceipt). A field for the same reason.
	receiptWindow time.Duration
	// deliveryLimit is how long a queued task waits for a prompt to reach
	// (defaultDeliveryLimit). A field for the same reason.
	deliveryLimit time.Duration
	// nudgeDelay is the debounce before a nudge is typed (defaultNudgeDelay).
	// A field for the same reason.
	nudgeDelay time.Duration
	// settleLimit caps the wait for a target to finish taking a paste in
	// (defaultSettleLimit). A field for the same reason.
	settleLimit time.Duration
	// chatTurnWait bounds the wait on a chat's turn starting for a delivery
	// that carries no ticket (defaultChatTurnWait). A field for the same reason.
	chatTurnWait time.Duration
	// finalSettle bounds how long a turn's end waits for its final message to
	// reach the transcript (answerByTurn).
	finalSettle time.Duration
	// plugins answers what a provider's sessions can do, which depends on state
	// this package has none of: whether the companion plugin is installed there,
	// and whether it is new enough to carry lich's own operations. Nil — the
	// state a test that does not care is in — reads as "nothing is installed":
	// no delivery is checked, and a relayed message names the command line.
	plugins Plugins
	// promptLang is the language of the text typed at sessions (SetPromptLanguage).
	promptLang func() prompt.Lang
	// reportedWorkers is the sessions that answered a subagent errand in the
	// turn running now; the turn ending finishes them (finishedWorkerLocked).
	reportedWorkers map[string]bool
	// resumes is the sessions holding a continuation lich parked after a usage
	// limit (resume.go), so a turn starting there can drop it.
	resumes map[string]bool
	// workerFinished is told about a worker that finished. Nil leaves every
	// worker running, the state a test that does not care is in.
	workerFinished func(workerID string) error
	// raiseWindow brings lich's window to the front (SetRaiseWindow).
	raiseWindow func(sessionID string)
	// mergesTold is the merges already announced, by checkout and number, so
	// the pull request watch and the Pulls screen's merge never announce one twice.
	mergesTold map[string]bool
	// compacted is the sessions whose compaction started and has not been closed
	// by a later report yet: that report is where their open errands are typed
	// back in (compactReminderLocked), once per compaction.
	compacted map[string]bool
	// turnTools is what each session's open turn has run, and streaks the
	// idle hops in a row per pair of sessions (pingpong.go).
	turnTools map[string]turnTools
	streaks   map[sessionPair]int
	// edits is who last edited each path, for the edit-overlap notice
	// (editnote.go).
	edits edits
	// merges is the merges other checkouts' sessions are still to be told of
	// (mergenote.go), read through headCommit and mergeCollisions.
	merges          mergeNotes
	headCommit      func(path string) string
	mergeCollisions func(checkout, commit, base string) []string
}

// Plugins is what the relay needs to know about the companion plugin
// (internal/agentplugin implements it). Both questions are about a provider's
// sessions rather than about one session, because that is the grain the plugin
// is installed at.
type Plugins interface {
	// Installed is whether those sessions report their state to lich at all,
	// which is what makes a missing report mean something (see watchReceipt).
	Installed(kind string) bool
	// HasTools is whether they can call lich's own operations, which decides
	// whether a relayed message names a tool or the shell command.
	HasTools(kind string) bool
}

// New returns a relay reading its roster from sessions, typing through term and
// announcing what is in flight on events.
func New(sessions Sessions, term Terminal, events Events) *Service {
	return &Service{
		tickets:         make(map[string]*ticket),
		state:           make(map[string]string),
		reported:        make(map[string]string),
		ready:           make(map[string]*inboxEntry),
		held:            make(map[string]*inboxEntry),
		lapsed:          make(map[string]*ticket),
		expired:         make(map[string]expiredTicket),
		reportedWorkers: make(map[string]bool),
		resumes:         make(map[string]bool),
		collectors:      make(map[string][]chan struct{}),
		nudgeTimer:      make(map[string]*time.Timer),
		nudging:         make(map[string]*sync.Mutex),
		mergesTold:      make(map[string]bool),
		compacted:       make(map[string]bool),
		turnTools:       make(map[string]turnTools),
		streaks:         make(map[sessionPair]int),
		edits:           edits{last: make(map[string]edit), held: make(map[string][]overlap)},
		merges:          mergeNotes{landed: make(map[string][]landing), ready: make(map[string][]string)},
		sessions:        sessions,
		term:            term,
		events:          events,
		now:             time.Now,
		submitDelay:     defaultSubmitDelay,
		receiptWindow:   defaultReceiptWindow,
		deliveryLimit:   defaultDeliveryLimit,
		nudgeDelay:      defaultNudgeDelay,
		settleLimit:     defaultSettleLimit,
		chatTurnWait:    defaultChatTurnWait,
		finalSettle:     defaultFinalSettle,
	}
}

// SetPlugins wires what the relay can ask about the companion plugin. Without
// it a target that never reacts is indistinguishable from one lich cannot hear,
// and every relayed message names the command line. Called at startup, before
// any errand exists.
func (s *Service) SetPlugins(plugins Plugins) {
	s.plugins = plugins
}

// SetPromptLanguage wires where the relay reads the language of the text it
// types at a session. It is read again for every message rather than once,
// so a change in Settings reaches the next message. Without it the relay
// speaks English, the default. Called at startup, before any errand exists.
func (s *Service) SetPromptLanguage(lang func() prompt.Lang) {
	s.promptLang = lang
}

func (s *Service) lang() prompt.Lang {
	if s.promptLang == nil {
		return prompt.English
	}
	return s.promptLang()
}

type PeersOptions = api.PeersOptions

// Peers lists the live sessions From may address, in the order the sidebar
// shows them. A session with no PTY running is left out: there is nothing there
// to type at, and offering it would only produce a message nobody ever reads.
func (s *Service) Peers(_ context.Context, opts PeersOptions) ([]Peer, error) {
	fromID := opts.From
	found, err := s.roster(fromID)
	if err != nil {
		return nil, err
	}
	peers := make([]Peer, 0, len(found))
	for _, c := range found {
		peers = append(peers, c.Peer)
	}
	return peers, nil
}

type SendOptions = api.SendOptions

// Send types Prompt at the prompt of the session labelled Target and waits for
// its agent to answer. Project narrows the search when the same label exists in
// more than one project; empty searches them all. WaitSeconds bounds the wait —
// 0 uses DefaultWait.
//
// The wait running out is not a failure: the errand is open, and the returned
// ticket is what picks its outcome up later. A target that is not at a prompt
// yet is not a failure either — the task is queued and delivered when it is
// (see queueDelivery). ctx is the caller's: one that hangs up mid-wait hears
// nothing, and the errand's outcome goes to its inbox as if its wait had run out.
func (s *Service) Send(ctx context.Context, opts SendOptions) (Result, error) {
	return s.send(ctx, opts, errandShared, waitFor(opts.WaitSeconds))
}

// SendPrivate is Send for a caller that runs inside the sender session without
// being its agent: a subagent or a workflow step. Every call from that session
// reaches lich as the session, so this is how the caller keeps its errand to
// itself — the outcome is collected by its ticket alone, and nothing is typed at
// the session's prompt or counted on its card about it.
func (s *Service) SendPrivate(ctx context.Context, opts SendOptions) (Result, error) {
	return s.send(ctx, opts, errandPrivate, waitFor(opts.WaitSeconds))
}

// SendSubagent is Send for a worker opened as the sender's subagent (`lich open
// --subagent`), so the errand behaves like the subagent it replaces: the report
// reaches the sender whole where its chat takes it (flushNudge), the errand is not
// dropped by ticketTTL while the worker lives (sweep), and the sender hears once
// when the worker blocks on a permission (Observe). It needs a sending session:
// there is nobody else to report to.
func (s *Service) SendSubagent(ctx context.Context, opts SendOptions) (Result, error) {
	if opts.From == "" {
		return Result{}, fmt.Errorf("a subagent reports to the session that asked for it, and this call came from no session")
	}
	return s.send(ctx, opts, errandSubagent, waitFor(opts.WaitSeconds))
}

// ErrandOpen is whether errand ticket is still waiting on its worker's
// answer.
func (s *Service) ErrandOpen(ticket string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, open := s.tickets[ticket]
	return open
}

// Owes is whether sessionID holds an errand its asker still waits on: open,
// queued for it, or lapsed and still answerable by its ticket. Its
// conversation is the only place that knows the errand and its ticket.
func (s *Service) Owes(sessionID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.errandOpenAtLocked(sessionID) {
		return true
	}
	for _, t := range s.lapsed {
		if t.targetID == sessionID {
			return true
		}
	}
	return false
}

// Working is whether sessionID's hooks last reported a turn running. Unlike
// Deliverable, it does not read a prompt free once a terminal fell silent or a
// chat's conversation is open: those take a message mid-turn.
func (s *Service) Working(sessionID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state[sessionID] == stateBusy
}

// Awaits is whether sessionID sent an errand that is still out, or has an
// outcome in its inbox no notice named yet: either is typed at its prompt, so
// a session stopped meanwhile never hears it. An outcome already named is
// left for the session to collect; it no longer holds anything up.
func (s *Service) Awaits(sessionID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.tickets {
		if t.fromID == sessionID {
			return true
		}
	}
	for _, e := range s.ready {
		if e.fromID == sessionID && !e.nudged {
			return true
		}
	}
	return false
}

// HandSubagent is SendSubagent that waits for nothing: the errand is opened
// and its task handed over, or held until the worker is at a prompt, and the
// ticket comes back at once, its outcome reaching the asker as an envelope.
// /subagent answers in the time a hook waits, long before any worker could.
func (s *Service) HandSubagent(ctx context.Context, opts SendOptions) (Result, error) {
	if opts.From == "" {
		return Result{}, fmt.Errorf("a subagent reports to the session that asked for it, and this call came from no session")
	}
	return s.send(ctx, opts, errandSubagent, 0)
}

// errandMode is who an errand's outcome is for: the sending session (Send), the
// one caller holding its ticket (SendPrivate), or the sending session as its
// subagent's (SendSubagent).
type errandMode int

const (
	errandShared errandMode = iota
	errandPrivate
	errandSubagent
)

func (s *Service) send(ctx context.Context, opts SendOptions, mode errandMode, wait time.Duration) (Result, error) {
	fromID, target, project, prompt := opts.From, opts.Target, opts.Project, opts.Prompt
	prompt = sanitize(prompt)
	if strings.TrimSpace(prompt) == "" {
		return Result{}, fmt.Errorf("nothing to send: the prompt is empty")
	}
	if len(prompt) > PromptLimit {
		return Result{}, fmt.Errorf("prompt is %d bytes, over the %d limit: "+
			"name the paths to read instead of pasting their contents", len(prompt), PromptLimit)
	}

	dest, err := s.resolve(ctx, fromID, target, project)
	if err != nil {
		return Result{}, err
	}
	if err := scope.Target(ctx, dest.Peer.Label, dest.Confined); err != nil {
		return Result{}, err
	}
	s.mu.Lock()
	depth := s.chainDepthLocked(fromID)
	s.mu.Unlock()
	if depth >= maxChainDepth {
		return Result{}, chainTooDeep(depth, dest.Peer.Label)
	}
	loop, err := s.checkPingPong(fromID, dest.ID, dest.Peer.Label, dest.Peer.Kind)
	if err != nil {
		return Result{}, err
	}
	sender := s.labelOf(fromID)

	id, err := newTicketID()
	if err != nil {
		return Result{}, err
	}
	t := &ticket{
		fromID:        fromID,
		sender:        sender,
		extensionID:   opts.ExtensionID,
		extensionName: opts.ExtensionName,
		targetID:      dest.ID,
		target:        dest.Peer.Label,
		created:       s.now(),
		asked:         askedExcerpt(prompt),
		prompt:        prompt,
		loop:          loop,
		depth:         depth,
		private:       mode == errandPrivate,
		subagent:      mode == errandSubagent,
		borrowed:      dest.OriginID != fromID,
		done:          make(chan struct{}),
		stalled:       make(chan struct{}),
		unread:        make(chan struct{}),
		undelivered:   make(chan struct{}),
	}
	s.mu.Lock()
	expired, senders := s.sweep()
	// The caller attends from the moment the ticket exists: it always goes on
	// to await, and an answer landing before then is its to carry out.
	t.attended = 1
	s.tickets[id] = t
	s.mu.Unlock()
	s.clearAll(expired)
	s.announceInboxAll(senders)

	largeContext := s.largeContext(dest.ID)
	takes, err := s.takesDelivery(dest.ID)
	if err != nil {
		s.mu.Lock()
		delete(s.tickets, id)
		s.mu.Unlock()
		return Result{}, err
	}
	if takes {
		// A target that takes the message now is written to on the caller's own
		// goroutine, so a PTY that refuses the write is the error this call
		// returns rather than an outcome mailed to the sender later.
		if err := s.handOff(id, t, dest.Peer.Kind); err != nil {
			s.mu.Lock()
			delete(s.tickets, id)
			s.mu.Unlock()
			return Result{}, err
		}
	} else {
		go s.queueDelivery(id, t, dest)
	}
	// The caller's own wait bounds this call and nothing else: the errand
	// outlives it either way, and blocking past what was asked would run past
	// the HTTP client's own budget (internal/cli, waitBudget) and report a
	// timeout on an errand that is running perfectly well.
	result := s.await(ctx, id, t, wait)
	result.Private = t.private
	result.TargetContext = largeContext
	return result, nil
}

// handOff composes a ticket's message, hands it to the target's chat, or types
// it where no chat takes it, and starts everything that watches what becomes of
// it. Called either on the caller's goroutine or, for a target that was not at
// a prompt yet, on the one holding the message back; and once more from
// watchReceipt, when the first write reached a terminal nothing was reading.
func (s *Service) handOff(id string, t *ticket, kind string) error {
	thread, read := s.ticketThread(t)
	message := joinThread(s.taskMessage(id, t, kind), thread)
	// Stamped before the chat is handed it too: its session's busy report can
	// arrive milliseconds after the prompt is queued.
	busy := s.stampDelivery(t)
	handed, err := s.term.ChatPrompt(t.targetID, message, nil)
	if errors.Is(err, ErrNoChat) {
		err := s.typeTask(id, t, kind, message, busy)
		if err == nil {
			read()
		}
		return err
	}
	if err != nil {
		return fmt.Errorf("deliver to %q: %w", t.target, err)
	}
	s.mu.Lock()
	t.began = handed.Began
	s.mu.Unlock()
	read()
	// Queued for the chat is submitted the way an Enter typed into a busy
	// session is: the agent reads it once its turn is free.
	s.markSubmitted(id, t)
	return nil
}

// stampDelivery stamps the ticket as delivered now and reports whether the
// target was busy, which decides the turn this message lands in.
func (s *Service) stampDelivery(t *ticket) bool {
	read := s.readOpen(t.targetID)
	s.mu.Lock()
	defer s.mu.Unlock()
	// Read here rather than at Send: a queued message can wait out a whole setup
	// script, and what the target was doing back then decides nothing about the
	// turn this message lands in.
	busy := s.state[t.targetID] == stateBusy
	if busy {
		t.skipTurns = 1
		s.ownTurnLocked(t.targetID, read)
	}
	// Stamped before the write, not after: a delivery is two writes a beat apart
	// (see typeIn), and turn accounting ignores an undelivered ticket. A target
	// reporting inside that beat would be lost — its busy report, and the ticket
	// is closed unread with the message queued and the reply that follows landing
	// on nothing; its done, and the skip meant for the turn already running is
	// spent on the turn that carries the answer.
	t.delivered = s.now()
	s.deliveries++
	t.deliverySeq = s.deliveries
	return busy
}

// markSubmitted records that the agent has the message, and raises both cards'
// marks.
func (s *Service) markSubmitted(id string, t *ticket) {
	s.mu.Lock()
	t.submitted = true
	s.mu.Unlock()
	// Announced only once the message is actually in: a mark raised before the
	// write would survive a delivery that never happened.
	s.announce(t.targetID, t.sender, DirectionIn, id)
	s.announce(t.fromID, t.target, DirectionOut, id)
}

// queueDelivery holds a task back until its target is at a prompt, then hands
// it over.
//
// A session opened a moment ago may not have its agent up yet, and starting it
// can outlast the budget of the call that sent the task — that is the main path
// of a fan-out, where every worker was just opened. Failing there loses the task
// outright and leaves the sender guessing when to try again, so the wait moved
// off the caller: it gets its ticket, and the message goes in when there is
// something there to read it.
//
// A wait that can never end is reported rather than left open. The sender
// hears it the way it hears any other outcome — through the inbox, or on the
// ticket it is still holding — because a promise of news at your prompt has to
// be kept by the failures too.
func (s *Service) queueDelivery(id string, t *ticket, dest candidate) {
	err := s.awaitReady(dest, s.now().Add(s.deliveryLimit))
	if err == nil {
		err = s.handOff(id, t, dest.Peer.Kind)
	}
	if err != nil {
		s.failDelivery(id, t, err)
	}
}

// failDelivery closes an errand whose message never reached a prompt, and tells
// the sender: the one still holding the ticket hears it from its own wait,
// anyone who has moved on finds it in the inbox. The ticket is checked to be
// the live one first — a delivery that failed after the message went in races
// Observe, which may have closed the same errand from the other side.
func (s *Service) failDelivery(id string, t *ticket, cause error) {
	slog.Warn("relay: task never reached a prompt", "target", t.target, "err", cause)
	s.mu.Lock()
	current, live := s.tickets[id]
	if !live || current != t {
		s.mu.Unlock()
		return
	}
	delete(s.tickets, id)
	close(t.undelivered)
	unattended := t.attended == 0
	if unattended {
		s.stashLocked(id, t, StatusUndelivered, "")
	}
	s.mu.Unlock()

	s.clear(t)
	if unattended {
		s.announceInbox(t.fromID)
	}
}

// MaxWaitSeconds is MaxWait in the unit every caller states a wait in. Exported
// because the clamp has to happen before the multiplication that would overflow
// it, which means every surface taking a number of seconds needs the bound
// itself rather than the Duration (internal/cli, waitBudget).
const MaxWaitSeconds = int(MaxWait / time.Second)

// waitFor clamps a caller's requested wait into the supported range.
//
// The seconds are clamped before they become a Duration, not after: a Duration
// is int64 nanoseconds, so a number past about 9.2e9 overflows into a negative
// one — which reads as shorter than MaxWait and hands back a timer that has
// already fired, answering a caller that asked to wait longer by not waiting at
// all.
func waitFor(seconds int) time.Duration {
	if seconds <= 0 {
		return DefaultWait
	}
	if seconds > MaxWaitSeconds {
		return MaxWait
	}
	return time.Duration(seconds) * time.Second
}

// expiredTicket is what a Wait on a ticket sweep dropped answers with.
type expiredTicket struct {
	target  string
	private bool
	at      time.Time
}

// lastActive is the latest moment a ticket was known to be wanted: when it was
// created, or when a caller last stopped waiting on it.
func lastActive(t *ticket) time.Time {
	if t.waited.After(t.created) {
		return t.waited
	}
	return t.created
}

// sweep drops tickets nobody answered in time and returns them, so the caller
// can take their marks down after releasing s.mu. Inbox entries nobody
// collected age out on the same TTL — a sender that never drains would
// otherwise grow the inbox by one entry per errand for the life of the
// process. Called under the lock on the paths that already hold it, which is
// often enough for a map that grows one entry per errand. A ticket a caller is
// blocked on is never dropped: that caller would be told the errand is still
// open on a ticket that is already gone. A sender that is itself a worker
// somebody waits on has its report held by the errand (awaitsOutcomeLocked),
// so the expiry is filed in its inbox, where it resumes it, as SessionClosed
// files a stop.
func (s *Service) sweep() ([]*ticket, []string) {
	var expired []*ticket
	touched := map[string]bool{}
	cutoff := s.now().Add(-ticketTTL)
	for id, t := range s.tickets {
		if t.attended == 0 && lastActive(t).Before(cutoff) && !s.workerHolds(t.subagent, t.targetID) {
			delete(s.tickets, id)
			expired = append(expired, t)
			if !t.private && s.owesSubagentAnswerLocked(t.fromID) {
				s.stashLocked(id, t, StatusExpired, "")
				touched[t.fromID] = true
			} else {
				s.expired[id] = expiredTicket{target: t.target, private: t.private, at: s.now()}
			}
		}
	}
	for id, e := range s.ready {
		if e.ready.Before(cutoff) && !s.workerHolds(e.subagent, e.targetID) {
			delete(s.ready, id)
			if e.fromID != "" {
				touched[e.fromID] = true
			}
		}
	}
	for id, t := range s.lapsed {
		if t.lapsed.Before(cutoff) && !s.workerHolds(t.subagent, t.targetID) {
			delete(s.lapsed, id)
			s.expired[id] = expiredTicket{target: t.target, private: t.private, at: s.now()}
		}
	}
	// A held outcome expires on the same clock, announced nowhere: nobody was
	// ever told it was there.
	for id, e := range s.held {
		if e.ready.Before(cutoff) {
			delete(s.held, id)
			s.expired[id] = expiredTicket{target: e.target, private: e.private, at: s.now()}
		}
	}
	for id, e := range s.expired {
		if e.at.Before(cutoff) {
			delete(s.expired, id)
		}
	}
	senders := make([]string, 0, len(touched))
	for fromID := range touched {
		senders = append(senders, fromID)
	}
	return expired, senders
}

// expireTickets runs sweep on the relay's own clock, so an errand ages out
// even while nobody calls in: an outcome filed for it (sweep) has to reach its
// sender without waiting for that sender's next call.
func (s *Service) expireTickets() {
	s.mu.Lock()
	expired, senders := s.sweep()
	s.mu.Unlock()
	s.clearAll(expired)
	s.announceInboxAll(senders)
}

// workerHolds is whether a subagent's worker is still running, which keeps its
// errand off ticketTTL: a worker that runs longer than the hour is the case a
// subagent exists for, and its report has to find its way home. Closing the
// worker ends the errand (SessionClosed), and the TTL runs from there. Called
// under s.mu.
//
// A liveness it cannot read holds the errand: dropping a report that is still
// on its way cannot be undone, keeping one an hour longer can.
func (s *Service) workerHolds(subagent bool, targetID string) bool {
	if !subagent {
		return false
	}
	live, err := s.term.Reachable(context.Background(), api.SessionIDOptions{ID: targetID})
	if err != nil {
		slog.Warn("relay: read whether a worker still runs", "session", targetID, "err", err)
		return true
	}
	return live
}

// ticketIDBytes is the length of a ticket id before hex encoding. Short enough
// to read back off a terminal, wide enough that two live errands never collide.
const ticketIDBytes = 4

func newTicketID() (string, error) {
	raw := make([]byte, ticketIDBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate ticket id: %w", err)
	}
	return hex.EncodeToString(raw), nil
}
