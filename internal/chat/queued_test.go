//go:build !windows

package chat

import (
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/relay"
)

// relayRig is a session S drawn as a chat, busy with a turn of the person's, and
// a relay to it (relayTo).
func relayRig(t *testing.T, kind string) (*rig, func(task string) string, func(ticket, answer string)) {
	t.Helper()
	r := newRig(t, kind)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView(chat): %v", err)
	}
	_, send, want := relayTo(t, r, kind)
	r.prompt("slow")
	r.mustItem(api.ItemAgent, "counting")
	return r, send, want
}

// relayTo is a relay with an asker to send r's session tasks from.
func relayTo(t *testing.T, r *rig, kind string) (*relay.Service, func(task string) string, func(ticket, answer string)) {
	t.Helper()
	if _, err := r.db.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Asker", Kind: kind, NextSeq: 3}); err != nil {
		t.Fatal(err)
	}
	rl := relay.New(r.db, r.term, nil)
	r.term.SetSessionState(rl.Observe)
	send := func(task string) string {
		t.Helper()
		res, err := rl.HandSubagent(t.Context(), relay.SendOptions{From: "s2", Target: "s1", Prompt: fakeTask + task})
		if err != nil {
			t.Fatalf("send %s: %v", task, err)
		}
		return res.Ticket
	}
	want := func(ticket, answer string) {
		t.Helper()
		got, err := rl.Wait(t.Context(), relay.WaitOptions{Ticket: ticket, WaitSeconds: 10})
		if err != nil || got.Status != relay.StatusAnswered || got.Answer != answer {
			t.Errorf("result = %+v, %v, want answered with %q", got, err, answer)
		}
	}
	return rl, send, want
}

// Every provider with a chat: tasks queued behind a turn are each answered by
// the turn that carried them, with its own words, and by no other.
func TestQueuedTasksAreAnsweredByTheirOwnTurns(t *testing.T) {
	for _, kind := range Kinds {
		t.Run(kind, func(t *testing.T) {
			r, send, want := relayRig(t, kind)
			first, second, third := send("first"), send("second"), send("third")
			r.cancel()
			want(first, "did first")
			want(second, "did second")
			want(third, "did third")
		})
	}
}

// What the person sends as the turn ends may begin before the task that waited
// for it: the task goes after it, never lost.
func TestATaskWaitsOutATurnThatBeganFirst(t *testing.T) {
	r, send, want := relayRig(t, Kinds[0])
	first, second := send("first"), send("second")
	c := r.svc.running("s1")
	c.mu.Lock()
	next := c.next[0]
	c.next = c.next[1:]
	c.mu.Unlock()
	c.sendNext(next)
	r.cancel()
	want(first, "did first")
	want(second, "did second")
}

// The last answer is the ended turn's own, whatever came in meanwhile: a task
// queued during it, or the next turn's first words.
func TestLastAnswerIsNotMovedByAQueuedMessage(t *testing.T) {
	r, send, want := relayRig(t, Kinds[0])
	task := send("the task")
	r.cancel()
	r.turnEnd(0)
	want(task, "did the task")
	c := r.svc.running("s1")
	if err := c.beginTurn(); err != nil {
		t.Fatal(err)
	}
	c.conv.userMessage("next", nil)
	c.conv.put(api.ChatItem{ID: "next-words", Kind: api.ItemAgent, Text: "starting the next one"}, true)
	if got := r.svc.LastAnswer("s1"); got != "did the task" {
		t.Errorf("LastAnswer = %q, want the turn that ended", got)
	}
	c.endTurn(stopEndTurn)
	if got := r.svc.LastAnswer("s1"); got != "starting the next one" {
		t.Errorf("LastAnswer = %q, want the turn that ended", got)
	}
}

// A message steered in after the turn's last tool is Claude Code's own next
// turn, ahead of the tasks lich queued: its words answer none of them. With a
// Claude Code that does not say which message it answered, a task may come back
// unanswered, never with another turn's words.
func TestALeftoverSteerDoesNotAnswerAQueuedTask(t *testing.T) {
	for name, lists := range map[string]bool{"lists ids": true, "lists none": false} {
		t.Run(name, func(t *testing.T) {
			if !lists {
				t.Setenv(fakeNoIDsEnv, "1")
			}
			r := newChat(t, providers.Claude)
			rl, send, want := relayTo(t, r, providers.Claude)
			r.prompt("nap")
			r.mustItem(api.ItemAgent, "napping")
			first, second := send("first"), send("second")
			// it runs until the first task is written behind it
			r.steer("nap")
			if lists {
				want(first, "did first")
				want(second, "did second")
				return
			}
			for ticket, own := range map[string]string{first: "did first", second: "did second"} {
				got, err := rl.Wait(t.Context(), relay.WaitOptions{Ticket: ticket, WaitSeconds: 10})
				if err != nil || (got.Status != relay.StatusUnanswered && got.Answer != own) {
					t.Errorf("result = %+v, %v, want unanswered or %q", got, err, own)
				}
			}
		})
	}
}

// The turn a background task's end starts may come after lich began a task's:
// it runs first, and its words are not the task's.
func TestAWakeTurnDoesNotAnswerATaskThatRacedIt(t *testing.T) {
	r := newChat(t, providers.Claude)
	_, send, want := relayTo(t, r, providers.Claude)
	r.prompt("wake-late")
	r.turnEnd(0)
	r.shells("the gate shell", func(s []api.ChatShell) bool { return len(s) == 1 })
	if _, err := r.svc.StopShell(t.Context(), api.ChatShellOptions{ID: "s1", Shell: "bgate"}); err != nil {
		t.Fatalf("StopShell: %v", err)
	}
	want(send("first"), "did first")
}

// The same with the task's turn open before lich hears the work ended, the work
// ending with Claude Code idle or inside the turn before: that turn is still not
// the task's. A Claude Code that names neither the messages nor the origin of a
// turn leaves the task unanswered at worst.
func TestAWakeTurnDoesNotAnswerATaskAlreadyOpen(t *testing.T) {
	for _, tc := range []struct {
		name, order string
		names       bool
	}{
		{"idle", wakeBehind, true},
		{"inside the turn before", wakeMidTurn, true},
		{"idle, names nothing", wakeBehind, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.names {
				t.Setenv(fakeNoIDsEnv, "1")
			}
			r := newChat(t, providers.Claude)
			rl, send, want := relayTo(t, r, providers.Claude)
			r.prompt(tc.order)
			r.turnEnd(0)
			r.shells("the gate shell", func(s []api.ChatShell) bool { return len(s) == 1 })
			if _, err := r.svc.StopShell(t.Context(), api.ChatShellOptions{ID: "s1", Shell: "bgate"}); err != nil {
				t.Fatalf("StopShell: %v", err)
			}
			if tc.order == wakeMidTurn {
				r.prompt("between")
				r.turnEnd(1)
			}
			ticket := send("first")
			if tc.names {
				want(ticket, "did first")
				return
			}
			got, err := rl.Wait(t.Context(), relay.WaitOptions{Ticket: ticket, WaitSeconds: 10})
			if err != nil || (got.Status != relay.StatusUnanswered && got.Answer != "did first") {
				t.Errorf("result = %+v, %v, want unanswered or its own words", got, err)
			}
		})
	}
}

// A turn Claude Code started before lich sent the message of the turn just
// opened does not end it, though the turn before was Claude Code's own.
func TestAWakeTurnDoesNotEndATurnNotSentYet(t *testing.T) {
	r := newChat(t, providers.Claude)
	r.prompt("wake")
	r.turnEnd(0)
	r.shells("the gate shell", func(s []api.ChatShell) bool { return len(s) == 1 })
	if _, err := r.svc.StopShell(t.Context(), api.ChatShellOptions{ID: "s1", Shell: "bgate"}); err != nil {
		t.Fatalf("StopShell: %v", err)
	}
	r.turnEnd(1)
	c := r.svc.running("s1")
	if err := c.beginTurn(); err != nil {
		t.Fatal(err)
	}
	c.drv.handle([]byte(`{"type":"result","subtype":"success","result":"Gate green.","origin":{"kind":"task-notification"}}`))
	if !c.turnRunning() {
		t.Error("another turn's result ended the turn before its message went out")
	}
}

// A Stop that lands on a leftover steer's turn still stops the turn the chat
// has open behind it.
func TestAStopDuringALeftoverSteerStopsTheChatsTurn(t *testing.T) {
	r := newChat(t, providers.Claude)
	r.prompt("nap")
	r.mustItem(api.ItemAgent, "napping")
	if _, err := r.svc.Take("s1", "slow", nil); err != nil {
		t.Fatal(err)
	}
	r.steer("slow-steer")
	r.mustItem(api.ItemAgent, "steered")
	r.cancel()
	r.mustItem(api.ItemAgent, "counting")
	if got := r.turnEnd(1); got.StopReason != stopCancelled {
		t.Errorf("turn ended %q, want %q", got.StopReason, stopCancelled)
	}
}
