package bots

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// burstDebounce is the rig's debounce for the tests about it: long enough for
// a burst posted burstGap apart to land inside it.
const (
	burstDebounce = 100 * time.Millisecond
	burstGap      = burstDebounce / 4
)

// holds is whether member has a wake held in c: the only way a member woken
// once is woken again, after its turn.
func (r *rig) holds(c api.Channel, member string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.ContainsFunc(r.queued[c.ID], func(w wake) bool { return w.member == member })
}

func burstRig(t *testing.T, kind string) (*rig, api.Channel) {
	t.Helper()
	r := newRigOf(t, kind, "ada", "linus", "grace")
	r.debounce = burstDebounce
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", First: "ada", Members: []string{"ada", "linus", "grace"}})
	if err != nil {
		t.Fatal(err)
	}
	return r, c
}

// Agents' messages landing within the debounce wake the member they name
// once, with all of them.
func TestAgentBurstWakesEachMemberOnce(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c := burstRig(t, kind)
			linus := r.seatOf(t, c, "linus")
			r.say(t, linus, "@ada one")
			time.Sleep(burstGap)
			r.say(t, linus, "@ada two")
			r.say(t, linus, "@ada three")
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
			r, c := burstRig(t, kind)
			r.post(t, c, "status?")
			time.Sleep(burstGap)
			r.post(t, c, "and the release?")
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
			for _, seat := range []string{ada, linus, grace} {
				member, _, _ := strings.Cut(seat, "-")
				if sent := r.f.sent(seat); len(sent) != 1 || r.holds(c, member) || !strings.Contains(sent[0], "status?") {
					t.Fatalf("%s got %d wakes, want one with both messages:\n%s", seat, len(sent), strings.Join(sent, "\n---\n"))
				}
			}
		})
	}
}
