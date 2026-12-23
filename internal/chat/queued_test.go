//go:build !windows

package chat

import (
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/relay"
)

// relayRig is r's session S drawn as a chat, busy with a turn of the person's,
// and a relay with an asker to send it tasks from.
func relayRig(t *testing.T, kind string) (*rig, func(task string) string, func(ticket, answer string)) {
	t.Helper()
	r := newRig(t, kind)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView(chat): %v", err)
	}
	if _, err := r.db.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Asker", Kind: kind, NextSeq: 3}); err != nil {
		t.Fatal(err)
	}
	rl := relay.New(r.db, r.term, nil)
	r.term.SetSessionState(rl.Observe)
	r.prompt("slow")
	r.mustItem(api.ItemAgent, "counting")
	send := func(task string) string {
		t.Helper()
		res, err := rl.HandSubagent(t.Context(), relay.SendOptions{From: "s2", Target: "S", Prompt: fakeTask + task})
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
	return r, send, want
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
