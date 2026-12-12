//go:build !windows

package chat

import (
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// Every provider with a chat: a turn lich quits under is read as cut by the
// next start, never as a finished one. One the person stopped, and one that
// ended, are not.
func TestATurnLichQuitsUnderIsCut(t *testing.T) {
	for _, kind := range Kinds {
		for name, tc := range map[string]struct {
			end         func(*rig)
			cut, unread bool
		}{
			"lich quits": {end: func(*rig) {}, cut: true},
			"the person stops it, then lich quits": {end: func(r *rig) {
				if _, err := r.svc.Cancel(r.t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
					r.t.Fatalf("Cancel: %v", err)
				}
				r.turnEnd(0)
			}, unread: true},
		} {
			t.Run(kind+"/"+name, func(t *testing.T) {
				r := newRig(t, kind)
				if err := r.setView(api.ViewChat); err != nil {
					t.Fatalf("SetView: %v", err)
				}
				r.prompt("slow")
				r.mustItem(api.ItemAgent, "counting")
				tc.end(r)
				r.svc.Shutdown()
				if err := r.db.CutOpenTurns(); err != nil {
					t.Fatal(err)
				}
				projects, err := r.db.LoadState(t.Context(), api.None{})
				if err != nil {
					t.Fatal(err)
				}
				s := projects[0].Sessions[0]
				if s.Cut != tc.cut || s.Unread != tc.unread {
					t.Errorf("cut = %v unread = %v, want %v and %v", s.Cut, s.Unread, tc.cut, tc.unread)
				}
			})
		}
	}
}

// A session that starts with no conversation to resume starts over, and the cut
// mark goes with the turn it was about.
func TestAFreshConversationDropsTheCut(t *testing.T) {
	for _, kind := range Kinds {
		t.Run(kind, func(t *testing.T) {
			r := newRig(t, kind)
			if _, err := r.db.PutCut("s1"); err != nil {
				t.Fatal(err)
			}
			if err := r.setView(api.ViewChat); err != nil {
				t.Fatalf("SetView: %v", err)
			}
			if cut, err := r.db.TakeCut("s1"); err != nil || cut {
				t.Errorf("still cut = %v (%v)", cut, err)
			}
		})
	}
}

// The person's Stop stands however lich ends after it, the agent's
// confirmation in or not: a quit under the stopping turn, and a crash, which
// leaves the row as Stop left it.
func TestATurnThePersonStoppedIsNeverCut(t *testing.T) {
	for _, kind := range Kinds {
		for name, quit := range map[string]func(*rig){
			"lich quits":   func(r *rig) { r.svc.Shutdown() },
			"lich crashes": func(*rig) {},
		} {
			t.Run(kind+"/"+name, func(t *testing.T) {
				r := newRig(t, kind)
				if err := r.setView(api.ViewChat); err != nil {
					t.Fatalf("SetView: %v", err)
				}
				r.prompt("slow")
				r.mustItem(api.ItemAgent, "counting")
				c := r.svc.running("s1")
				c.drv = deafToStop{c.drv}
				r.cancel()
				c.toolStarted("Bash", "still going")
				quit(r)
				if err := r.db.CutOpenTurns(); err != nil {
					t.Fatal(err)
				}
				if cut, err := r.db.TakeCut("s1"); err != nil || cut {
					t.Errorf("cut = %v (%v), want a stopped turn left alone", cut, err)
				}
			})
		}
	}
}

// deafToStop is a driver whose agent never confirms a Stop.
type deafToStop struct{ driver }

func (deafToStop) cancel() error { return nil }

// A new conversation in a chat takes the mark of the turn cut in the old one.
func TestANewChatConversationDropsTheCut(t *testing.T) {
	for _, kind := range Kinds {
		t.Run(kind, func(t *testing.T) {
			r := newChat(t, kind)
			r.prompt("hi")
			r.turnEnd(0)
			if put, err := r.db.PutCut("s1"); err != nil || !put {
				t.Fatalf("PutCut = %v %v", put, err)
			}
			if _, err := r.svc.New(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
				t.Fatalf("New: %v", err)
			}
			if cut, err := r.db.TakeCut("s1"); err != nil || cut {
				t.Errorf("still cut = %v (%v) in the new conversation", cut, err)
			}
		})
	}
}

// A chat whose process went before it confirmed the Stop is done with that
// turn: the next one, in the same conversation, is cut like any other.
func TestTheTurnAfterAStoppedOneIsStillCut(t *testing.T) {
	r := newChat(t, providers.Claude)
	r.writeClaudeTranscript("claude-new", `{"type":"user","uuid":"u1","message":{"role":"user","content":"hi"}}`)
	r.prompt("slow")
	r.mustItem(api.ItemAgent, "counting")
	c := r.svc.running("s1")
	c.drv = deafToStop{c.drv}
	r.cancel()
	c.stop()
	r.turnEnd(0)

	r.prompt("slow")
	r.eventually("the next turn", func() bool { return r.term.TurnOpen("s1") })
	r.svc.Shutdown()
	if err := r.db.CutOpenTurns(); err != nil {
		t.Fatal(err)
	}
	if cut, err := r.db.TakeCut("s1"); err != nil || !cut {
		t.Errorf("cut = %v (%v), want the turn lich quit under", cut, err)
	}
}
