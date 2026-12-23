package relay

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Took answers off what reads recorded; a session it recorded nothing for is
// one lich cannot tell about.
func (f *fakeTerminal) Took(id, mark string) (took, known bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	text, known := f.reads[id]
	return strings.Contains(text, mark), known
}

// queueWorker is session s2 with a queue of its own, reporting the states a
// provider reports: busy when a turn starts, done when it ends.
type queueWorker struct {
	t    *testing.T
	term *fakeTerminal
	svc  *Service
	chat bool
}

// queueSurfaces are the two places lich can tell which message a turn
// carries: the chat's own queue, and a terminal whose conversation lich reads.
var queueSurfaces = map[string]bool{"chat": true, "terminal": false}

func newQueueWorker(t *testing.T, chat bool) *queueWorker {
	t.Helper()
	term := newFakeTerminal("s1", "s2")
	if chat {
		term = newFakeTerminal("s1")
		term.openChat("s2", queued, queued, queued, queued, queued, queued)
		term.takes["s2"].turns = true
	} else {
		term.reads = map[string]string{"s2": ""}
	}
	term.say("s2", "an older answer")
	svc := newRelay(workspace(), term, nil)
	svc.SetPlugins(fakePlugins{installed: true})
	svc.finalSettle = 0
	return &queueWorker{t: t, term: term, svc: svc, chat: chat}
}

// send hands s2 a task and returns its ticket.
func (w *queueWorker) send(prompt string) string {
	w.t.Helper()
	res, err := w.svc.HandSubagent(context.Background(), SendOptions{From: "s1", Target: "docs", Prompt: prompt})
	if err != nil {
		w.t.Fatal(err)
	}
	return res.Ticket
}

// read has the agent take ticket's message into the turn running.
func (w *queueWorker) read(ticket string) {
	w.term.mu.Lock()
	defer w.term.mu.Unlock()
	if !w.chat {
		w.term.reads["s2"] += `<lich-notification ticket="` + ticket + `">`
		return
	}
	chat := w.term.takes["s2"]
	for i, p := range chat.prompts {
		if strings.Contains(p, `ticket="`+ticket+`"`) {
			close(chat.began[i])
		}
	}
}

// begin starts a turn, carrying the messages of tickets.
func (w *queueWorker) begin(tickets ...string) {
	w.svc.Observe("s2", stateBusy)
	for _, id := range tickets {
		w.read(id)
	}
}

// end ends the turn running with said as its final message.
func (w *queueWorker) end(said string) {
	w.term.say("s2", said)
	w.svc.Observe("s2", stateDone)
}

func (w *queueWorker) turn(said string, tickets ...string) {
	w.begin(tickets...)
	w.end(said)
}

// wantOpen fails unless ticket stays open, past the time an answer takes.
func (w *queueWorker) wantOpen(ticket string) {
	w.t.Helper()
	time.Sleep(20 * time.Millisecond)
	if !w.svc.ErrandOpen(ticket) {
		w.t.Fatalf("ticket closed by a turn that was not its own: %+v", w.result(ticket))
	}
}

func (w *queueWorker) result(ticket string) Result {
	w.t.Helper()
	got, err := w.svc.Wait(context.Background(), WaitOptions{Ticket: ticket, WaitSeconds: 2})
	if err != nil {
		w.t.Fatalf("Wait: %v", err)
	}
	return got
}

func (w *queueWorker) wantAnswer(ticket, answer string) {
	w.t.Helper()
	if got := w.result(ticket); got.Status != StatusAnswered || got.Answer != answer {
		w.t.Fatalf("result = %+v, want answered with %q", got, answer)
	}
}

func eachQueueSurface(t *testing.T, test func(t *testing.T, w *queueWorker)) {
	for name, chat := range queueSurfaces {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test(t, newQueueWorker(t, chat))
		})
	}
}

// What the person typed at a busy session runs before a task queued behind
// it, and its end is not the task's.
func TestAPersonsQueuedTurnDoesNotEndTheTaskBehindIt(t *testing.T) {
	t.Parallel()
	eachQueueSurface(t, func(t *testing.T, w *queueWorker) {
		w.begin()
		task := w.send("write the docs")
		w.end("the turn already running")
		w.turn("what the person asked")
		w.wantOpen(task)
		w.turn("the docs are written", task)
		w.wantAnswer(task, "the docs are written")
	})
}

// Several tasks queued at one busy session are each answered by their own turn.
func TestEachQueuedTaskIsAnsweredByItsOwnTurn(t *testing.T) {
	t.Parallel()
	eachQueueSurface(t, func(t *testing.T, w *queueWorker) {
		w.begin()
		first, second, third := w.send("first"), w.send("second"), w.send("third")
		w.end("the turn already running")
		w.turn("first done", first)
		w.wantAnswer(first, "first done")
		w.wantOpen(second)
		w.turn("second done", second)
		w.wantAnswer(second, "second done")
		w.wantOpen(third)
		w.turn("third done", third)
		w.wantAnswer(third, "third done")
	})
}

// Two tasks handed over before the session's first busy report are two turns
// as well.
func TestTasksHandedOverBackToBackAreTwoTurns(t *testing.T) {
	t.Parallel()
	eachQueueSurface(t, func(t *testing.T, w *queueWorker) {
		first, second := w.send("first"), w.send("second")
		w.turn("first done", first)
		w.wantAnswer(first, "first done")
		w.wantOpen(second)
		w.turn("second done", second)
		w.wantAnswer(second, "second done")
	})
}

// A task that expired while queued still runs, and its report is not the next
// task's: every report after it came back one ticket ahead (2026-12-12).
func TestAnExpiredTasksReportDoesNotAnswerTheNextOne(t *testing.T) {
	t.Parallel()
	eachQueueSurface(t, func(t *testing.T, w *queueWorker) {
		w.begin()
		expired, second := w.send("first"), w.send("second")
		w.end("the turn already running")
		w.begin(expired)
		w.svc.mu.Lock()
		delete(w.svc.tickets, expired)
		w.svc.mu.Unlock()
		third := w.send("third")
		w.end("the expired task's report")
		w.wantOpen(second)
		w.turn("second done", second)
		w.wantAnswer(second, "second done")
		w.wantOpen(third)
		w.turn("third done", third)
		w.wantAnswer(third, "third done")
	})
}

// A task whose turn ended on background work stays open while the next one
// runs. That one's end answers it alone, and the worker is asked for the first,
// whose work may have ended inside that turn (2026-12-18).
func TestATaskWaitingOnBackgroundWorkIsNotFailedByTheNextOne(t *testing.T) {
	t.Parallel()
	eachQueueSurface(t, func(t *testing.T, w *queueWorker) {
		first := w.send("open the PR")
		w.begin(first)
		second := w.send("one more thing")
		w.term.runInBackground("s2", true)
		w.end("PR open, watching CI")
		w.wantOpen(first)
		w.begin(second)
		w.term.runInBackground("s2", false)
		w.end("one more thing done")
		w.wantAnswer(second, "one more thing done")
		w.wantOpen(first)
		w.wantAsked(first)
		w.turn("CI is green")
		w.wantAnswer(first, "CI is green")
	})
}

// A provider that takes a queued message into the turn running (Claude Code at
// a tool's end) ends no other turn for it: the turn it
// was read in is the one that answers.
func TestATaskReadInsideTheTurnRunningIsAnsweredByItsEnd(t *testing.T) {
	t.Parallel()
	w := newQueueWorker(t, false)
	w.begin()
	task := w.send("write the docs")
	w.read(task)
	w.end("both done")
	w.wantAnswer(task, "both done")
}

// Two tasks taken into one turn cannot be told apart by its end: neither is
// answered on a guess, neither is left open, and the worker is asked.
func TestTasksJoinedInOneTurnAreBothAskedFor(t *testing.T) {
	t.Parallel()
	w := newQueueWorker(t, false)
	w.begin()
	first, second := w.send("first"), w.send("second")
	w.end("the turn already running")
	w.turn("both done", first, second)
	for _, id := range []string{first, second} {
		if got := w.result(id); got.Status != StatusUnanswered {
			t.Errorf("result = %+v, want unanswered", got)
		}
	}
	if !awaitWritten(w.term, "s2", `topic="unanswered"`) {
		t.Error("the worker was never asked to name the ticket")
	}
}

// The words read back at a queued task's end are compared with those on record
// when its turn began: the turn before it wrote some after the task went in.
func TestALateTranscriptDoesNotAnswerWithTheTurnBefore(t *testing.T) {
	t.Parallel()
	w := newQueueWorker(t, false)
	w.svc.finalSettle = 2 * time.Second
	w.begin()
	task := w.send("write the docs")
	w.end("the turn already running")
	w.begin(task)
	w.svc.Observe("s2", stateDone)
	w.wantOpen(task)
	w.term.say("s2", "the docs are written")
	w.wantAnswer(task, "the docs are written")
}

// Where lich cannot tell what the agent read, a queued task is its next turn's.
func TestAQueuedTaskAtATerminalLichCannotReadIsTheNextTurns(t *testing.T) {
	t.Parallel()
	w := newQueueWorker(t, false)
	w.term.reads = nil
	w.begin()
	task := w.send("write the docs")
	w.end("the turn already running")
	w.wantOpen(task)
	w.turn("the docs are written")
	w.wantAnswer(task, "the docs are written")
}

// wantAsked fails unless the worker was asked for the task it left open.
func (w *queueWorker) wantAsked(ticket string) {
	w.t.Helper()
	asked := func() bool {
		return strings.Contains(w.term.written("s2")+strings.Join(w.term.promptsTo("s2"), ""), "lich reply "+ticket)
	}
	for deadline := time.Now().Add(2 * time.Second); !asked(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			w.t.Fatal("the worker was never asked for the task it left open")
		}
	}
}

// A task joined into the turn another one started does not take that turn from
// it: the first is answered by the turn's end, the second asked for.
func TestATaskJoinedIntoAnothersTurnLeavesItItsAnswer(t *testing.T) {
	t.Parallel()
	w := newQueueWorker(t, false)
	first := w.send("first")
	w.begin(first)
	second := w.send("second")
	w.read(second)
	w.end("both done")
	w.wantAnswer(first, "both done")
	w.wantOpen(second)
	w.wantAsked(second)
	w.turn("second done")
	w.wantAnswer(second, "second done")
}

// Stopped, a task's turn answers nothing and has still read it: the end of the
// next task's turn is that one's alone.
func TestAStoppedTaskIsNotFailedWithTheNextOne(t *testing.T) {
	t.Parallel()
	eachQueueSurface(t, func(t *testing.T, w *queueWorker) {
		first := w.send("first")
		w.begin(first)
		second := w.send("second")
		w.svc.Observe("s2", stateInterrupted)
		w.wantOpen(first)
		w.turn("second done", second)
		w.wantAnswer(second, "second done")
		w.wantOpen(first)
		w.wantAsked(first)
	})
}

// A task may go in while the session still reads as idle, behind a message the
// person has just sent: that turn never read it, and does not end it.
func TestATaskSentToASessionReadAsIdleWaitsForItsTurn(t *testing.T) {
	t.Parallel()
	eachQueueSurface(t, func(t *testing.T, w *queueWorker) {
		task := w.send("write the docs")
		w.turn("what the person asked")
		w.wantOpen(task)
		w.turn("the docs are written", task)
		w.wantAnswer(task, "the docs are written")
	})
}
