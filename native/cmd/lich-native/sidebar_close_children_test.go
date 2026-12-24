package main

import (
	"image"
	"slices"
	"testing"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// Close child sessions closes what the bot's row counts: a worker of its own,
// one a seat opened and one whose opener is gone.
func TestCloseChildSessionsClosesWhatABotsRowCounts(t *testing.T) {
	hung := []backend.Session{
		{ID: "sw", Label: "sw", OriginSessionID: "seat", GitBot: "orch"},
		{ID: "lost", Label: "lost", OriginSessionID: "gone", GitBot: "orch"},
	}
	for name, ownWorker := range map[string]bool{"with a worker of its own": true, "with hung sessions alone": false} {
		t.Run(name, func(t *testing.T) {
			m := seatBrowserModel(t)
			want := []string{"lost", "sw"}
			if ownWorker {
				want = append(want, "worker")
			} else {
				m.projects[0].Sessions = slices.DeleteFunc(m.projects[0].Sessions, func(s backend.Session) bool { return s.ID == "worker" })
			}
			m.projects[0].Sessions = append(m.projects[0].Sessions, hung...)
			root := new(ui.Root)
			s := newSidebar(root)
			var closed []string
			r := newFrameRig(image.Pt(280, 600), func(gtx C, th *ui.Theme) {
				// the menu answers once the root draws it, after the list
				var act sidebarAction
				root.Layout(gtx, func(gtx C) D {
					return s.blockList(gtx, th, m.sidebarBlocks(sidebarFilter{}), "", &act)
				})
				closed = append(closed, act.closeAll...)
			})
			r.settle(t)
			b := m.sidebarBlocks(sidebarFilter{}).blocks[0]
			if got := blockRows(b, b.sessions)[0].kids; got != len(want) {
				t.Errorf("the row counts %d, want %d", got, len(want))
			}
			r.rightClick(r.glyphAt(t, "Suspiro"))
			r.settle(t)
			r.clickMenu(t, i18n.T("sidebar.sessionCard.closeChildSessions"))
			r.frames(2)
			slices.Sort(closed)
			if !slices.Equal(closed, want) {
				t.Errorf("Close child sessions closes %v, want %v", closed, want)
			}
		})
	}
}
