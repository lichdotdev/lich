package main

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/ui"
)

// resolverRig is the conflict resolver on screen, with a menu laid out after
// it as the topbar's are, and whether it asked to close.
func resolverRig(t *testing.T) (*frameRig, *conflictResolver, *ui.MenuState, *bool) {
	t.Helper()
	res, err := newConflictResolver("f.txt", conflictFixture(), fonts.SystemMono, 13)
	if err != nil {
		t.Fatal(err)
	}
	p := &reviewPanel{root: new(ui.Root)}
	menu, closed := new(ui.MenuState), new(bool)
	r := newFrameRig(rigWindow, func(gtx C, th *ui.Theme) {
		th.Overlays.Frame()
		p.root.Layout(gtx, func(gtx C) D {
			g := gtx
			g.Constraints = layout.Exact(gtx.Constraints.Max)
			*closed = res.layout(g, th, p) || *closed
			th.ContextMenu(p.root, menu, []ui.MenuEntry{{Label: "Rename"}}).Layout(gtx, func(C) D { return D{} })
			return D{Size: gtx.Constraints.Max}
		})
	})
	r.theme.Overlays = &ui.OverlayCount{}
	r.frame()
	r.frame()
	return r, res, menu, closed
}

func pressEscape(r *frameRig) {
	r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	r.frame()
	r.frame()
}

func TestEscapeWithAMenuOpenLeavesTheConflictOpen(t *testing.T) {
	r, _, menu, closed := resolverRig(t)
	menu.OpenAt(image.Pt(20, 20))
	r.frame()
	r.frame()
	pressEscape(r)
	if *closed {
		t.Error("Escape closed the conflict under an open menu")
	}
	if menu.Opened() {
		t.Error("Escape left the menu open")
	}
}

func TestEscapeWithSeveralCursorsGoesBackToOne(t *testing.T) {
	r, res, _, closed := resolverRig(t)
	two := godemirror.NewSelection([]godemirror.SelectionRange{
		godemirror.SingleSelection(0, 0).Main(), godemirror.SingleSelection(2, 2).Main(),
	}, 0)
	if err := res.result.Dispatch(godemirror.TransactionSpec{Selection: two}); err != nil {
		t.Fatal(err)
	}
	r.frame()
	r.frame()
	pressEscape(r)
	if *closed {
		t.Error("Escape closed the conflict instead of going back to one cursor")
	}
	if n := len(res.result.State().Selection().Ranges()); n != 1 {
		t.Errorf("Escape left %d cursors, want 1", n)
	}
	pressEscape(r)
	if !*closed {
		t.Error("Escape with one cursor no longer closes the conflict")
	}
}

// Several cursors the keys are not on do not hold Escape back.
func TestEscapeFromASideClosesWithSeveralCursorsInTheResult(t *testing.T) {
	r, res, _, closed := resolverRig(t)
	two := godemirror.NewSelection([]godemirror.SelectionRange{
		godemirror.SingleSelection(0, 0).Main(), godemirror.SingleSelection(2, 2).Main(),
	}, 0)
	if err := res.result.Dispatch(godemirror.TransactionSpec{Selection: two}); err != nil {
		t.Fatal(err)
	}
	r.frame()
	r.click(t, f32.Pt(150, 160))
	pressEscape(r)
	if !*closed {
		t.Error("Escape from a side left the conflict open")
	}
}
