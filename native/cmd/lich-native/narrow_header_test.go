package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// narrowHeader is the header of s1's pane width wide: a bot with a long name
// and a delegate its layout does not show.
func narrowHeader(t *testing.T, width int, label, role string) *frameRig {
	t.Helper()
	u, r, _ := chatFrames(t, api.ViewChat)
	u.model.chat.kinds = []string{claudeKind}
	u.model.projects[0].Sessions = append(u.model.projects[0].Sessions, backend.Session{ID: "s2", Kind: claudeKind, OriginSessionID: "s1"})
	r.size = image.Pt(width, int(paneHeader))
	sv, _ := u.model.sessionViewOf("s1")
	sv.Label, sv.role, sv.look = label, role, "forge"
	lt := layoutTab{ID: "l", Focus: "s1", Root: &paneNode{Session: "s1"}}
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			u.paneHeader(gtx, th, stageView{hasLayout: true, layout: lt, panes: u.model.viewsOf(lt.sessions(), time.Now())}, sv, true, false)
			return D{Size: gtx.Constraints.Max}
		})
	}
	r.settle(t)
	return r
}

const longName = "Retry the Windows run of the release job"

func TestANarrowPaneHeaderKeepsTheNameAndDropsTheDelegatesFirst(t *testing.T) {
	chip := i18n.T("layouts.delegates.showBeside", i18n.Args{"count": 1})
	if r := narrowHeader(t, 900, longName, ""); !r.shows(chip) {
		t.Fatalf("a wide header lost the delegates chip:\n%s", r.drawn())
	}
	for _, width := range []int{260, 300, 360, 480} {
		r := narrowHeader(t, width, longName, "")
		if r.shows(chip) {
			t.Errorf("%d wide: the delegates chip stayed while the name is cut", width)
		}
		var name image.Rectangle
		for _, n := range r.nodes() {
			if n.Desc.Label == longName {
				name = n.Desc.Bounds
			}
		}
		selector := r.at(t, i18n.T("chat.switch.gui"))
		button, ok := r.smallestClickAt(image.Pt(int(selector.X), int(selector.Y)))
		if !ok {
			t.Fatalf("%d wide: no selector", width)
		}
		if name.Dx() < int(minNameRoom) || name.Max.X+int(ui.Space(2)) > button.Min.X {
			t.Errorf("%d wide: the name at %v, the selector from %d: want %d of name at least and 8 clear", width, name, button.Min.X, int(minNameRoom))
		}
	}
}

func TestANarrowPaneHeaderDropsTheRoleBeforeItCutsTheName(t *testing.T) {
	const name, role = "Forge", "Clears the merge queue"
	for _, width := range []int{260, 300, 340, 600} {
		r := narrowHeader(t, width, name, role)
		natural := textWidth(rigMetric(r), r.theme.Text(ui.TextSM, name).Weight(font.SemiBold))
		for _, n := range r.nodes() {
			if n.Desc.Label == name && n.Desc.Bounds.Dx() < natural {
				t.Errorf("%d wide: the name has %d of its %d", width, n.Desc.Bounds.Dx(), natural)
			}
		}
		if width == 600 && !r.shows(role) {
			t.Errorf("%d wide: the role is gone with room for both", width)
		}
	}
}

// rigMetric is a context to measure text in the rig's pixels.
func rigMetric(r *frameRig) C {
	return C{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(r.size)}
}
