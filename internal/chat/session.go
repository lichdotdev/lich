package chat

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/project"
	"github.com/lichdotdev/lich/internal/terminal"
)

// The states a chat reports to the card, the hooks' own words
// (docs/hooks/session-state.md).
const (
	stateBusy       = "busy"
	stateDone       = "done"
	stateWaiting    = "waiting"
	stateCompacting = "compacting"
)

// The stop reasons a turn ends with, ACP's own.
const (
	stopEndTurn   = "end_turn"
	stopCancelled = "cancelled"
	stopError     = "error"
)

var (
	errTurnRunning = errors.New("the agent is still working on the last message")
	errNoTurn      = errors.New("no turn is running")
)

// driver speaks one structured protocol to a provider's process.
type driver interface {
	// open runs the handshake and opens conversation resume, "" for a new
	// one, and returns the id the provider runs it under, "" when the
	// provider names it only once the first message is sent.
	open(ctx context.Context, resume string) (string, error)
	// prompt sends the person's message. The turn ends through endTurn.
	prompt(m message) error
	// follow sends the message the person wrote while the agent waited on
	// questions, which were just declined, in the turn still running.
	follow(m message) error
	// cancel asks the provider to stop the turn in flight.
	cancel() error
	// handle reads one line the provider wrote.
	handle(line []byte)
	// stopped is told the provider's stdout ended.
	stopped()
	// setOption sets option o to value, errRelaunch when only a new process
	// can. What the chat can be set to reaches it through setOptions.
	setOption(ctx context.Context, o api.ChatOption, value string) error
}

// permission is a question the agent asked and nobody has answered yet.
type permission struct {
	options   []api.ChatPermitOption
	defaultNo bool
	reply     func(api.ChatPermitOption) error
	// dismiss answers it no, for a turn that ended under it.
	dismiss func()
}

// chatSession is one session's chat while its process runs.
type chatSession struct {
	// again is the message ChatSendAgain may send (again.go), nil for none.
	again     *again
	svc       *Service
	id        string
	kind      string
	projectID string
	cwd       string
	conv      *conversation
	proc      *terminal.ChatProcess
	drv       driver
	out       *wire

	// reportMu makes a busy report and the turn's end one order: a tool
	// started on another goroutine than the end's could report busy after the
	// done and leave the card working with no turn. It is taken before mu.
	reportMu sync.Mutex
	// afterToolCheck is a test's gate between toolStarted's check and report.
	afterToolCheck func()

	mu      sync.Mutex
	running bool
	// stopping is set once the person stopped the turn in flight. Only their
	// stop takes back a message nothing answered: ACP's follow-up cancels the
	// turn too, and that message was meant to stay.
	stopping bool
	since    time.Time
	// before is the checkout as the turn in flight found it, nil where it
	// could not be read.
	before *project.Lines
	// files tells each call of the turn the files it changed.
	files     fileWatch
	perms     map[string]permission
	questions map[string]question
	exited    chan struct{}
	bound     string
	opts      []api.ChatOption
	cmds      []api.ChatCommand
	shells    []api.ChatShell
	workflows []api.ChatWorkflow
	subagents []api.ChatSubagent
	// next are the messages for the turns after this one, oldest first: one a
	// provider that takes none during a turn is sent once the turn ends, and
	// those the relay delivered while it ran.
	next []pending
	// tokens is the provider's last count of the conversation's tokens.
	tokens int
	// opened is set once the conversation is open, before which a message
	// would land mid-handshake.
	opened bool
	// ready closes once the handshake ended, openErr saying how (waitOpen).
	ready   chan struct{}
	openErr error
	// ending is set once the process is on its way out, by stop or by its own
	// death: a turn that ends then was cut, whatever the agent says of it as it
	// goes.
	ending bool
	// why is what failure said of the turn in flight, and fault how the last
	// turn that ended failed (TurnFault).
	why, fault terminal.TurnFault
	// background is whether the agent has work running in the background.
	background bool
	// transcript is set when lich read the conversation from Claude Code's
	// transcript, which History shows before the handshake ends.
	transcript bool
	// turns counts the turns begun, offer is the one whose end is open to a
	// suggestion (0 for none), and noOffer is set when the turn in flight
	// gets none (unsuggested).
	turns, offer int
	noOffer      bool
	// from is how many items the conversation held as the turn began, and said
	// the last turn's final message, kept as it ended: the next one may begin
	// before the relay reads it.
	from int
	said string
	// first is from as the turn began, which disown leaves alone, and edits
	// the calls of the last turn to end that changed a file (TurnEdits).
	first int
	edits []api.ChatToolCall
	// titled is set once the session's name was asked for (titleAfter).
	titled bool
}

// pending is a message waiting for a turn of its own. began, when set, closes
// once that turn starts.
type pending struct {
	msg   message
	began chan struct{}
}

// wire writes one JSON value per line to a provider's stdin.
type wire struct {
	mu sync.Mutex
	w  io.Writer
}

func (w *wire) send(v any) error {
	line, err := json.Marshal(v)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	_, err = w.w.Write(append(line, '\n'))
	return err
}

// read feeds every line the provider writes to the driver until its stdout
// ends. A line has no length limit: Claude Code's system/init and a tool's
// result run past bufio.Scanner's.
func (c *chatSession) read() {
	r := bufio.NewReader(c.proc.Stdout)
	for {
		line, err := r.ReadBytes('\n')
		if line = []byte(strings.TrimSpace(string(line))); len(line) > 0 {
			c.drv.handle(line)
		}
		if err != nil {
			break
		}
	}
	c.drv.stopped()
	<-c.proc.Done()
	c.died()
}

// died closes the chat after its process exited, telling the window why when
// it took a turn with it.
func (c *chatSession) died() {
	// An ACP turn ends on another goroutine: the chat stays until that end is
	// told, since whoever hears it asks the chat how the turn went (TurnFault).
	c.reportMu.Lock()
	c.mu.Lock()
	running := c.running
	c.ending = true
	c.mu.Unlock()
	c.reportMu.Unlock()
	if running {
		why := lastLines(strings.TrimSpace(c.proc.Stderr()), 5)
		c.failed(api.NoticeAgentExited, strings.TrimSuffix(exitNotice(c.proc.Stderr()), why), why)
		c.endTurn(stopError)
	}
	// the shells, workflows and subagents ran in the process: they are gone with it
	c.mu.Lock()
	had, hadWorkflows, hadSubagents := len(c.shells) > 0, len(c.workflows) > 0, len(c.subagents) > 0
	c.mu.Unlock()
	if had {
		c.setShells([]api.ChatShell{})
	}
	if hadWorkflows {
		c.setWorkflows([]api.ChatWorkflow{})
	}
	if hadSubagents {
		c.setSubagents([]api.ChatSubagent{})
	}
	c.setBackground(false)
	// forgotten before exited closes: stop returns on exited, and End's caller
	// must find the chat gone
	c.svc.forget(c)
	close(c.exited)
}

// exitNotice is what a chat says when its process died under a turn: the end
// of its stderr, which is where a provider says why.
func exitNotice(stderr string) string {
	stderr = strings.TrimSpace(stderr)
	if stderr == "" {
		return "The agent's process exited."
	}
	return "The agent's process exited: " + lastLines(stderr, 5)
}

func lastLines(text string, n int) string {
	lines := strings.Split(text, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// beginTurn opens a turn for the message the person just sent.
func (c *chatSession) beginTurn() error {
	from := len(c.conv.snapshot())
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return errTurnRunning
	}
	c.running, c.since, c.before, c.stopping = true, time.Now(), nil, false
	c.why, c.fault = terminal.TurnFault{}, terminal.TurnFault{}
	c.turns, c.offer, c.from, c.first = c.turns+1, 0, from, from
	c.mu.Unlock()
	c.forgetAgain()
	events.Send(c.svc.hub.Emit, api.ChatTurnEvent, api.ChatTurn{SessionID: c.id, Running: true})
	events.Send(c.svc.hub.Emit, api.ChatSuggestionEvent, api.ChatSuggestion{SessionID: c.id})
	c.svc.term.ReportChatState(c.id, stateBusy, "", "")
	return nil
}

// markStart reads the checkout the turn begins on. It runs before the message
// goes out, or the agent's first edit could land in the reading.
func (c *chatSession) markStart() {
	before := c.readLines()
	c.mu.Lock()
	c.before = before
	c.mu.Unlock()
	c.files.start(before)
}

// endTurn closes the turn in flight, answering no to whatever it still asks.
// A turn ends once: the provider's end and a process's death can both report it.
func (c *chatSession) endTurn(reason string) {
	c.mu.Lock()
	if !c.running {
		c.mu.Unlock()
		return
	}
	before, from, first := c.before, c.from, c.first
	c.mu.Unlock()
	said := c.conv.lastSaid(from)
	edits := c.conv.editsFrom(first)
	// Read while the turn still counts as running: a message sent once it
	// does not would open the next turn under this one's end event.
	changes := turnChanges(before, c.readLines())
	c.reportMu.Lock()
	defer c.reportMu.Unlock()
	c.mu.Lock()
	if !c.running {
		c.mu.Unlock()
		return
	}
	c.running = false
	took := time.Since(c.since).Milliseconds()
	followed := len(c.next) > 0
	stopping, cut := c.stopping, c.ending && !c.stopping
	if reason == stopError && !stopping {
		c.fault = c.why
		c.fault.Failed = true
	}
	c.fault.Cut = cut
	c.said, c.edits = said, edits
	c.mu.Unlock()
	c.svc.term.ReportChatAnswer(c.id, said)
	c.offerAfter(reason, followed)
	c.titleAfter(reason)
	c.dismissPermissions()
	c.conv.stopCalls()
	c.conv.compactClose(compactState(reason))
	if reason == stopError && !stopping && !cut && !followed {
		c.offerAgain()
	}
	c.conv.flush()
	end := api.ChatTurn{SessionID: c.id, StopReason: reason, DurationMs: took, Changes: changes}
	if reason == stopCancelled && stopping && !followed {
		if it, ok := c.conv.withdraw(); ok {
			end.Withdrawn = &it
		}
	}
	if cut {
		c.svc.term.ReportChatCut(c.id)
	} else {
		c.svc.term.ReportChatState(c.id, stateDone, "", "")
	}
	events.Send(c.svc.hub.Emit, api.ChatTurnEvent, end)
	c.mu.Lock()
	var next *pending
	if len(c.next) > 0 {
		next = &c.next[0]
		c.next = c.next[1:]
	}
	c.mu.Unlock()
	if next != nil {
		go c.sendNext(*next)
	}
}

// send hands m to the agent in the turn just begun.
func (c *chatSession) send(m message) error {
	c.unsuggested(isEnvelope(m.text))
	c.markStart()
	c.compactTyped(m.text)
	if err := c.drv.prompt(m); err != nil {
		// the window puts the message back in its box: it is not offered twice
		c.forgetAgain()
		c.failure(err.Error())
		c.endTurn(stopError)
		return err
	}
	return nil
}

// sendNext opens the turn for a message already shown, which waited for the
// last turn to end. A turn that began first, the person's own message or one the
// agent woke up for, has it wait again, ahead of the rest.
func (c *chatSession) sendNext(p pending) {
	for c.beginTurn() != nil {
		if c.holdFirst(p) {
			return
		}
	}
	if p.began != nil {
		close(p.began)
	}
	if err := c.send(p.msg); err != nil {
		slog.Warn("chat: send the next message", "session", c.id, "err", err)
	}
}

// holdForNext keeps m for the turn after the one running, and reports
// false when none runs.
func (c *chatSession) holdForNext(m message) bool {
	return c.hold(pending{msg: m})
}

// queued is whether a message waits for the turn running to end.
func (c *chatSession) queued() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.next) > 0
}

// disown leaves what the agent said so far out of the turn's final message: it
// answered something else.
func (c *chatSession) disown() {
	from := len(c.conv.snapshot())
	c.mu.Lock()
	c.from = from
	c.mu.Unlock()
}

// holdFirst is hold ahead of the messages already waiting.
func (c *chatSession) holdFirst(p pending) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running {
		c.next = slices.Insert(c.next, 0, p)
	}
	return c.running
}

// hold queues p behind the turn running, and reports false when none runs.
func (c *chatSession) hold(p pending) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running {
		c.next = append(c.next, p)
	}
	return c.running
}

// dismissPermissions answers no to every question still waiting, which a
// cancel does first: ACP has the agent wait on the answer before it stops.
func (c *chatSession) dismissPermissions() {
	c.declineQuestions()
	c.mu.Lock()
	perms := c.perms
	c.perms = map[string]permission{}
	c.mu.Unlock()
	for id, p := range perms {
		p.dismiss()
		c.conv.update(id, api.ItemPermission, true, func(it *api.ChatItem) {
			if it.Permission != nil {
				it.Permission.Tool.State = api.ToolFailed
			}
		})
	}
}

// turnRunning reports whether a turn is in flight.
func (c *chatSession) turnRunning() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running
}

// toolStarted tells the card which tool the agent is running.
func (c *chatSession) toolStarted(name, detail string) {
	c.reportMu.Lock()
	defer c.reportMu.Unlock()
	if c.turnRunning() {
		if c.afterToolCheck != nil {
			c.afterToolCheck()
		}
		c.svc.term.ReportChatState(c.id, stateBusy, name, detail)
	}
}

// ask shows the agent's question as a permission item and waits for the
// person, unless the checkout answers every question yes.
func (c *chatSession) ask(itemID string, tool api.ChatToolCall, p permission) {
	if c.proc.Birth.AutoApprove {
		if opt, ok := allowOption(p.options); ok {
			if err := p.reply(opt); err != nil {
				slog.Warn("chat: auto-approve", "session", c.id, "err", err)
			}
			return
		}
	}
	c.mu.Lock()
	c.perms[itemID] = p
	c.mu.Unlock()
	c.conv.put(api.ChatItem{ID: itemID, Kind: api.ItemPermission, Permission: &api.ChatPermission{Tool: tool, Options: p.options, DefaultNo: p.defaultNo}}, true)
	c.svc.term.ReportChatState(c.id, stateWaiting, tool.Name, tool.Title)
}

// allowOption is the option that lets the tool run this once.
func allowOption(options []api.ChatPermitOption) (api.ChatPermitOption, bool) {
	for _, kind := range []string{api.PermitAllowOnce, api.PermitAllowAlways} {
		for _, o := range options {
			if o.Kind == kind {
				return o, true
			}
		}
	}
	return api.ChatPermitOption{}, false
}

// answer replies to permission item itemID with option optionID.
func (c *chatSession) answer(itemID, optionID string) error {
	c.mu.Lock()
	p, ok := c.perms[itemID]
	if ok {
		delete(c.perms, itemID)
	}
	c.mu.Unlock()
	if !ok {
		return fmt.Errorf("permission %q is not waiting for an answer", itemID)
	}
	var chosen api.ChatPermitOption
	for _, o := range p.options {
		if o.ID == optionID {
			chosen = o
		}
	}
	if chosen.ID == "" {
		c.mu.Lock()
		c.perms[itemID] = p
		c.mu.Unlock()
		return fmt.Errorf("permission %q has no option %q", itemID, optionID)
	}
	// Before the answer, as in reply (question.go).
	c.svc.term.ReportChatState(c.id, stateBusy, "", "")
	if err := p.reply(chosen); err != nil {
		return err
	}
	c.conv.update(itemID, api.ItemPermission, true, func(it *api.ChatItem) { it.Permission.Chosen = chosen.ID })
	return nil
}

// bind records the conversation the provider runs, which the terminal resumes
// after a switch back. expected is the one lich asked to reopen: a provider
// that opened another one instead lost the conversation, and says so here.
func (c *chatSession) bind(providerID, expected string) {
	if providerID == "" {
		return
	}
	c.mu.Lock()
	same := c.bound == providerID
	c.bound = providerID
	c.mu.Unlock()
	if same {
		return
	}
	if expected != "" && providerID != expected {
		c.conv.notice(api.NoticeNotResumed, "The conversation did not come back: ", fmt.Sprintf("the agent opened %s instead of %s.", providerID, expected))
	}
	if err := c.svc.term.BindConversation(c.id, providerID); err != nil {
		slog.Warn("chat: record conversation", "session", c.id, "err", err)
	}
}

// stop ends the process and waits for the chat to close.
func (c *chatSession) stop() {
	c.mu.Lock()
	c.ending = true
	c.mu.Unlock()
	c.proc.Close()
	<-c.exited
}
