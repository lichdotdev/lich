package bots

import (
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/botenv"
	"github.com/lichdotdev/lich/internal/store"
)

// restart is lich closing and opening again over the same database.
func (r *rig) restart(t *testing.T) {
	t.Helper()
	r.delivering.Wait()
	old := r.Service
	s := New(r.db, r.f, r.f, r.f, nil, old.root, old.files, botenv.New(t.TempDir()))
	s.now, s.after = old.now, old.after
	s.SetSpawner(r.sp)
	r.db.SetBotMoved(s.Moved)
	t.Cleanup(s.delivering.Wait)
	r.Service = s
	s.resumeWaits()
}

func (r *rig) waitOf(t *testing.T, c api.Channel, member string) api.ChannelMember {
	t.Helper()
	chans, err := r.shownChannels()
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range chans {
		for _, m := range got.Members {
			if got.ID == c.ID && m.SessionID == member {
				return m
			}
		}
	}
	return api.ChannelMember{}
}

// A wait survives a restart with the post it names, neither chased at once nor
// given its chases over.
func TestARestartKeepsTheWaits(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c := waitRig(t, kind)
			ada := r.seatOf(t, c, "ada")
			r.sayWaiting(t, ada, "need your ok\nto publish", WaitPerson)
			before := r.waitOf(t, c, "ada")
			if before.WaitPost == 0 || before.WaitText != "need your ok\nto publish" {
				t.Fatalf("the wait names post %d %q", before.WaitPost, before.WaitText)
			}
			r.advance(followUpAfter)
			r.settle(t, c)
			chases := len(r.f.sent(ada))
			r.restart(t)
			if got := r.waitOf(t, c, "ada"); got.WaitPost != before.WaitPost || got.WaitText != before.WaitText || !got.WaitingOnPerson {
				t.Fatalf("after the restart the wait is %+v, want %+v", got, before)
			}
			r.advance(followUpAfter - time.Minute)
			if len(r.f.sent(ada)) != chases {
				t.Fatal("chased before followUpAfter")
			}
			r.advance(time.Minute)
			r.settle(t, c)
			r.advance(followUpAfter)
			if got := len(r.f.sent(ada)); got != chases+1 {
				t.Fatalf("%d chases in all, want followUpLimit %d", got, followUpLimit)
			}
		})
	}
}

func TestAWaitThatCameDueWhileClosedIsNotChasedAtOnce(t *testing.T) {
	r, c := waitRig(t, "claude")
	ada := r.seatOf(t, c, "ada")
	r.sayWaiting(t, ada, "need your ok", WaitPerson)
	r.settle(t, c)
	r.now = r.now.Add(10 * followUpAfter)
	r.restart(t)
	r.tick()
	if r.inFlight(c, "ada") || len(r.f.sent(ada)) != 0 {
		t.Fatal("chased as lich opened")
	}
	r.advance(followUpAfter)
	r.wokeWith(t, c, "ada", "launch")
}

// An answer, a member leaving and a channel deleted take the kept wait along.
func TestAnEndedWaitIsNotKept(t *testing.T) {
	for name, end := range map[string]func(*testing.T, *rig, api.Channel){
		"the person answers": func(t *testing.T, r *rig, c api.Channel) {
			if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Text: "ok"}); err != nil {
				t.Fatal(err)
			}
		},
		"the member leaves": func(t *testing.T, r *rig, c api.Channel) {
			if _, err := r.EditChannelMembers(t.Context(), api.EditChannelMembersOptions{ID: c.ID, Remove: []string{"ada"}}); err != nil {
				t.Fatal(err)
			}
		},
		"the bot is one no more": func(t *testing.T, r *rig, c api.Channel) {
			if _, err := r.SetRole(t.Context(), api.SetBotRoleOptions{SessionID: "ada"}); err != nil {
				t.Fatal(err)
			}
		},
		"the channel is deleted": func(t *testing.T, r *rig, c api.Channel) {
			if _, err := r.DeleteChannel(t.Context(), api.ChannelIDOptions{ID: c.ID}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, c := waitRig(t, "claude")
			r.sayWaiting(t, r.seatOf(t, c, "ada"), "need your ok", WaitPerson)
			end(t, r, c)
			r.settle(t, c)
			kept, err := r.db.ChannelWaits()
			if err != nil || len(kept) != 0 {
				t.Fatalf("kept %+v (%v), want none", kept, err)
			}
			if len(r.waits) != 0 {
				t.Fatalf("in memory %d waits, want none", len(r.waits))
			}
		})
	}
}

func TestAMovedBotKeepsItsWait(t *testing.T) {
	r, c := waitRig(t, "claude")
	r.sayWaiting(t, r.seatOf(t, c, "ada"), "need your ok", WaitPerson)
	r.settle(t, c)
	if _, err := r.db.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "ada2", Label: "ada", Kind: "claude", NextSeq: 9}); err != nil {
		t.Fatal(err)
	}
	if err := r.db.MoveBot("ada", "ada2", true); err != nil {
		t.Fatal(err)
	}
	if got := r.waitOf(t, c, "ada2"); !got.WaitingOnPerson || got.WaitText != "need your ok" {
		t.Fatalf("the moved bot waits as %+v", got)
	}
}

// The window gets the post whole, on every line, past a quote it opens with,
// and marked where it was cut.
func TestAWaitCarriesItsPostWhole(t *testing.T) {
	long := strings.Repeat("a", tellLimit+1)
	for _, tc := range []struct{ name, post, want string }{
		{"several lines", "**Ana, which one?**\nmain or dev", "**Ana, which one?**\nmain or dev"},
		{"a quote first", "> the old one\nIs this it?", "Is this it?"},
		{"too long", long, long[:tellLimit] + "…"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, c := waitRig(t, "claude")
			r.sayWaiting(t, r.seatOf(t, c, "ada"), tc.post, WaitPerson)
			if got := r.waitOf(t, c, "ada").WaitText; got != tc.want {
				t.Errorf("the wait carries %q, want %q", got, tc.want)
			}
			r.restart(t)
			if got := r.waitOf(t, c, "ada").WaitText; got != tc.want {
				t.Errorf("after a restart %q, want %q", got, tc.want)
			}
		})
	}
}

// gapStore runs during between a read of the kept waits and its answer.
type gapStore struct {
	Store
	during func()
}

func (g gapStore) ChannelWaits() ([]store.ChannelWait, error) {
	kept, err := g.Store.ChannelWaits()
	g.during()
	return kept, err
}

// loadWhile reloads the waits with act running as they are read.
func (r *rig) loadWhile(t *testing.T, act func()) {
	t.Helper()
	r.delivering.Wait()
	real, done := r.Service.store, make(chan struct{})
	r.Service.store = gapStore{real, func() {
		go func() { defer close(done); act() }()
		// act waits on the lock the load holds, and ends after it.
		select {
		case <-done:
		case <-time.After(300 * time.Millisecond):
		}
	}}
	r.loadWaits()
	<-done
	r.Service.store = real
}

func (r *rig) wantWaits(t *testing.T, want int) {
	t.Helper()
	kept, err := r.db.ChannelWaits()
	if err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.waits) != want || len(kept) != want {
		t.Errorf("%d waits in memory and %d kept, want %d", len(r.waits), len(kept), want)
	}
}

func TestAWaitMadeWhileTheyLoadIsNotLost(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c := waitRig(t, kind)
			r.loadWhile(t, func() { r.setWait(c.ID, "ada", "", true, 0) })
			r.wantWaits(t, 1)
		})
	}
}

func TestAWaitAnsweredWhileTheyLoadStaysEnded(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c := waitRig(t, kind)
			r.sayWaiting(t, r.seatOf(t, c, "ada"), "need your ok", WaitPerson)
			r.settle(t, c)
			r.loadWhile(t, func() { r.answerWaits(c.ID, "") })
			r.wantWaits(t, 0)
		})
	}
}
