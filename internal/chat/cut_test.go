//go:build !windows

package chat

import (
	"testing"

	"github.com/lichdotdev/lich/api"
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
			if err := r.db.PutCut("s1"); err != nil {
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
