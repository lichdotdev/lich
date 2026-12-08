package bots

import (
	"os"
	"strings"
	"testing"
	"time"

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

// seat is the session member talks in c from, once it has one.
func (r *rig) seat(t *testing.T, c api.Channel, member string) string {
	t.Helper()
	seat := ""
	eventually(t, member+" seated", func() bool {
		got, err := r.channel(c.ID)
		if err != nil {
			return false
		}
		for _, m := range got.Members {
			if m.SessionID == member {
				seat = m.Seat
			}
		}
		return seat != ""
	})
	return seat
}

// wokeWith waits for member's seat in c to be handed want, and returns the seat.
func (r *rig) wokeWith(t *testing.T, c api.Channel, member, want string) string {
	t.Helper()
	seat := r.seat(t, c, member)
	eventually(t, member+" woken with "+want, func() bool {
		sent := r.f.sent(seat)
		return len(sent) > 0 && strings.Contains(sent[len(sent)-1], want)
	})
	return seat
}

func (r *rig) thread(t *testing.T, c api.Channel) []api.ChannelMessage {
	t.Helper()
	msgs, err := r.Messages(t.Context(), api.ChannelMessagesOptions{ID: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	return msgs
}

func (r *rig) post(t *testing.T, c api.Channel, text string) {
	t.Helper()
	if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Text: text}); err != nil {
		t.Fatal(err)
	}
}

// A wake goes to the member's seat for the channel, never to the member's own
// session, which stays the person's conversation; the seat is opened once,
// named after the member and the channel, and told where the files are.
func TestWakeGoesToTheMembersSeat(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "the login test fails on Safari")
	seat := r.wokeWith(t, c, "ada", "Safari")
	text := r.f.sent(seat)[0]
	for _, want := range []string{"INSTRUCTIONS.md", "MEMORY.md", "CHANNEL-launch.md", "the person: the login test fails"} {
		if !strings.Contains(text, want) {
			t.Errorf("wake lacks %q:\n%s", want, text)
		}
	}
	if len(r.f.sent("ada")) != 0 {
		t.Fatal("the member's own session was woken")
	}
	if label := r.db.SessionLabel(seat); label != "ada #launch" {
		t.Fatalf("seat label %q", label)
	}
	if _, err := os.Stat(r.channelFile("ada", "launch")); err != nil {
		t.Fatalf("channel memory not written: %v", err)
	}
	r.turn(seat, "", stateDone)
	r.post(t, c, "and on Firefox?")
	r.wokeWith(t, c, "ada", "Firefox")
	if opened := r.sp.list(func(sp *seats) []string { return sp.opened }); len(opened) != 1 {
		t.Fatalf("opened %v, want one seat reused", opened)
	}
}

// Only the person's message wakes by mention: an agent's post wakes nobody,
// even naming a member (OpenBot's rule), so two agents cannot talk forever.
func TestOnlyThePersonWakesByMention(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "status?")
	seat := r.wokeWith(t, c, "ada", "status?")
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: seat, Channel: "launch", Text: "fixed, @grace can you review?"}); err != nil {
		t.Fatal(err)
	}
	r.turn(seat, "", stateDone)
	r.post(t, c, "@linus tag it")
	r.wokeWith(t, c, "linus", "tag it")
	if opened := r.sp.list(func(sp *seats) []string { return sp.opened }); len(opened) != 2 {
		t.Fatalf("opened %v, want ada's and linus's seats only", opened)
	}
	th := r.thread(t, c)
	if th[1].Author != "ada" || th[1].AuthorLabel != "ada" {
		t.Fatalf("a seat's post = %+v, want it authored by its member", th[1])
	}
}

func TestHandoffWakesTheMemberWithTheTask(t *testing.T) {
	r, c := channelRig(t, "")
	if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: "ada", Channel: "#launch", To: "@linus", Task: "fix the Safari login"}); err != nil {
		t.Fatal(err)
	}
	r.wokeWith(t, c, "linus", `topic="channel-task"`)
	th := r.thread(t, c)
	if len(th) != 1 || th[0].Kind != api.MessageHandoff || th[0].To != "linus" || th[0].AuthorLabel != "ada" {
		t.Fatalf("thread = %+v, want the handoff line", th)
	}
	if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: "ada", Channel: "launch", To: "nobody", Task: "x"}); err == nil {
		t.Fatal("handed a task to a non-member")
	}
}

// A seat's turn leaves how long it worked and, when it posted nothing, its
// final message, both as its member's; neither wakes anyone.
func TestSeatTurnLeavesWorkedAndItsFinalMessage(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "status?")
	seat := r.wokeWith(t, c, "ada", "status?")
	r.Observe(seat, stateBusy)
	r.now = r.now.Add(3 * time.Minute)
	r.f.mu.Lock()
	r.f.final[seat] = "All green, @linus please tag it."
	r.f.mu.Unlock()
	r.Observe(seat, stateDone)
	th := r.thread(t, c)
	if len(th) != 3 || th[1].Kind != api.MessageWorked || th[1].Seconds != 180 || th[2].Author != "ada" {
		t.Fatalf("thread = %+v, want 3m worked, then ada's final message", th)
	}
	if list, _ := r.ChannelList(t.Context(), api.None{}); list[0].Unread != 1 {
		t.Fatalf("unread = %d, want the worked line left out", list[0].Unread)
	}
	time.Sleep(20 * time.Millisecond)
	if len(r.sp.list(func(sp *seats) []string { return sp.opened })) != 1 {
		t.Fatal("an agent's final message woke the member it named")
	}
}

func TestChannelHoldsTheThirdWorker(t *testing.T) {
	r, c := channelRig(t, "")
	r.post(t, c, "@ada @linus @grace go")
	eventually(t, "two woken", func() bool {
		return len(r.sp.list(func(sp *seats) []string { return sp.opened })) == channelParallel
	})
	opened := r.sp.list(func(sp *seats) []string { return sp.opened })
	eventually(t, "first seat woken", func() bool { return len(r.f.sent(opened[0])) == 1 })
	r.turn(opened[0], "done", stateDone)
	eventually(t, "the third woken", func() bool {
		return len(r.sp.list(func(sp *seats) []string { return sp.opened })) == 3
	})
}

// Tasks handed back and forth for one request stop at maxHandoffs, and the
// thread says so.
func TestHandoffsStopPerRequest(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "ship it")
	seat := r.wokeWith(t, c, "ada", "ship it")
	pair := map[string]string{"ada": "linus", "linus": "ada"}
	who := "ada"
	for range maxHandoffs {
		if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: seat, Channel: "launch", To: pair[who], Task: "your turn"}); err != nil {
			t.Fatal(err)
		}
		r.turn(seat, "", stateDone)
		who = pair[who]
		seat = r.wokeWith(t, c, who, "your turn")
		r.f.mu.Lock()
		r.f.delivered[seat] = nil
		r.f.mu.Unlock()
	}
	if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: seat, Channel: "launch", To: pair[who], Task: "again"}); err != nil {
		t.Fatal(err)
	}
	th := r.thread(t, c)
	if th[len(th)-1].Kind != api.MessagePaused {
		t.Fatalf("last line = %+v, want the request stopped", th[len(th)-1])
	}
}

// A seat speaks in its own channel only.
func TestSeatSpeaksInItsChannelOnly(t *testing.T) {
	r, c := channelRig(t, "ada")
	if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "triage", Members: []string{"ada"}}); err != nil {
		t.Fatal(err)
	}
	r.post(t, c, "hi")
	seat := r.wokeWith(t, c, "ada", "hi")
	own, err := r.Own(t.Context(), api.FromOptions{From: seat})
	if err != nil || len(own) != 1 || own[0].Name != "launch" {
		t.Fatalf("own = %+v %v, want #launch alone", own, err)
	}
	if mine, _ := r.Own(t.Context(), api.FromOptions{From: "ada"}); len(mine) != 2 {
		t.Fatalf("the member's own session sees %d channels, want both", len(mine))
	}
}

// An idle seat's process stops after seatIdle, and the next wake restarts it.
func TestIdleSeatStopsAndResumes(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "hi")
	seat := r.wokeWith(t, c, "ada", "hi")
	r.turn(seat, "", stateDone)
	r.advance(seatIdle - time.Minute)
	if len(r.f.stopped) != 0 {
		t.Fatal("stopped before seatIdle")
	}
	r.advance(time.Minute)
	if len(r.f.stopped) != 1 || r.f.stopped[0] != seat {
		t.Fatalf("stopped %v, want the seat", r.f.stopped)
	}
	r.post(t, c, "again")
	r.wokeWith(t, c, "ada", "again")
	if got := r.sp.list(func(sp *seats) []string { return sp.restarted }); len(got) != 1 || got[0] != seat {
		t.Fatalf("restarted %v, want the seat resumed", got)
	}
}

// A channel's seats close with it, a member's with its role, and a member
// taken out of a channel loses its seat there.
func TestSeatsCloseWithTheirChannelAndRole(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.bot(t, "ada")
	r.post(t, c, "@ada @linus hi")
	ada, linus := r.seat(t, c, "ada"), r.seat(t, c, "linus")
	if _, err := r.SetRole(t.Context(), api.SetBotRoleOptions{SessionID: "ada"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ID: c.ID, ProjectID: "p1", Name: "launch", Members: []string{"ada", "grace"}}); err != nil {
		t.Fatal(err)
	}
	closed := r.sp.list(func(sp *seats) []string { return sp.closed })
	if len(closed) != 2 || closed[0] != ada || closed[1] != linus {
		t.Fatalf("closed %v, want ada's with its role, then linus's leaving", closed)
	}
	if _, err := r.DeleteChannel(t.Context(), api.ChannelIDOptions{ID: c.ID}); err != nil {
		t.Fatal(err)
	}
}

func TestNewestUnderKeepsTheNewestThatFit(t *testing.T) {
	msgs := []api.ChannelMessage{{Text: strings.Repeat("a", 40)}, {Text: strings.Repeat("b", 40)}, {Text: strings.Repeat("c", 40)}}
	if got := newestUnder(msgs, 90); len(got) != 2 || got[0].Text[0] != 'b' {
		t.Fatalf("got %+v, want the two newest", got)
	}
	if got := newestUnder(msgs, 10); len(got) != 1 || got[0].Text[0] != 'c' {
		t.Fatalf("got %+v, want the newest even past the budget", got)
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
