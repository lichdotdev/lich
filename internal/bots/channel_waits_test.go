package bots

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

func waitRig(t *testing.T, kind string) (*rig, api.Channel) {
	t.Helper()
	r := newChannelRigOf(t, kind, "ada", "linus")
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada", "linus"}})
	if err != nil {
		t.Fatal(err)
	}
	return r, c
}

func (r *rig) sayWaiting(t *testing.T, seat, text, on string) {
	t.Helper()
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: seat, Channel: "launch", Text: text, WaitingOn: on}); err != nil {
		t.Fatal(err)
	}
}

// inFlight is whether member holds a wake in c, taken or held.
func (r *rig) inFlight(c api.Channel, member string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.inTurnLocked(c.ID, member)
}

// A post waiting on a member wakes it as an @ would, and that member's next
// post wakes the waiter even when it names nobody.
func TestWaitOnAMemberWakesBothWays(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c := waitRig(t, kind)
			ada := r.seatOf(t, c, "ada")
			r.sayWaiting(t, ada, "the build broke, can you look?", "linus")
			linus := r.wokeWith(t, c, "linus", "@linus the build broke")
			if sent := r.f.sent(linus); !strings.Contains(sent[0], `topic="channel-task"`) {
				t.Fatalf("linus was not woken as addressed:\n%s", sent[0])
			}
			r.settle(t, c)
			r.say(t, linus, "fixed, it was the cache")
			r.wokeWith(t, c, "ada", "fixed, it was the cache")
			if sent := r.f.sent(ada); !strings.Contains(sent[len(sent)-1], `topic="channel-task"`) {
				t.Fatalf("ada was not woken as addressed:\n%s", sent[len(sent)-1])
			}
		})
	}
}

// A wait nobody answers wakes its member to chase it after followUpAfter,
// followUpLimit times and no more; the person's message then wakes it as one
// it was waiting for.
func TestUnansweredWaitIsChasedThenLeft(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c := waitRig(t, kind)
			ada := r.seatOf(t, c, "ada")
			r.sayWaiting(t, ada, "Marcelo, I need your ok to open the session", WaitPerson)
			r.advance(followUpAfter - time.Minute)
			if r.inFlight(c, "ada") || len(r.f.sent(ada)) != 0 {
				t.Fatal("chased before followUpAfter")
			}
			for range followUpLimit {
				before := len(r.f.sent(ada))
				r.advance(followUpAfter)
				eventually(t, "ada chased", func() bool { return len(r.f.sent(ada)) > before })
				text := r.f.sent(ada)[before]
				if !strings.Contains(text, "waiting on the person") || !strings.Contains(text, `topic="channel-task"`) {
					t.Fatalf("the chase does not say whom ada waits on:\n%s", text)
				}
				r.settle(t, c)
			}
			before := len(r.f.sent(ada))
			r.advance(followUpAfter)
			if r.inFlight(c, "ada") || len(r.f.sent(ada)) != before {
				t.Fatalf("chased past followUpLimit (%d)", followUpLimit)
			}
			r.post(t, c, "ok, go")
			r.wokeWith(t, c, "ada", "ok, go")
		})
	}
}

// Two bots waiting on each other stop at the cap on agents' posts, and the
// wait the last one left is never chased into a new round of them.
func TestWaitsOnEachOtherStopAtTheCap(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c := waitRig(t, kind)
			ada := r.seatOf(t, c, "ada")
			r.sayWaiting(t, ada, "ping 0", "linus")
			names := []string{"linus", "ada"}
			seats := map[string]string{"ada": ada}
			for i := 1; r.paused(t, c) == 0; i++ {
				if i > 2*maxAgentPosts {
					t.Fatal("two bots waiting on each other were never paused")
				}
				member := names[(i-1)%2]
				seat := r.wokeWith(t, c, member, fmt.Sprintf("ping %d", i-1))
				seats[member] = seat
				r.sayWaiting(t, seat, fmt.Sprintf("ping %d", i), names[i%2])
				r.turn(seat, "", stateDone)
			}
			r.settle(t, c)
			before := len(r.f.sent(seats["ada"])) + len(r.f.sent(seats["linus"]))
			for range 3 {
				r.advance(followUpAfter)
				if r.inFlight(c, "ada") || r.inFlight(c, "linus") {
					t.Fatal("a wait on a paused request was chased")
				}
			}
			if after := len(r.f.sent(seats["ada"])) + len(r.f.sent(seats["linus"])); after != before {
				t.Fatalf("%d turns after the pause, want none", after-before)
			}
		})
	}
}

// A post that waits on nobody ends the wait its member declared before.
func TestPostWithoutWaitEndsTheWait(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c := waitRig(t, kind)
			ada := r.seatOf(t, c, "ada")
			r.sayWaiting(t, ada, "need your ok", WaitPerson)
			r.say(t, ada, "never mind, the tests answered it")
			r.advance(followUpAfter)
			if r.inFlight(c, "ada") || len(r.f.sent(ada)) != 0 {
				t.Fatal("a wait its member ended was chased")
			}
		})
	}
}

// A wait on the person reaches it outside the window, where nothing else
// would tell it a bot is waiting.
func TestWaitOnThePersonNotifiesOutsideTheWindow(t *testing.T) {
	r, c := waitRig(t, "claude")
	r.f.attached = false
	r.sayWaiting(t, r.seatOf(t, c, "ada"), "need your ok\nto open the session", WaitPerson)
	if len(r.f.notified) != 1 || r.f.notified[0] != "ada: need your ok" {
		t.Fatalf("notified %q, want ada's first line", r.f.notified)
	}
}

// waiting_on names the person or another member, never the poster or a
// stranger.
func TestWaitTargetRefusesStrangersAndSelf(t *testing.T) {
	r, c := waitRig(t, "claude")
	ada := r.seatOf(t, c, "ada")
	for _, on := range []string{"grace", "ada"} {
		if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: ada, Channel: "launch", Text: "hi", WaitingOn: on}); err == nil {
			t.Errorf("waiting_on %q was taken", on)
		}
	}
	if n, err := r.db.CountUnread(c.ID, "linus"); err != nil || n != 0 {
		t.Fatalf("a refused post landed (%d unread, %v)", n, err)
	}
}
