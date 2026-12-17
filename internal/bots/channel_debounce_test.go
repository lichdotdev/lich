package bots

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// burstRig is a channel whose fresh wakes wait until release is called, so
// what lands during the debounce does not depend on the machine's speed.
func burstRig(t *testing.T, kind string) (r *rig, c api.Channel, release func()) {
	t.Helper()
	r = newChannelRigOf(t, kind, "ada", "linus", "grace")
	gate := make(chan time.Time)
	r.after = func(time.Duration) <-chan time.Time { return gate }
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada", "linus", "grace"}})
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release = func() { once.Do(func() { close(gate) }) }
	// Before the rig waits for its deliveries: one still at the gate would
	// hold that wait forever.
	t.Cleanup(release)
	return r, c, release
}

// holds is whether member has a wake held in c: the only way a member woken
// once is woken again, after its turn.
func (r *rig) holds(c api.Channel, member string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.ContainsFunc(r.queued[c.ID], func(w wake) bool { return w.member == member })
}

// waiting waits until member's wake in c has taken its slot and is waiting
// out the debounce.
func (r *rig) waiting(t *testing.T, c api.Channel, member string) {
	t.Helper()
	eventually(t, member+"'s wake waiting", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		w := r.wakes[wakeKey(c.ID, member)]
		return w != nil && w.fresh
	})
}

// Agents' messages landing within the debounce wake the member they name
// once, with all of them.
func TestAgentBurstWakesEachMemberOnce(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c, release := burstRig(t, kind)
			linus := r.seatOf(t, c, "linus")
			r.say(t, linus, "@ada one")
			r.waiting(t, c, "ada")
			r.say(t, linus, "@ada two")
			r.say(t, linus, "@ada three")
			release()
			ada := r.wokeWith(t, c, "ada", "three")
			sent := r.f.sent(ada)
			if len(sent) != 1 || r.holds(c, "ada") || !strings.Contains(sent[0], "one") || !strings.Contains(sent[0], "two") {
				t.Fatalf("ada got %d wakes, want one with the whole burst:\n%s", len(sent), strings.Join(sent, "\n---\n"))
			}
			if !strings.Contains(sent[0], `topic="channel-task"`) {
				t.Fatalf("the burst did not reach ada as addressed:\n%s", sent[0])
			}
		})
	}
}

// The person's messages landing within the debounce go round once, in the
// channel's order, each member woken once with all of them.
func TestPersonBurstGoesRoundOnce(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c, release := burstRig(t, kind)
			r.post(t, c, "status?")
			r.waiting(t, c, "ada")
			r.post(t, c, "and the release?")
			release()
			ada := r.wokeWith(t, c, "ada", "release?")
			if n := r.woken(t, c, "linus") + r.woken(t, c, "grace"); n != 0 {
				t.Fatalf("%d wakes went out before ada's turn ended", n)
			}
			r.turn(ada, "", stateDone)
			linus := r.wokeWith(t, c, "linus", "release?")
			if n := r.woken(t, c, "grace"); n != 0 {
				t.Fatal("grace was woken during linus's turn")
			}
			r.turn(linus, "", stateDone)
			grace := r.wokeWith(t, c, "grace", "release?")
			for member, seat := range map[string]string{"ada": ada, "linus": linus, "grace": grace} {
				if sent := r.f.sent(seat); len(sent) != 1 || r.holds(c, member) || !strings.Contains(sent[0], "status?") {
					t.Fatalf("%s got %d wakes, want one with both messages:\n%s", seat, len(sent), strings.Join(sent, "\n---\n"))
				}
			}
		})
	}
}

// An @ whose wake is waiting out the debounce is still handed over as a task
// when the member's seat reads the thread meanwhile: by posting (the post's
// answer leaves it unread) or by a notice lich hands the seat (which leaves
// it to the wake).
func TestAnAtWaitingOutTheDebounceIsNotLost(t *testing.T) {
	for _, kind := range providerKinds() {
		for _, tc := range []struct {
			name   string
			during func(t *testing.T, r *rig, seat string)
		}{
			{"the seat posts", func(t *testing.T, r *rig, seat string) { r.say(t, seat, "on it") }},
			{"lich hands the seat a notice", func(t *testing.T, r *rig, seat string) {
				if text, commit := r.SeatThread(seat); text != "" {
					commit()
				}
			}},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				r, c, release := burstRig(t, kind)
				ada := r.seatOf(t, c, "ada")
				r.say(t, r.seatOf(t, c, "linus"), "@ada review #1343")
				r.waiting(t, c, "ada")
				tc.during(t, r, ada)
				release()
				sent := r.f.sent(r.wokeWith(t, c, "ada", "review #1343"))
				if last := sent[len(sent)-1]; !strings.Contains(last, `topic="channel-task"`) {
					t.Fatalf("the @ did not reach ada as a task:\n%s", last)
				}
			})
		}
	}
}
