package bots

import (
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func channelRig(t *testing.T, first string) (*rig, api.Channel) {
	t.Helper()
	r := newRig(t, "ada", "linus", "grace")
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "#launch", First: first, Members: []string{"ada", "linus", "grace"}})
	if err != nil {
		t.Fatal(err)
	}
	return r, c
}

func (r *rig) wokeWith(t *testing.T, id, want string) {
	t.Helper()
	eventually(t, id+" woken with "+want, func() bool {
		sent := r.f.sent(id)
		return len(sent) > 0 && strings.Contains(sent[len(sent)-1], want)
	})
}

func (r *rig) thread(t *testing.T, c api.Channel) []api.ChannelMessage {
	t.Helper()
	msgs, err := r.Messages(t.Context(), api.ChannelMessagesOptions{ID: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	return msgs
}

// Only who a message names is woken: the person's unaddressed message goes to
// First, a mention to the member named, never to the rest.
func TestChannelWakesOnlyWhoIsNamed(t *testing.T) {
	r, c := channelRig(t, "ada")
	if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Text: "the login test fails on Safari"}); err != nil {
		t.Fatal(err)
	}
	r.wokeWith(t, "ada", "Safari")
	if len(r.f.sent("linus")) != 0 || len(r.f.sent("grace")) != 0 {
		t.Fatal("a member nobody named was woken")
	}
	r.turn("ada", "", stateDone)
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: "linus", Channel: "launch", Text: "fixed in session.ts, @grace can you review?"}); err != nil {
		t.Fatal(err)
	}
	r.wokeWith(t, "grace", "can you review")
	if len(r.f.sent("ada")) != 1 {
		t.Fatalf("ada woken again: %q", r.f.sent("ada"))
	}
}

func TestHandoffWakesTheMemberWithTheTask(t *testing.T) {
	r, c := channelRig(t, "")
	if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: "ada", Channel: "#launch", To: "@linus", Task: "fix the Safari login"}); err != nil {
		t.Fatal(err)
	}
	r.wokeWith(t, "linus", `topic="channel-task"`)
	th := r.thread(t, c)
	if len(th) != 1 || th[0].Kind != api.MessageHandoff || th[0].To != "linus" || th[0].AuthorLabel != "ada" {
		t.Fatalf("thread = %+v, want the handoff line", th)
	}
	if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: "ada", Channel: "launch", To: "nobody", Task: "x"}); err == nil {
		t.Fatal("handed a task to a non-member")
	}
}

// An agent that cannot reach lich's tools still answers: its final message is
// posted for it, and one that posted itself is not posted twice.
func TestFinalMessagePostedWhenTheMemberPostedNothing(t *testing.T) {
	r, c := channelRig(t, "ada")
	if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Text: "status?"}); err != nil {
		t.Fatal(err)
	}
	r.wokeWith(t, "ada", "status?")
	r.turn("ada", "All green, @linus please tag it.", stateDone)
	th := r.thread(t, c)
	if len(th) != 2 || th[1].Author != "ada" {
		t.Fatalf("thread = %+v, want ada's final message posted", th)
	}
	r.wokeWith(t, "linus", "please tag it")
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: "linus", Channel: "launch", Text: "tagged"}); err != nil {
		t.Fatal(err)
	}
	r.turn("linus", "tagged", stateDone)
	if th := r.thread(t, c); len(th) != 3 {
		t.Fatalf("thread = %+v, want linus's own post only", th)
	}
}

func TestChannelHoldsTheThirdWorker(t *testing.T) {
	r, c := channelRig(t, "")
	if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Text: "@ada @linus @grace go"}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "two woken", func() bool {
		return len(r.f.sent("ada"))+len(r.f.sent("linus"))+len(r.f.sent("grace")) == channelParallel
	})
	held := "grace"
	for _, id := range []string{"ada", "linus", "grace"} {
		if len(r.f.sent(id)) == 0 {
			held = id
		}
	}
	for _, id := range []string{"ada", "linus", "grace"} {
		if id != held && len(r.f.sent(id)) > 0 {
			if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: id, Channel: "launch", Text: "done"}); err != nil {
				t.Fatal(err)
			}
			r.turn(id, "done", stateDone)
			break
		}
	}
	r.wokeWith(t, held, " go")
}

// Two agents mentioning each other forever stop at maxChainDepth and the
// thread says so.
func TestChainOfWakesStops(t *testing.T) {
	r, c := channelRig(t, "")
	if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Text: "@ada start"}); err != nil {
		t.Fatal(err)
	}
	pair := map[string]string{"ada": "linus", "linus": "ada"}
	woken := map[string]int{}
	who := "ada"
	// Each wake up to the limit is waited for; the one past it never comes.
	for range maxChainDepth {
		woken[who]++
		eventually(t, who+" woken", func() bool { return len(r.f.sent(who)) == woken[who] })
		r.turn(who, "@"+pair[who]+" your turn", stateDone)
		who = pair[who]
	}
	th := r.thread(t, c)
	if th[len(th)-1].Kind != api.MessagePaused {
		t.Fatalf("last line = %+v, want the chain stopped", th[len(th)-1])
	}
}

func TestChannelValidation(t *testing.T) {
	r, _ := channelRig(t, "")
	bad := []api.SaveChannelOptions{
		{ProjectID: "p1", Name: "two words", Members: []string{"ada"}},
		{ProjectID: "p1", Name: "x", First: "linus", Members: []string{"ada"}},
		{ProjectID: "p1", Name: "y", Members: []string{"ghost"}},
	}
	for _, o := range bad {
		if _, err := r.SaveChannel(t.Context(), o); err == nil {
			t.Errorf("saved %+v", o)
		}
	}
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: "outsider", Channel: "launch", Text: "hi"}); err == nil {
		t.Fatal("a non-member posted")
	}
}
