package relay

import (
	"context"
	"strings"
	"testing"
	"time"
)

// FinalMessage answers with what say recorded; a session never said into is
// one lich cannot read.
func (f *fakeTerminal) FinalMessage(id string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	text, ok := f.finals[id]
	return text, ok
}

// BackgroundWork answers with what background recorded.
func (f *fakeTerminal) BackgroundWork(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.background[id]
}

// runInBackground records whether id's agent has work running in the
// background as its turn ends.
func (f *fakeTerminal) runInBackground(id string, running bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.background == nil {
		f.background = map[string]bool{}
	}
	f.background[id] = running
}

// say records the final message of id's last turn.
func (f *fakeTerminal) say(id, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.finals == nil {
		f.finals = map[string]string{}
	}
	f.finals[id] = text
}

// sendAsync sends a task from s1 to docs (s2) and hands its result back on the
// channel once the call returns.
func sendAsync(svc *Service) <-chan Result {
	out := make(chan Result, 1)
	go func() {
		r, _ := svc.Send(context.Background(), SendOptions{From: "s1", Target: "docs", Prompt: "write the docs", WaitSeconds: 5})
		out <- r
	}()
	return out
}

func awaitResult(t *testing.T, results <-chan Result) Result {
	t.Helper()
	select {
	case r := <-results:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("the send never returned")
	}
	return Result{}
}

// A worker drawn as a chat answers its task by finishing its turn: the turn's
// final message is the answer, with nothing to call.
func TestAChatWorkerAnswersByItsLastMessage(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1")
	term.chats = map[string]bool{"s2": true}
	term.openChat("s2", acked)
	term.say("s2", "an older answer")
	svc := viaChat(term, nil)

	results := sendAsync(svc)
	if !awaitPrompts(term, "s2", 1) {
		t.Fatal("the chat was never handed the task")
	}
	if task := term.promptsTo("s2")[0]; !strings.Contains(task, `answer="last-message"`) || strings.Contains(task, "<summary>") {
		t.Errorf("task = %q, want it answered by the last message", task)
	}
	svc.Observe("s2", stateBusy)
	term.say("s2", "The docs are written; see docs/cli.md.")
	svc.Observe("s2", stateDone)

	if r := awaitResult(t, results); r.Status != StatusAnswered || r.Answer != "The docs are written; see docs/cli.md." {
		t.Errorf("result = %+v, want the turn's final message", r)
	}
}

// A worker in a terminal whose provider reports its turns and whose transcript
// lich reads answers at its done report.
func TestATerminalWorkerAnswersAtDone(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s2")
	term.say("s2", "")
	svc := newRelay(workspace(), term, nil)
	svc.SetPlugins(fakePlugins{installed: true})

	results := sendAsync(svc)
	if !awaitWritten(term, "s2", `answer="last-message"`) {
		t.Fatalf("typed at s2 = %q, want a task answered by the last message", term.written("s2"))
	}
	svc.Observe("s2", stateBusy)
	term.say("s2", "done: 3 files changed")
	svc.Observe("s2", stateDone)

	if r := awaitResult(t, results); r.Status != StatusAnswered || r.Answer != "done: 3 files changed" {
		t.Errorf("result = %+v, want the turn's final message", r)
	}
}

// A Crush worker whose plugin reports state ends its turn where lich hears it,
// so it answers by its last message like the rest (docs/hooks/session-state.md).
func TestACrushWorkerReportingStateAnswersByItsLastMessage(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s5")
	term.say("s5", "")
	svc := newRelay(workspace(), term, nil)
	svc.SetPlugins(fakePlugins{installed: true})

	go func() {
		_, _ = svc.Send(context.Background(), SendOptions{From: "s1", Target: "api", Project: "revu", Prompt: "fix it", WaitSeconds: 1})
	}()
	if !awaitWritten(term, "s5", `answer="last-message"`) {
		t.Fatalf("typed at s5 = %q, want a task answered by the last message", term.written("s5"))
	}
}

// Where lich cannot read the final message the task is answered by its ticket.
func TestAWorkerLichCannotReadIsAnsweredByItsTicket(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s2")
	svc := newRelay(workspace(), term, nil)
	svc.SetPlugins(fakePlugins{installed: true})

	sendAsync(svc)
	if !awaitWritten(term, "s2", `answer="reply"`) {
		t.Fatalf("typed at s2 = %q, want a task answered by its ticket", term.written("s2"))
	}
}

// The first answer wins: a reply_to_session before the turn ends is the
// answer, and the turn's end does not answer a second time.
func TestAReplyBeforeTheTurnEndsIsTheAnswer(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s2")
	term.say("s2", "")
	svc := newRelay(workspace(), term, nil)
	svc.SetPlugins(fakePlugins{installed: true})

	results := sendAsync(svc)
	ticket := waitForTicket(svc)
	awaitDelivered(t, svc, 1)
	svc.Observe("s2", stateBusy)
	if _, err := svc.Reply(context.Background(), ReplyOptions{From: "s2", Ticket: ticket, Answer: "replied by ticket"}); err != nil {
		t.Fatalf("Reply: %v", err)
	}
	term.say("s2", "the final message")
	svc.Observe("s2", stateDone)

	if r := awaitResult(t, results); r.Status != StatusAnswered || r.Answer != "replied by ticket" {
		t.Errorf("result = %+v, want the reply that came first", r)
	}
	time.Sleep(20 * time.Millisecond)
	if got, err := svc.Wait(context.Background(), WaitOptions{Ticket: ticket}); err == nil && got.Answer == "the final message" {
		t.Errorf("the turn's end answered a second time: %+v", got)
	}
}

// A turn that wrote nothing new stays unanswered, as it always has.
func TestABlankFinalTurnStaysUnanswered(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s2")
	term.say("s2", "the previous turn's words")
	svc := newRelay(workspace(), term, nil)
	svc.SetPlugins(fakePlugins{installed: true})
	svc.finalSettle = 0

	results := sendAsync(svc)
	awaitDelivered(t, svc, 1)
	svc.Observe("s2", stateBusy)
	svc.Observe("s2", stateDone)

	if r := awaitResult(t, results); r.Status != StatusUnanswered {
		t.Errorf("result = %+v, want unanswered", r)
	}
}

// A worker that delegated in turn does not answer "I handed it off": while an
// errand of its own is out, its turn's end answers nothing, and the turn its
// outcome starts is the one that answers.
func TestAWorkerWithAnErrandOutDoesNotAnswerEarly(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s2", "s3")
	term.say("s2", "")
	svc := newRelay(workspace(), term, nil)
	svc.SetPlugins(fakePlugins{installed: true})
	svc.nudgeDelay = time.Millisecond

	results := sendAsync(svc)
	awaitDelivered(t, svc, 1)
	svc.Observe("s2", stateBusy)
	plant(svc, "own", "s2", "s3", "api")
	term.say("s2", "I handed it to api.")
	svc.Observe("s2", stateDone)
	time.Sleep(20 * time.Millisecond)
	select {
	case r := <-results:
		t.Fatalf("answered while its own errand was out: %+v", r)
	default:
	}

	if _, err := svc.Reply(context.Background(), ReplyOptions{From: "s3", Ticket: "own", Answer: "api is done"}); err != nil {
		t.Fatalf("Reply own: %v", err)
	}
	if !awaitWritten(term, "s2", `kind="worker-finished"`) {
		t.Fatalf("the outcome never reached the worker: %q", term.written("s2"))
	}
	svc.Observe("s2", stateBusy)
	term.say("s2", "Done, api fixed it.")
	svc.Observe("s2", stateDone)
	if r := awaitResult(t, results); r.Status != StatusAnswered || r.Answer != "Done, api fixed it." {
		t.Errorf("result = %+v, want the answer of the turn the outcome started", r)
	}
}

// A worker that ends its turn with a command still running in the background
// has not answered: its words are the interim ones. The turn the command's end
// starts is the one that answers (the gate run in the background, observed).
func TestATurnEndingWithBackgroundWorkDoesNotAnswer(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s2")
	term.say("s2", "")
	svc := newRelay(workspace(), term, nil)
	svc.SetPlugins(fakePlugins{installed: true})

	results := sendAsync(svc)
	awaitDelivered(t, svc, 1)
	svc.Observe("s2", stateBusy)
	term.say("s2", "Gate running; waiting on the result.")
	term.runInBackground("s2", true)
	svc.Observe("s2", stateDone)
	time.Sleep(20 * time.Millisecond)
	select {
	case r := <-results:
		t.Fatalf("answered while its background work ran: %+v", r)
	default:
	}

	term.runInBackground("s2", false)
	svc.Observe("s2", stateBusy)
	term.say("s2", "Gate green; committed.")
	svc.Observe("s2", stateDone)
	if r := awaitResult(t, results); r.Status != StatusAnswered || r.Answer != "Gate green; committed." {
		t.Errorf("result = %+v, want the answer of the turn that left no background work", r)
	}
}

// An errand answered by its ticket is not ended unanswered by a turn that left
// background work running either: the worker is still on it.
func TestBackgroundWorkKeepsATicketErrandOpen(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s2")
	svc := newRelay(workspace(), term, nil)
	svc.SetPlugins(fakePlugins{installed: true})

	results := sendAsync(svc)
	ticket := waitForTicket(svc)
	awaitDelivered(t, svc, 1)
	svc.Observe("s2", stateBusy)
	term.runInBackground("s2", true)
	svc.Observe("s2", stateDone)
	time.Sleep(20 * time.Millisecond)
	select {
	case r := <-results:
		t.Fatalf("ended while its background work ran: %+v", r)
	default:
	}

	if _, err := svc.Reply(context.Background(), ReplyOptions{From: "s2", Ticket: ticket, Answer: "replied by ticket"}); err != nil {
		t.Fatalf("Reply: %v", err)
	}
	if r := awaitResult(t, results); r.Status != StatusAnswered || r.Answer != "replied by ticket" {
		t.Errorf("result = %+v, want the reply", r)
	}
}

// A reply by ticket while the background work runs is the answer, and the
// turn its end starts does not answer a second time.
func TestAReplyDuringBackgroundWorkIsTheAnswer(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s2")
	term.say("s2", "")
	svc := newRelay(workspace(), term, nil)
	svc.SetPlugins(fakePlugins{installed: true})

	results := sendAsync(svc)
	ticket := waitForTicket(svc)
	awaitDelivered(t, svc, 1)
	svc.Observe("s2", stateBusy)
	term.say("s2", "Gate running.")
	term.runInBackground("s2", true)
	svc.Observe("s2", stateDone)
	if _, err := svc.Reply(context.Background(), ReplyOptions{From: "s2", Ticket: ticket, Answer: "replied by ticket"}); err != nil {
		t.Fatalf("Reply: %v", err)
	}
	term.runInBackground("s2", false)
	svc.Observe("s2", stateBusy)
	term.say("s2", "Gate green.")
	svc.Observe("s2", stateDone)

	if r := awaitResult(t, results); r.Status != StatusAnswered || r.Answer != "replied by ticket" {
		t.Errorf("result = %+v, want the reply that came first", r)
	}
	time.Sleep(20 * time.Millisecond)
	if got, err := svc.Wait(context.Background(), WaitOptions{Ticket: ticket}); err == nil && got.Answer == "Gate green." {
		t.Errorf("the turn's end answered a second time: %+v", got)
	}
}

// A done that lands before the transcript holds the last words still answers
// with them once they are written.
func TestALateTranscriptStillAnswers(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s2")
	term.say("s2", "")
	svc := newRelay(workspace(), term, nil)
	svc.SetPlugins(fakePlugins{installed: true})

	results := sendAsync(svc)
	awaitDelivered(t, svc, 1)
	svc.Observe("s2", stateBusy)
	svc.Observe("s2", stateDone)
	time.Sleep(3 * finalPoll)
	term.say("s2", "written after the hook")

	if r := awaitResult(t, results); r.Status != StatusAnswered || r.Answer != "written after the hook" {
		t.Errorf("result = %+v, want the words written after the done", r)
	}
}

// HandSubagent opens the errand and comes back at once with its ticket, the
// task handed over or held for the worker's prompt; the outcome reaches the
// asker later, as a subagent's report does.
func TestHandSubagentWaitsForNothing(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s2")
	svc := newRelay(workspace(), term, nil)
	start := time.Now()
	res, err := svc.HandSubagent(context.Background(), SendOptions{From: "s1", Target: "docs", Prompt: "write the docs"})
	if err != nil || res.Ticket == "" || res.Status != StatusPending || time.Since(start) > time.Second {
		t.Fatalf("HandSubagent = %+v, %v after %s", res, err, time.Since(start))
	}
	svc.mu.Lock()
	tk := svc.tickets[res.Ticket]
	svc.mu.Unlock()
	if tk == nil || !tk.subagent {
		t.Fatalf("ticket %+v, want an open subagent errand", tk)
	}
	if _, err := svc.HandSubagent(context.Background(), SendOptions{Target: "docs", Prompt: "x"}); err == nil {
		t.Error("a subagent errand from no session was accepted")
	}
}

// ErrandOpen is true while an errand waits on its worker and false once it
// was answered.
func TestErrandOpenFollowsTheAnswer(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s2")
	svc := newRelay(workspace(), term, nil)
	res, err := svc.HandSubagent(context.Background(), SendOptions{From: "s1", Target: "docs", Prompt: "write the docs"})
	if err != nil || !svc.ErrandOpen(res.Ticket) {
		t.Fatalf("a fresh errand reads closed: %+v %v", res, err)
	}
	if _, err := svc.Reply(context.Background(), ReplyOptions{From: "s2", Ticket: res.Ticket, Answer: "done"}); err != nil {
		t.Fatal(err)
	}
	if svc.ErrandOpen(res.Ticket) {
		t.Error("an answered errand still reads open")
	}
}

// Owes holds while an errand at the session is open or lapsed and still
// answerable, and ends with its answer.
func TestOwesFollowsTheErrand(t *testing.T) {
	t.Parallel()
	term := newFakeTerminal("s1", "s2")
	svc := newRelay(workspace(), term, nil)
	res, err := svc.HandSubagent(context.Background(), SendOptions{From: "s1", Target: "docs", Prompt: "write the docs"})
	if err != nil {
		t.Fatal(err)
	}
	svc.mu.Lock()
	target := svc.tickets[res.Ticket].targetID
	svc.mu.Unlock()
	if !svc.Owes(target) || svc.Owes("s1") {
		t.Fatalf("Owes(%s) = %v, Owes(s1) = %v, want only the worker owing", target, svc.Owes(target), svc.Owes("s1"))
	}
	svc.mu.Lock()
	tk := svc.tickets[res.Ticket]
	delete(svc.tickets, res.Ticket)
	svc.lapseLocked(res.Ticket, tk, "done")
	svc.mu.Unlock()
	if !svc.Owes(target) {
		t.Fatal("a lapsed errand still answerable reads as owed by nobody")
	}
	if _, err := svc.Reply(context.Background(), ReplyOptions{From: target, Ticket: res.Ticket, Answer: "done"}); err != nil {
		t.Fatal(err)
	}
	if svc.Owes(target) {
		t.Error("an answered errand is still owed")
	}
}

// Awaits follows the sender's errand from its send until a notice names its
// outcome: a session stopped in between would never hear it, and one told
// already holds nothing up by leaving it uncollected.
func TestAwaitsFollowsTheSendersErrand(t *testing.T) {
	t.Parallel()
	svc := newRelay(workspace(), newFakeTerminal("s1", "s2"), nil)
	if svc.Awaits("s1") {
		t.Fatal("a session that sent nothing awaits an outcome")
	}
	res, err := svc.HandSubagent(context.Background(), SendOptions{From: "s1", Target: "docs", Prompt: "write the docs"})
	if err != nil {
		t.Fatal(err)
	}
	svc.mu.Lock()
	target := svc.tickets[res.Ticket].targetID
	svc.mu.Unlock()
	if !svc.Awaits("s1") || svc.Awaits(target) {
		t.Fatalf("Awaits(s1) = %v, Awaits(%s) = %v, want only the sender awaiting", svc.Awaits("s1"), target, svc.Awaits(target))
	}
	if _, err := svc.Reply(context.Background(), ReplyOptions{From: target, Ticket: res.Ticket, Answer: "done"}); err != nil {
		t.Fatal(err)
	}
	if !svc.Awaits("s1") {
		t.Fatal("an outcome waiting in the inbox reads as nothing awaited")
	}
	svc.flushNudge("s1")
	if svc.Awaits("s1") {
		t.Fatal("an outcome a notice already named still reads as awaited, though s1 may never collect it")
	}
}

// Working reads the hooks' report, not the prompt: a terminal fallen silent
// mid-turn takes a delivery (Deliverable) and is still working, until its
// turn's end is reported. A compaction mid-turn leaves it working.
func TestWorkingFollowsTheHooksNotThePrompt(t *testing.T) {
	t.Parallel()
	svc := newRelay(workspace(), newFakeTerminal("s1", "s2"), nil)
	if svc.Working("s2") {
		t.Fatal("a session that reported nothing reads as working")
	}
	for _, step := range []struct {
		state   string
		working bool
	}{
		{stateBusy, true},
		{stateCompacting, true},
		{stateWaiting, true},
		{stateBusy, true},
		{stateDone, false},
	} {
		svc.Observe("s2", step.state)
		if got := svc.Working("s2"); got != step.working {
			t.Fatalf("after %s, Working = %v, want %v", step.state, got, step.working)
		}
	}
	svc.Observe("s2", stateBusy)
	if free, err := svc.Deliverable("s2"); err != nil || !free || !svc.Working("s2") {
		t.Fatalf("a silent terminal mid-turn: Deliverable = %v, %v, Working = %v; want true, nil, true", free, err, svc.Working("s2"))
	}
}
