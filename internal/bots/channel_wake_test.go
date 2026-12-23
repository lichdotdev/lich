package bots

import (
	"strconv"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// pairRig is a channel of ada and linus alone, First ada.
func pairRig(t *testing.T) (*rig, api.Channel) {
	t.Helper()
	r := newChannelRig(t, "ada", "linus")
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "#launch", First: "ada", Members: []string{"ada", "linus"}})
	if err != nil {
		t.Fatal(err)
	}
	return r, c
}

func (r *rig) paused(t *testing.T, c api.Channel) int {
	t.Helper()
	n := 0
	for _, m := range r.thread(t, c) {
		if m.Kind == api.MessagePaused {
			n++
		}
	}
	return n
}

// pending is the wakes c has in flight or held.
func (r *rig) pending(c api.Channel) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := len(r.queued[c.ID])
	for _, w := range r.wakes {
		if w.channelID == c.ID {
			n++
		}
	}
	return n
}

// wakeOf is member's wake in flight in c, nil for none.
func (r *rig) wakeOf(c api.Channel, member string) *wake {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.wakes[wakeKey(c.ID, member)]
}

// A turn whose start is never reported (an agent that reports no status, or a
// start the hooks lost) gives its member's slot back after wakeStartLimit: the
// member is woken by the next message instead of never again.
func TestUnstartedTurnFreesItsSlotOnADeadline(t *testing.T) {
	r, c := pairRig(t)
	r.post(t, c, "@ada status?")
	seat := r.wokeWith(t, c, "ada", "status?")
	r.Observe(seat, stateDone)
	r.advance(wakeStartLimit)
	// Contract change: the person's message wakes members in turn, not at once.
	r.settle(t, c, "ada")
	r.post(t, c, "@ada again?")
	r.wokeWith(t, c, "ada", "again?")
}

// A seat whose process ends mid-turn (the person closed it, it crashed) gives
// its member's slot back at once.
func TestSeatExitFreesItsSlot(t *testing.T) {
	r, c := pairRig(t)
	r.post(t, c, "@ada status?")
	seat := r.wokeWith(t, c, "ada", "status?")
	r.Observe(seat, stateBusy)
	r.ObserveEvent(api.TerminalExitEvents.Of(seat).Name, api.SessionExit{})
	// Contract change: the person's message wakes members in turn, not at once.
	r.settle(t, c, "ada")
	r.post(t, c, "@ada again?")
	r.wokeWith(t, c, "ada", "again?")
}

// Two held wakes of one member merge under the most recent request of the
// person, not the request of the newest message: an agent still answering an
// older request would charge the new one's answers to the older one's cap.
func TestHeldWakeKeepsTheMostRecentRequest(t *testing.T) {
	r, c := pairRig(t)
	send := func(from, text string) {
		t.Helper()
		if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: from, Channel: "launch", Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	r.post(t, c, "@linus ship it")
	// Contract change: the person's message wakes members in turn, so ada's
	// turn ends before linus's starts, and linus's first step wakes ada again.
	r.turn(r.wokeWith(t, c, "ada", "ship it"), "", stateDone)
	linus := r.wokeWith(t, c, "linus", "ship it")
	r.Observe(linus, stateBusy)
	send(linus, "@ada step 0")
	ada := r.wokeWith(t, c, "ada", "step 0")
	r.Observe(ada, stateBusy)
	for i := 1; i < maxAgentPosts-1; i++ {
		send(linus, "@ada step "+strconv.Itoa(i))
	}
	r.post(t, c, "@ada a new question")
	send(linus, "@ada last step")
	r.turn(linus, "", stateDone)
	r.settle(t, c, "ada")
	r.turn(ada, "", stateDone)
	ada = r.wokeWith(t, c, "ada", "last step")
	r.Observe(ada, stateBusy)
	send(ada, "@linus the answer")
	r.wokeWith(t, c, "linus", "the answer")
	if n := r.paused(t, c); n != 0 {
		t.Fatalf("%d paused lines, want the new request's first answer to go through", n)
	}
}

// Two bots naming each other wake each other up to maxAgentPosts posts for
// one request; the next post wakes nobody and the thread says so once.
func TestTwoBotsAnsweringEachOtherStop(t *testing.T) {
	r, c := pairRig(t)
	r.post(t, c, "@ada ship it")
	// Contract change: the person's message wakes members in turn, so linus
	// is first woken by ada's post.
	seats := map[string]string{"ada": r.wokeWith(t, c, "ada", "ship it")}
	who, other := "ada", "linus"
	for i := range maxAgentPosts + 1 {
		before := r.woken(t, c, other)
		text := "@" + other + " round " + strconv.Itoa(i)
		if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: seats[who], Channel: "launch", Text: text}); err != nil {
			t.Fatal(err)
		}
		r.turn(seats[who], "", stateDone)
		if i < maxAgentPosts {
			seats[other] = r.wokeWith(t, c, other, text)
			who, other = other, who
			continue
		}
		// post wakes synchronously: a wake it started is in the map by now.
		if n := r.pending(c); n != 0 || r.woken(t, c, other) != before {
			t.Fatalf("%s was woken by post %d, past the cap (%d pending)", other, i+1, n)
		}
	}
	if n := r.paused(t, c); n != 1 {
		t.Fatalf("%d paused lines, want one", n)
	}
}

// A started turn whose end is never reported gives its slot back after
// maxRunLength.
func TestUnendedTurnFreesItsSlotAfterMaxRunLength(t *testing.T) {
	r, c := pairRig(t)
	r.post(t, c, "@ada status?")
	seat := r.wokeWith(t, c, "ada", "status?")
	r.Observe(seat, stateBusy)
	r.advance(wakeStartLimit)
	if r.wakeOf(c, "ada") == nil {
		t.Fatal("a started turn lost its slot at wakeStartLimit")
	}
	r.advance(maxRunLength - wakeStartLimit)
	// Contract change: the person's message wakes members in turn, not at once.
	r.settle(t, c, "ada")
	r.post(t, c, "@ada again?")
	r.wokeWith(t, c, "ada", "again?")
}

// The time a turn waits on the person does not count toward maxRunLength: a
// member keeps its slot through the wait, and what was left of its time after.
func TestATurnWaitingOnThePersonKeepsItsSlot(t *testing.T) {
	r, c := pairRig(t)
	r.post(t, c, "@ada status?")
	seat := r.wokeWith(t, c, "ada", "status?")
	r.Observe(seat, stateBusy)
	r.advance(time.Hour)
	r.Observe(seat, stateWaiting)
	r.advance(2 * maxRunLength)
	if r.wakeOf(c, "ada") == nil {
		t.Fatal("a turn waiting on the person lost its slot")
	}
	r.Observe(seat, stateBusy)
	r.advance(maxRunLength - time.Hour - time.Minute)
	if r.wakeOf(c, "ada") == nil {
		t.Fatal("an answered turn lost its slot with time left")
	}
	r.advance(time.Minute)
	if r.wakeOf(c, "ada") != nil {
		t.Fatal("an answered turn kept its slot past its time")
	}
}

// A timed-out wake leaves its seat's process alone: the turn may still run
// (an agent that reports no status), so only its end or exit makes it idle.
func TestTimedOutWakeLeavesItsSeatRunning(t *testing.T) {
	r, c := pairRig(t)
	r.post(t, c, "@ada status?")
	r.wokeWith(t, c, "ada", "status?")
	r.advance(wakeStartLimit)
	r.advance(seatIdle)
	if len(r.f.stopped) != 0 {
		t.Fatalf("stopped %v, a seat whose turn may still run", r.f.stopped)
	}
}

// A late drop of an expired wake leaves the newer wake that took its slot.
func TestLateDropKeepsTheNewerWake(t *testing.T) {
	r, c := pairRig(t)
	r.post(t, c, "@ada status?")
	r.wokeWith(t, c, "ada", "status?")
	old := r.wakeOf(c, "ada")
	r.advance(wakeStartLimit)
	// Contract change: the person's message wakes members in turn, not at once.
	r.settle(t, c, "ada")
	r.post(t, c, "@ada again?")
	r.wokeWith(t, c, "ada", "again?")
	newer := r.wakeOf(c, "ada")
	r.dropWake(old)
	if got := r.wakeOf(c, "ada"); got == nil || got != newer {
		t.Fatal("a late drop of the expired wake removed the newer one")
	}
}

// A task held for a member stays unread when the member posts in its current
// turn, so the wake after that turn still hands it over.
func TestOwnPostLeavesAHeldTaskUnread(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "@ada ship #1323")
	seat := r.wokeWith(t, c, "ada", "ship #1323")
	r.Observe(seat, stateBusy)
	r.settle(t, c, "ada")
	if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: "linus", Channel: "launch", To: "ada", Task: "review #1325"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: seat, Channel: "launch", Text: "on it"}); err != nil {
		t.Fatal(err)
	}
	r.Observe(seat, stateDone)
	r.wokeWith(t, c, "ada", "review #1325")
}

// While a held task leaves a member's thread unread, a post of its answers
// only with what no earlier post of the turn already returned.
func TestPostsWithAHeldTaskReturnEachMessageOnce(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "@ada ship #1323")
	seat := r.wokeWith(t, c, "ada", "ship #1323")
	r.Observe(seat, stateBusy)
	r.settle(t, c, "ada")
	if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: "linus", Channel: "launch", To: "ada", Task: "review #1325"}); err != nil {
		t.Fatal(err)
	}
	r.post(t, c, "and the docs?")
	send := func(text string) []api.ChannelMessage {
		t.Helper()
		posted, err := r.Send(t.Context(), api.ChannelSendOptions{From: seat, Channel: "launch", Text: text})
		if err != nil {
			t.Fatal(err)
		}
		return posted.Missed
	}
	if first := send("on it"); len(first) != 2 {
		t.Fatalf("first post returned %+v, want the handoff and the question", first)
	}
	if second := send("still on it"); len(second) != 0 {
		t.Fatalf("second post returned %+v again", second)
	}
	r.Observe(seat, stateDone)
	r.wokeWith(t, c, "ada", "review #1325")
}
