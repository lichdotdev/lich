package main

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/extension"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// dockPeek is the dock off the stage brought out over it, from the window's
// right edge, the header's button or the hotkey. Like the sidebar's peek, it
// keeps the terminal at its width.
type dockPeek struct {
	panelPeek
	slide dockSlide
	edge  windowEdge
	panel hoverArea
	// stage is the pointer on the stage beside the dock: back there from
	// out of the window, it is no longer on its way to the dock.
	stage hoverArea
	// tab is the tab the dock was on last frame: a tab opened from anywhere
	// (a balloon, a hotkey, a path's Ctrl+click) brings a collapsed dock out.
	tab dockTab
	// box is where the dock floats this frame, in window pixels, empty
	// while it does not.
	box image.Rectangle
	// pinned is a dock brought out by the header's button or the hotkey: the
	// pointer leaving it does not send it back.
	pinned bool
	// press is the tag of the presses on the stage under the dock, which let it
	// go.
	press bool
	// file is the file on the stage last frame: one opened takes the dock out
	// of its way.
	file editorRef
}

// close sends the peek back.
func (p *dockPeek) close() {
	p.dismiss()
	p.pinned = false
}

// takePresses lays over r, the stage under a pinned dock, an area that keeps
// the pointer from it: a press there only sends the dock back. A dock not
// pinned goes by itself, and the stage keeps its presses.
func (p *dockPeek) takePresses(gtx C, r image.Rectangle) {
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &p.press)
}

// windowEdge is the strip at the window's right edge that brings the
// collapsed dock out the moment the pointer touches it. out is the pointer
// gone out of the window across it, which counts as still on it.
type windowEdge struct {
	over, out bool
	strip     image.Rectangle
}

// read takes the strip's events, and reports whether the pointer touched it
// since the last frame, even if it went on past it within the same frame.
func (e *windowEdge) read(gtx C) (touched bool) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: e, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			return touched
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		e.over = pe.Kind == pointer.Enter
		touched = touched || e.over
		// Out of the window, the pointer's last place is still on the strip;
		// onto the stage or the dock, it is left of it.
		e.out = pe.Kind == pointer.Leave && pe.Position.X >= float32(e.strip.Min.X)
	}
}

// watch lays the strip over r, letting every event through to what is under
// it.
func (e *windowEdge) watch(gtx C, r image.Rectangle) {
	e.strip = r
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, e)
}

// off is whether the dock does not stand beside the terminal: collapsed by the
// person, or with no room there.
func (d *dock) off() bool { return d.collapsed || d.narrow }

// visible is whether the dock is on screen: beside the terminal, full screen,
// or out over the stage.
func (d *dock) visible() bool {
	return d.tab != dockClosed && (!d.off() || d.fullscreen || d.peek.shown)
}

// fit gives the dock what a conversation paneMinWidth wide leaves of room px,
// the stage row less its gutter. Widened back, it stands as it was.
func (d *dock) fit(gtx C, room int) {
	was := d.narrow
	d.limit = room - gtx.Dp(paneMinWidth)
	d.narrow = !d.fullscreen && d.limit < gtx.Dp(unit.Dp(d.minRem*remDp))
	if was && !d.narrow && !d.collapsed {
		d.peek.panelPeek, d.peek.pinned, d.peek.box = panelPeek{}, false, image.Rectangle{}
		d.peek.slide.snap(false)
	}
	if !d.off() {
		// the tab the dock stands on is no news to the peek once it leaves
		d.peek.tab = d.tab
	}
}

// column is the dock's width beside the terminal this frame.
func (d *dock) column(gtx C) int { return min(d.width(gtx), max(d.limit, 0)) }

// pin brings the dock out over the stage, to stay.
func (d *dock) pin() {
	d.peek.hold()
	d.peek.pinned = true
}

// toggle is the dock's own button and its hotkey: it collapses the dock or
// stands it back, and in a narrow window, where it cannot stand, brings it out
// over the stage or sends it back.
func (d *dock) toggle() {
	switch {
	case !d.narrow:
		d.setCollapsed(!d.collapsed)
	case d.peek.shown:
		d.peek.close()
	default:
		d.pin()
	}
}

// letGo reads what sends a pinned dock back, before the stage can take it: a
// press on what it leaves in sight, or Escape unless a field or a menu of the
// dock's has it, or taken says one over it does.
func (d *dock) letGo(gtx C, th *ui.Theme, root *ui.Root, taken bool) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.peek.press, Kinds: pointer.Press})
		if !ok {
			break
		}
		if _, press := ev.(pointer.Event); press && d.peek.pinned {
			d.peek.close()
		}
	}
	for d.peek.pinned && !taken && !root.MenuOpen() && !d.holdsKeys(gtx) {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			return
		}
		th.Overlays.Took(gtx, ev)
		if e, isKey := ev.(key.Event); isKey && e.State == key.Press {
			d.peek.close()
		}
	}
}

// dockOffer is the header's button that brings the dock off the stage out over
// it, gap after what stands before it, nothing while the dock stands beside it.
func (u *window) dockOffer(gtx C, th *ui.Theme, gap unit.Dp) D {
	d := u.dock
	if d == nil || !d.offer {
		return D{}
	}
	return layout.Inset{Left: gap}.Layout(gtx, th.IconAction(&u.root, &d.over, icDockOver, i18n.T("dock.rightDock.expandPanel"), d.peek.shown).Layout)
}

// bringOut brings a dock off the stage out until the pointer has been in it.
func (d *dock) bringOut() {
	if d.off() {
		d.peek.hold()
	}
}

// setCollapsed takes the dock off the stage, or puts it back. Put back from
// out over the stage, it is already where it stands, so it lands without a
// slide.
func (d *dock) setCollapsed(collapsed bool) {
	d.collapsed, d.saveCollapsed, d.peek.tab = collapsed, true, d.tab
	if !collapsed && d.peek.slide.shown > 0 {
		d.slide.snap(true)
	}
	d.peek.panelPeek, d.peek.pinned = panelPeek{}, false
	d.peek.slide.snap(false)
}

// show opens the dock on t from anywhere but its own tabs: a balloon, a
// hotkey, a path's Ctrl+click, the Git panel. A dock off the stage comes out.
func (d *dock) show(t dockTab) {
	d.tab = t
	d.bringOut()
}

// docked is whether the dock stands beside the terminal this frame, or
// covers it in full screen.
func (d *dock) docked(home bool) bool {
	return d.tab != dockClosed && !home && (!d.off() || d.fullscreen)
}

// dockPeek draws the dock off the stage out over the stage row, whose size
// gtx holds, while it has a tab to show.
func (u *window) dockPeek(gtx C, v stageView) error {
	d := u.dock
	p := &d.peek
	p.box = image.Rectangle{}
	file := u.model.editorFileShown()
	if file != p.file && file != (editorRef{}) {
		p.close()
	}
	p.file = file
	if d.tab == dockClosed || v.noProject || v.hasConsole || !d.off() || d.fullscreen {
		p.panelPeek, p.edge, p.panel, p.stage, p.tab, p.pinned = panelPeek{}, windowEdge{}, hoverArea{}, hoverArea{}, d.tab, false
		p.slide.snap(false)
		return nil
	}
	if d.tab != p.tab {
		d.bringOut()
	}
	p.tab = d.tab
	touched := p.edge.read(gtx)
	p.panel.read(gtx)
	p.stage.read(gtx)
	if p.stage.over || p.panel.over {
		p.edge.out = false
	}
	p.point(gtx.Now, p.edge.over || p.edge.out || p.panel.over)
	if touched || p.edge.over || p.edge.out {
		// The window's edge is a place you throw the pointer at, not one it
		// crosses on its way: it brings the dock out at once.
		p.openNow(gtx.Now)
	}
	_, commenting := u.comments.edited()
	if wake := p.update(gtx.Now, p.pinned || d.holdsKeys(gtx) || d.resize.Dragging() || commenting); !wake.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: wake})
	}
	size := gtx.Constraints.Max
	if p.pinned {
		// under the stage's and the edge's watches, which pass on to it
		p.takePresses(gtx, image.Rectangle{Max: size})
	}
	p.stage.watch(gtx, image.Rectangle{Max: size})
	// The edge is the gutter between the stage and the window's right edge,
	// where the pointer lands when it is thrown to the side.
	p.edge.watch(gtx, image.Rect(size.X, 0, size.X+gtx.Dp(gutter), size.Y))
	share := p.slide.at(gtx, p.shown)
	if share == 0 {
		return nil
	}
	// It slides in as the expanded dock does (stageRow), over the stage
	// rather than beside it.
	// the strip left in sight wins over the dock's own narrowest
	w := max(min(d.width(gtx), size.X-gtx.Dp(dockOverStrip)), 0)
	x := size.X - int(share*float32(w+gtx.Dp(gutter))) + gtx.Dp(gutter)
	p.box = image.Rectangle{Min: image.Pt(x, 0), Max: image.Pt(max(min(x+w, size.X), x), size.Y)}.Add(u.islandAt)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(x, 0)).Push(gtx.Ops).Pop()
	// floating over the stage, the island stands at the menus' elevation
	ui.ElevationMid.Paint(gtx, u.theme, image.Pt(w, size.Y), gtx.Dp(ui.RadiusIsland))
	// The panel's own area takes the pointer from the terminal under it, and
	// reads it over everything the dock draws.
	area := clip.UniformRRect(image.Rectangle{Max: image.Pt(w, size.Y)}, gtx.Dp(ui.RadiusIsland)).Push(gtx.Ops)
	event.Op(gtx.Ops, &p.panel)
	gtx.Constraints = layout.Exact(image.Pt(w, size.Y))
	if share < 1 {
		// A moving panel takes no input; the slide asked for its frames.
		gtx = gtx.Disabled()
	}
	d.floating = true
	err := u.layoutDock(gtx, v)
	d.floating = false
	peekEdge(gtx, u.theme, image.Pt(w, size.Y))
	area.Pop()
	return err
}

// layoutDock lays the dock out in gtx.Constraints.Max and keeps what it
// asked for: a width to store, an extension's action.
func (u *window) layoutDock(gtx C, v stageView) error {
	in := dockInput{sessionID: v.in.sessionID, inject: u.injector(v.in.sessionID), submit: u.terms.submitter(v.in.sessionID), checkout: v.in.path, git: v.in.git, isGit: v.in.isGit, fileOpen: v.hasEditor, code: u.code, placed: placedIn(v.in.placed, extension.PlaceDock)}
	save, err := u.dock.layout(gtx, u.theme, &u.root, in)
	u.applyExtension(u.dock.takeExtensionAction())
	if save {
		rem := u.dock.widthRem
		go func() { u.logErr("dock width", saveDockWidth(u.ctx, u.client, rem)) }()
	}
	return err
}

// dockOverStrip is the least of the conversation a dock out over the stage
// leaves in sight, to see where it is and press to send the dock back.
const dockOverStrip = unit.Dp(64)
