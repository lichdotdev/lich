package main

import (
	"image"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// A field whose row is not drawn would hold the keyboard unseen, so it closes.
// The row is renamed on a layout's sidebar, which draws every pane, and the
// layout then leaves the stage for a list that has it folded away.
func TestARenameFieldClosesWithItsRow(t *testing.T) {
	bot := []api.Bot{{SessionID: "orch", Label: "orchestrator", Role: "Plans", ProjectID: "lich"}}
	for name, c := range map[string]struct {
		prep func(m *model)
		fold string
		to   string
	}{
		"a folded folder": {
			prep: func(m *model) { m.projects[0].Sessions[1].Folder = "F" },
			fold: folderKey("F"), to: "plain",
		},
		"a folded bot": {
			prep: func(m *model) { m.bots.set("", bot); m.projects[0].Sessions[1].OriginSessionID = "orch" },
			fold: motherKey("orch"), to: "orch",
		},
		"a folded mother": {
			prep: func(m *model) { m.projects[0].Sessions[1].OriginSessionID = "orch" },
			fold: motherKey("orch"), to: "plain",
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := newLayoutsModel(t)
			m.projects[0].Sessions = append(m.projects[0].Sessions, backend.Session{ID: "plain", Label: "plain"},
				backend.Session{ID: "pane", Label: "pane"})
			c.prep(m)
			m.folds = map[string]bool{foldKey("lich", c.fold): true}
			m.splitBeside(t.Context(), "notes", "pane", edgeRight, false)
			m.setActive(t.Context(), "notes")
			root := new(ui.Root)
			s := newSidebar(root)
			s.open, s.widthRem = true, 20
			r := newFrameRig(image.Pt(400, 400), func(gtx C, th *ui.Theme) {
				root.Layout(gtx, func(gtx C) D {
					s.layout(gtx, th, m, m.active)
					return D{Size: gtx.Constraints.Max}
				})
			})
			r.settle(t)
			s.renames["notes"] = new(ui.InlineEdit)
			s.renames["notes"].Start("notes")
			r.frames(4)
			if !s.renaming("notes") {
				t.Fatal("no field to start with")
			}
			m.setActive(t.Context(), c.to)
			r.frames(30)
			if s.holdsKeys() {
				t.Error("a field nobody sees keeps the keyboard")
			}
		})
	}
}

// A rename started on a list row does not survive a layout that has no row for
// it taking the sidebar.
func TestARenameFieldClosesUnderALayoutWithoutItsRow(t *testing.T) {
	m, _ := newLayoutsModel(t)
	m.projects[0].Sessions = append(m.projects[0].Sessions, backend.Session{ID: "plain", Label: "plain"})
	m.splitBeside(t.Context(), "orch", "plain", edgeRight, false)
	m.setActive(t.Context(), "notes")
	root := new(ui.Root)
	s := newSidebar(root)
	s.open, s.widthRem = true, 20
	r := newFrameRig(image.Pt(400, 400), func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			s.layout(gtx, th, m, m.active)
			return D{Size: gtx.Constraints.Max}
		})
	})
	r.settle(t)
	s.renames["notes"] = new(ui.InlineEdit)
	s.renames["notes"].Start("notes")
	r.frames(4)
	m.setActive(t.Context(), "orch")
	r.frames(30)
	if s.holdsKeys() {
		t.Error("a field nobody sees keeps the keyboard")
	}
}
