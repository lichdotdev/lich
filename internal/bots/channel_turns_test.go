package bots

import (
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// woken is how many wakes member's seat in c got, 0 before it has a seat.
func (r *rig) woken(t *testing.T, c api.Channel, member string) int {
	t.Helper()
	got, err := r.channel(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range got.Members {
		if m.SessionID == member && m.Seat != "" {
			return len(r.f.sent(m.Seat))
		}
	}
	return 0
}

func (r *rig) say(t *testing.T, seat, text string) {
	t.Helper()
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: seat, Channel: "launch", Text: text}); err != nil {
		t.Fatal(err)
	}
}

// The person's message goes round the members one at a time, in the
// channel's order: the next is woken only once the one before ended its turn,
// and its wake carries what that one posted.
func TestPersonMessageWakesMembersInTurn(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) { wakesMembersInTurn(t, kind) })
	}
}

func wakesMembersInTurn(t *testing.T, kind string) {
	r := newChannelRigOf(t, kind, "ada", "linus", "grace")
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada", "linus", "grace"}})
	if err != nil {
		t.Fatal(err)
	}
	r.post(t, c, "status?")
	ada := r.wokeWith(t, c, "ada", "status?")
	r.Observe(ada, stateBusy)
	r.say(t, ada, "all green")
	if n := r.woken(t, c, "linus") + r.woken(t, c, "grace"); n != 0 {
		t.Fatalf("%d wakes went out before ada's turn ended", n)
	}
	r.Observe(ada, stateDone)
	linus := r.wokeWith(t, c, "linus", "all green")
	if n := r.woken(t, c, "grace"); n != 0 {
		t.Fatal("grace was woken during linus's turn")
	}
	if text := r.f.sent(linus)[0]; !strings.Contains(text, "status?") || !strings.Contains(text, `topic="channel"`) {
		t.Fatalf("linus's wake lacks the question or is addressed:\n%s", text)
	}
	r.turn(linus, "", stateDone)
	r.wokeWith(t, c, "grace", "all green")
}

// A turn that ends quiet hands the message on, as one that posted does.
func TestQuietTurnPassesTheTurnOn(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "status?")
	ada := r.wokeWith(t, c, "ada", "status?")
	r.turn(ada, "Not for me.\n"+api.QuietMarker, stateDone)
	r.wokeWith(t, c, "linus", "status?")
}

// A turn never seen starting, or never seen ending, gives the message to the
// next member on the stale-wake deadlines instead of holding it forever.
func TestStuckTurnPassesTheTurnOnAtTheDeadline(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "status?")
	r.wokeWith(t, c, "ada", "status?")
	r.advance(wakeStartLimit)
	linus := r.wokeWith(t, c, "linus", "status?")
	r.Observe(linus, stateBusy)
	r.advance(maxRunLength - 1)
	if r.woken(t, c, "grace") != 0 {
		t.Fatal("grace woken while linus's started turn was within maxRunLength")
	}
	r.advance(1)
	r.wokeWith(t, c, "grace", "status?")
}

// Contract change: a member the person names used to wait its turn in the
// order; it is woken ahead of it, told it is expected to answer, and the
// others go round after it, told they are not.
func TestNamedMemberAnswersAheadOfTheOrder(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "@grace what do you think?")
	grace := r.wokeAsTask(t, c, "grace", "what do you think?")
	if r.inFlight(c, "ada") || r.inFlight(c, "linus") {
		t.Fatal("a member not named was woken during grace's turn")
	}
	r.turn(grace, "", stateDone)
	ada := r.wokeWith(t, c, "ada", "what do you think?")
	if !strings.Contains(r.f.sent(ada)[0], `topic="channel"`) {
		t.Fatalf("ada, not named, was told to answer:\n%s", r.f.sent(ada)[0])
	}
	r.turn(ada, "", stateDone)
	r.wokeWith(t, c, "linus", "what do you think?")
	if n := r.woken(t, c, "grace"); n != 1 {
		t.Fatalf("grace was woken %d times, want once", n)
	}
}

// A new message of the person mid-round starts the round over from the top
// once the member in its turn ends: every member reads it, and a member that
// already read everything is skipped, never woken twice for one message.
func TestNewMessageRestartsTheRound(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "status?")
	r.turn(r.wokeWith(t, c, "ada", "status?"), "", stateDone)
	linus := r.wokeWith(t, c, "linus", "status?")
	r.Observe(linus, stateBusy)
	r.post(t, c, "and the docs?")
	r.say(t, linus, "docs are fine too")
	r.Observe(linus, stateDone)
	ada := r.wokeWith(t, c, "ada", "and the docs?")
	r.turn(ada, "", stateDone)
	grace := r.wokeWith(t, c, "grace", "docs are fine too")
	if got := r.f.sent(grace); len(got) != 1 || !strings.Contains(got[0], "status?") {
		t.Fatalf("grace got %d wakes, want one carrying both messages:\n%v", len(got), got)
	}
	r.turn(grace, "", stateDone)
	if n := len(r.f.sent(linus)); n != 1 {
		t.Fatalf("linus, who read the new message in its turn, was woken %d times", n)
	}
	if n := r.pending(c); n != 0 {
		t.Fatalf("%d wakes left after the round", n)
	}
}

// The order is the channel's own: saved with it, new members after the rest,
// First ahead of all, and set whole by ReorderChannel, which the next message
// of the person follows.
func TestChannelOrderIsSavedAndReordered(t *testing.T) {
	r, c := channelRig(t, "linus")
	if got := answerOrderOf(c); !slices.Equal(got, []string{"linus", "ada", "grace"}) {
		t.Fatalf("order %v, want First ahead of the members as named", got)
	}
	r.addSession(t, "p1", "hopper", "hopper", "claude")
	r.bot(t, "hopper")
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ID: c.ID, ProjectID: "p1", Name: "launch", Members: []string{"hopper", "grace", "ada", "linus"}})
	if err != nil || !slices.Equal(answerOrderOf(c), []string{"linus", "ada", "grace", "hopper"}) {
		t.Fatalf("order %v (%v), want the old order kept and hopper last", answerOrderOf(c), err)
	}
	for _, bad := range [][]string{{"ada", "grace", "hopper"}, {"ada", "ada", "grace", "hopper"}, {"ada", "grace", "hopper", "linus", "ghost"}} {
		if _, err := r.ReorderChannel(t.Context(), api.ReorderChannelOptions{ID: c.ID, Members: bad}); err == nil {
			t.Errorf("reordered to %v", bad)
		}
	}
	before := r.f.emitted(api.ChannelsEvent.Name)
	c, err = r.ReorderChannel(t.Context(), api.ReorderChannelOptions{ID: c.ID, Members: []string{"grace", "hopper", "linus", "ada"}})
	if err != nil || c.First != "grace" || !slices.Equal(answerOrderOf(c), []string{"grace", "hopper", "linus", "ada"}) {
		t.Fatalf("channel %+v (%v), want grace first and the new order", c, err)
	}
	if r.f.emitted(api.ChannelsEvent.Name) == before {
		t.Fatal("a reorder told no window")
	}
	r.post(t, c, "who's up?")
	grace := r.wokeWith(t, c, "grace", "who's up?")
	if !strings.Contains(r.f.sent(grace)[0], `topic="channel-task"`) {
		t.Fatal("the new First was not told to answer")
	}
}

func answerOrderOf(c api.Channel) []string {
	ids := make([]string, 0, len(c.Members))
	for _, m := range c.Members {
		ids = append(ids, m.SessionID)
	}
	return ids
}

func (f *fakes) emitted(name string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, e := range f.events {
		if e == name {
			n++
		}
	}
	return n
}

// A member the person names while it is in its turn still gets the message as
// one to answer once that turn ends: its post in the running turn does not
// mark read past the request held for it. Contract change: it no longer waits
// for ada, before it in the order.
func TestReviewAddressedMidTurn(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "status?")
	r.turn(r.wokeWith(t, c, "ada", "status?"), "", stateDone)
	linus := r.wokeWith(t, c, "linus", "status?")
	r.Observe(linus, stateBusy)
	r.post(t, c, "@linus and the docs?")
	r.say(t, linus, "status is green")
	r.Observe(linus, stateDone)
	r.wokeWith(t, c, "linus", "and the docs?")
	if got := r.f.sent(linus); !strings.Contains(got[len(got)-1], `topic="channel-task"`) {
		t.Fatalf("linus, named, was not told to answer:\n%s", got[len(got)-1])
	}
	r.turn(linus, "", stateDone)
	r.wokeWith(t, c, "ada", "and the docs?")
}

// A new message of the person mid-round keeps the members the replaced round
// still had to reach as addressed: "thanks all" does not free the one asked
// before it from answering. Contract change: a named member is no longer in the
// round, so the addressed one it still had to reach is First, here grace.
func TestReviewReplacedRoundKeepsAddressed(t *testing.T) {
	r, c := channelRig(t, "grace")
	r.post(t, c, "@ada ship it")
	ada := r.wokeWith(t, c, "ada", "ship it")
	r.Observe(ada, stateBusy)
	r.post(t, c, "who can review it?")
	r.post(t, c, "@ada thanks")
	r.Observe(ada, stateDone)
	r.turn(r.wokeWith(t, c, "ada", "@ada thanks"), "", stateDone)
	grace := r.wokeWith(t, c, "grace", "@ada thanks")
	if got := r.f.sent(grace); len(got) != 1 || !strings.Contains(got[0], `topic="channel-task"`) || !strings.Contains(got[0], "review it") {
		t.Fatalf("grace, asked before the new message, was not told to answer it:\n%v", got)
	}
}
