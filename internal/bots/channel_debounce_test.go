package bots

import (
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// burstDebounce is the rig's debounce for the tests about it: long enough for
// a burst posted back to back to land inside it.
const burstDebounce = 200 * time.Millisecond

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
			time.Sleep(burstDebounce / 4)
			r.say(t, linus, "@ada two")
			r.say(t, linus, "@ada three")
			ada := r.wokeWith(t, c, "ada", "three")
			time.Sleep(2 * burstDebounce)
			sent := r.f.sent(ada)
			if len(sent) != 1 || !strings.Contains(sent[0], "one") || !strings.Contains(sent[0], "two") {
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
			time.Sleep(burstDebounce / 4)
			r.post(t, c, "and the release?")
			ada := r.wokeWith(t, c, "ada", "release?")
			time.Sleep(2 * burstDebounce)
			if n := r.woken(t, c, "linus") + r.woken(t, c, "grace"); n != 0 {
				t.Fatalf("%d wakes went out before ada's turn ended", n)
			}
			r.turn(ada, "", stateDone)
			linus := r.wokeWith(t, c, "linus", "release?")
			time.Sleep(2 * burstDebounce)
			if n := r.woken(t, c, "grace"); n != 0 {
				t.Fatal("grace was woken during linus's turn")
			}
			r.turn(linus, "", stateDone)
			grace := r.wokeWith(t, c, "grace", "release?")
			time.Sleep(2 * burstDebounce)
			for _, seat := range []string{ada, linus, grace} {
				if sent := r.f.sent(seat); len(sent) != 1 || !strings.Contains(sent[0], "status?") {
					t.Fatalf("%s got %d wakes, want one with both messages:\n%s", seat, len(sent), strings.Join(sent, "\n---\n"))
				}
			}
		})
	}
}
