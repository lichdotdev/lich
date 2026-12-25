package main

import (
	"errors"
	"image"
	"image/color"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/gioterm"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// A layout on the stage: its tree of panes, each an island of its own holding
// a session's terminal under a header naming it, with draggable gaps between
// them.

// The smallest pane a split leaves. 480dp is 51 columns at the default 13sp,
// where Claude Code's and Codex's dialogs still wrap cleanly (measured
// 2026-10-17); a larger terminal font holds fewer.
var (
	paneMinWidth  = unit.Dp(480)
	paneMinHeight = unit.Dp(180)
	paneHeader    = sessionBandHeight
	paneRadius    = ui.RadiusIsland
	// paneDim is how far an unfocused pane's terminal fades into its own
	// ground, so the one that takes the keys reads first. Gio blends it in
	// linear light, where the same veil hides far more of dark text on a light
	// ground: paneDimLight leaves a reply 80% of its strength there.
	paneDim      = float32(0.35)
	paneDimLight = float32(0.06)
	// lightPaneGround is the luminance past which a pane's ground is light.
	lightPaneGround = 0.4
)

// paneVeil is what fades an unfocused pane standing on bg.
func paneVeil(bg color.NRGBA) color.NRGBA {
	if luminance(bg) > lightPaneGround {
		return ui.Alpha(bg, paneDimLight)
	}
	return ui.Alpha(bg, paneDim)
}

var (
	icPaneZoom    = icons.Lucide("maximize-2")
	icPaneUnzoom  = icons.Lucide("minimize-2")
	icPaneUnsplit = icons.Lucide("x")
)

// paneUI is one pane's widgets, kept across frames by session id.
type paneUI struct {
	zoom, unsplit   ui.IconActionState
	chip, delegates ui.Clickable
	delegatesTip    ui.Tooltip
}

// layoutStage is the window's state for the layout on screen.
type layoutStage struct {
	panes    map[string]*paneUI
	dividers map[string]*ui.SplitPane
	// metric is the stage's, which the smallest pane is measured in.
	metric  unit.Metric
	move    moveConfirm
	pointer dragPointer
	// focus, zoom and unsplit are what this frame's clicks asked of a pane;
	// drop is a pane dragged by its header onto a drop zone.
	focus, unsplit string
	zoom           bool
	drop           ui.SortDrop
	// switchTab is a strip tab something carried rested on, to bring on
	// screen.
	switchTab string
	// delegates is the session whose delegates chip was clicked.
	delegates string
	// sort drags the panes by their headers, over the sidebar's carry.
	sort   ui.Sortable
	motion paneMotion
}

func (s *layoutStage) pane(id string) *paneUI {
	if s.panes == nil {
		s.panes = map[string]*paneUI{}
	}
	p, ok := s.panes[id]
	if !ok {
		p = new(paneUI)
		s.panes[id] = p
	}
	return p
}

func (s *layoutStage) divider(key string) *ui.SplitPane {
	if s.dividers == nil {
		s.dividers = map[string]*ui.SplitPane{}
	}
	d, ok := s.dividers[key]
	if !ok {
		d = &ui.SplitPane{MinRatio: ratioMin, MaxRatio: ratioMax}
		s.dividers[key] = d
	}
	return d
}

// layoutPanes draws the layout on screen over the stage's area, its panes
// running to the stage's edges and stopping over the balloons' band.
func (u *window) layoutPanes(gtx C, v stageView) error {
	st := &u.layoutStage
	st.metric = gtx.Metric
	st.sort.Carry = &u.sidebar.carry
	// The drop comes from readDragPointer, which knows the zone under the
	// pointer; the Sortable only carries the pane.
	st.sort.Update(gtx)
	lt := v.layout
	root := lt.Root
	if lt.Zoomed {
		root = &paneNode{Session: lt.Focus}
	}
	u.terms.onScreen(onScreenOf(root)...)
	in := image.Rectangle{Max: gtx.Constraints.Max}
	st.pointer.stage = in.Size()
	drawn := layoutTab{Root: root}
	st.motion.begin(gtx.Now, lt.Zoomed, drawn.panes())
	err := u.paneTree(gtx, v, root, "", in, len(lt.panes()) > 1)
	u.endPaneMotion(gtx)
	return err
}

func onScreenOf(n *paneNode) []string {
	t := layoutTab{Root: n}
	return t.sessions()
}

// paneTree draws node n into r. path names the node for its divider: "" the
// root, then one digit per step, 0 first and 1 second.
func (u *window) paneTree(gtx C, v stageView, n *paneNode, path string, r image.Rectangle, several bool) error {
	if n.leaf() {
		return u.paneLeaf(gtx, n.Session, r, func() error {
			if owner, page := browserOwner(n.Session); page {
				u.browserPaneAt(gtx, v, owner, r, u.atCorner(r))
				return nil
			}
			return u.paneAt(gtx, v, n.Session, r, several)
		})
	}
	d := u.layoutStage.divider(v.layout.ID + "/" + path)
	axis := paneAxis(n)
	minFirst, minSecond := splitMins(gtx, n)
	first, second, gap := d.Rects(r, axis, n.Ratio, gtx.Dp(gutter), minFirst, minSecond)
	if err := u.paneTree(gtx, v, n.First, path+"0", first, several); err != nil {
		return err
	}
	if err := u.paneTree(gtx, v, n.Second, path+"1", second, several); err != nil {
		return err
	}
	if ratio, released := d.Divider(gtx, r, gap, axis, n.Ratio); released {
		u.model.setRatio(v.layout.ID, pathSteps(path), ratio)
	}
	return nil
}

func paneAxis(n *paneNode) layout.Axis {
	if n.Axis == splitRow {
		return layout.Horizontal
	}
	return layout.Vertical
}

// splitMins is the smallest size n's two sides keep along its axis.
func splitMins(gtx C, n *paneNode) (first, second int) {
	g := gtx.Dp(gutter)
	fw, fh := minSize(n.First, gtx.Dp(paneMinWidth), gtx.Dp(paneMinHeight), g)
	sw, sh := minSize(n.Second, gtx.Dp(paneMinWidth), gtx.Dp(paneMinHeight), g)
	if n.Axis == splitRow {
		return fw, sw
	}
	return fh, sh
}

func pathSteps(path string) []bool {
	steps := make([]bool, len(path))
	for i := range path {
		steps[i] = path[i] == '1'
	}
	return steps
}

// atCorner is whether the pane in r is the stage's top right one, which holds
// the stage's own button.
func (u *window) atCorner(r image.Rectangle) bool {
	return r.Min.Y == 0 && r.Max.X == u.layoutStage.pointer.stage.X
}

// paneAt draws session id's pane in r: its header, its terminal, and with
// more than one pane the fade of the unfocused ones.
func (u *window) paneAt(gtx C, v stageView, id string, r image.Rectangle, several bool) error {
	sv, ok := v.panes[id]
	if !ok {
		return nil
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	size := r.Size()
	rr := gtx.Dp(paneRadius)
	focused := id == v.layout.Focus
	bg := u.terms.backgroundOf(id)
	if bg.A == 0 {
		bg = u.theme.Sidebar
	}
	shape := clip.UniformRRect(image.Rectangle{Max: size}, rr)
	paint.FillShape(gtx.Ops, bg, shape.Op(gtx.Ops))
	area := shape.Push(gtx.Ops)
	head, foot := gtx.Dp(paneHeader), u.paneBand(gtx, v, sv)
	u.backdrop(gtx, id, size, bg, head)
	on := u.theme.Grounded(bg)
	header := gtx
	header.Constraints = layout.Exact(image.Pt(size.X, head))
	u.layoutStage.sort.Item(header, id, func(gtx C) D {
		// the top right pane holds the stage's own button
		u.paneHeader(gtx, on, v, sv, focused, u.atCorner(r))
		return D{Size: gtx.Constraints.Max}
	}, nil)
	body := gtx
	body.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-head-foot, 0)))
	off := op.Offset(image.Pt(0, head)).Push(gtx.Ops)
	err := u.content(body, sv, terminalInset(head, foot), focused && u.terminalTakesKeys(gtx))
	if several && !focused {
		paint.FillShape(gtx.Ops, paneVeil(bg), clip.Rect{Max: body.Constraints.Max}.Op())
	}
	off.Pop()
	if foot > 0 {
		u.paneFoot(gtx, on, sv)
	}
	// after the footer, which its veil covers
	over := op.Offset(image.Pt(0, head)).Push(gtx.Ops)
	u.paneDrop(body, on, sv, r.Min.Add(image.Pt(0, head)))
	over.Pop()
	u.paneFocusTarget(gtx, id)
	area.Pop()
	u.paneDropZones(gtx, id, image.Rectangle{Max: size}, r.Add(u.islandAt), false)
	u.theme.On(bg).IslandEdge(gtx, size, bg)
	return err
}

// paneFoot is the footer of a layout's pane, over its foot: the footer's own
// items for the session it follows, else what sv's checkout tells.
func (u *window) paneFoot(gtx C, th *ui.Theme, sv sessionView) {
	f := u.footer
	if sv.ID == f.shown.sessionID {
		f.layoutBalloons(gtx, th, gtx.Dp(balloonInset))
		return
	}
	f.sides(gtx, th, f.sessionInput(u.model, sv, f.shown.now), "@"+sv.ID, gtx.Dp(balloonInset))
}

// paneDrop takes a file dragged over the pane's terminal or chat, at at in
// the island; a chat shows the drag in its composer, not the hint.
func (u *window) paneDrop(gtx C, th *ui.Theme, sv sessionView, at image.Point) {
	if !u.terms.has(sv.ID) && sv.View != api.ViewChat {
		return
	}
	corner := u.islandAt.Add(at)
	u.drop.add(sv.ID, image.Rectangle{Min: corner, Max: corner.Add(gtx.Constraints.Max)})
	if sv.View != api.ViewChat && (u.drop.hinting(sv.ID) || *flagDropHint) {
		dropHintFor(th, sv.Label, sv.sandbox.Confined, u.model.hostOf(sv.ID)).Layout(gtx)
	}
}

// paneFocusTarget hears a press anywhere on the pane, passing it on to the
// terminal under it, and focuses the pane.
func (u *window) paneFocusTarget(gtx C, id string) {
	p := u.layoutStage.pane(id)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: p, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			u.layoutStage.focus = id
		}
	}
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, p)
}

// paneHeader is the pane's top row: the session's own header, as alone on
// the stage, led by its project in a layout of several, its name muted out
// of focus, then the delegates chip and the
// zoom and unsplit buttons, or while zoomed, the chip that tells what the
// zoom hides.
func (u *window) paneHeader(gtx C, th *ui.Theme, v stageView, sv sessionView, focused, corner bool) {
	p := u.layoutStage.pane(sv.ID)
	if p.zoom.Click.Clicked(gtx) || p.chip.Clicked(gtx) {
		u.layoutStage.focus, u.layoutStage.zoom = sv.ID, true
	}
	if p.unsplit.Click.Clicked(gtx) {
		u.layoutStage.unsplit = sv.ID
	}
	if p.delegates.Clicked(gtx) {
		u.layoutStage.delegates = sv.ID
	}
	ink := th.MutedForeground
	if focused {
		ink = th.Foreground
	}
	delegates := func(gtx C) D { return u.delegatesChip(gtx, th, v, sv, p) }
	u.sessionHeader(gtx, th, sv, v.projectNames[sv.projectID], sv.role, ink, delegates, func(gtx C) D {
		return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return u.paneButtons(gtx, th, v, sv, p) }),
				layout.Rigid(func(gtx C) D {
					if !corner {
						return D{}
					}
					return u.dockOffer(gtx, th, ui.Space(1))
				}),
			)
		})
	})
}

// paneButtons is the header's right end: zoom and unsplit, or the zoom chip.
func (u *window) paneButtons(gtx C, th *ui.Theme, v stageView, sv sessionView, p *paneUI) D {
	if v.layout.Zoomed {
		return p.chip.Layout(gtx, func(gtx C) D { return zoomChip(gtx, th, v) })
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.IconAction(&u.root, &p.zoom, icPaneZoom, i18n.T("layouts.pane.zoom"), false).Layout),
		ui.Gap(1),
		layout.Rigid(th.IconAction(&u.root, &p.unsplit, icPaneUnsplit, i18n.T("layouts.pane.unsplit"), false).Layout),
	)
}

// zoomChip names what the zoom hides: how many panes, and how many of them
// wait on the user.
func zoomChip(gtx C, th *ui.Theme, v stageView) D {
	hidden, waiting := 0, 0
	for _, id := range v.layout.sessions() {
		if id == v.layout.Focus {
			continue
		}
		hidden++
		if v.panes[id].status == statusWaiting {
			waiting++
		}
	}
	row := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return icPaneUnzoom.Layout(gtx, 12, th.MutedForeground) }),
		ui.Gap(1.5),
		layout.Rigid(th.Text(ui.TextXS, i18n.T("layouts.pane.hidden", i18n.Args{"count": hidden})).Muted().Layout),
	}
	if waiting > 0 {
		row = append(row, layout.Rigid(th.Text(ui.TextXS, " · ").Muted().Layout),
			layout.Rigid(th.Text(ui.TextXS, i18n.T("layouts.pane.waiting", i18n.Args{"count": waiting})).In(th.ToneWait).Layout))
	}
	return th.Pill(func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	}, ui.Space(2), ui.Space(2)).Layout(gtx)
}

// applyLayoutStage carries out what the frame's clicks asked of the panes.
func (u *window) applyLayoutStage() {
	st := &u.layoutStage
	focus, zoom, unsplit, drop := st.focus, st.zoom, st.unsplit, st.drop
	st.focus, st.zoom, st.unsplit, st.drop = "", false, "", ui.SortDrop{}
	if id := st.switchTab; id != "" {
		st.switchTab = ""
		// What is carried lands on the stage, which Pulls covers.
		u.pulls.hide()
		u.showStripTab(id)
		if carried := u.sidebar.carry.Carrying(); carried != "" {
			u.model.showOtherThan(u.ctx, carried)
		}
	}
	if drop.ID != "" {
		u.dropOnPane(drop.ID, drop.Over)
	}
	if id := st.delegates; id != "" {
		st.delegates = ""
		u.layDelegatesOut(id)
	}
	if focus != "" {
		u.model.focusPane(u.ctx, focus)
	}
	if zoom {
		u.model.toggleZoom()
	}
	if unsplit != "" {
		u.model.unsplit(u.ctx, unsplit)
	}
	if focus != "" || zoom || unsplit != "" {
		u.model.invalidate()
	}
}

// content shows session s's terminal, inside inset, or its chat
// over gtx's area, keys typing into it when it takes them.
func (u *window) content(gtx C, s sessionView, inset layout.Inset, keys bool) error {
	u.chats.look(s)
	if s.View == api.ViewChat {
		if a := u.chats.viewFade(gtx, s.ID); a < 1 {
			defer paint.PushOpacity(gtx.Ops, a).Pop()
		}
		u.chatScreen(gtx, s, keys)
		return nil
	}
	var err error
	inset.Layout(gtx, func(gtx C) D {
		size := gtx.Constraints.Max
		err = u.terminalContent(gtx, s, keys)
		return D{Size: size}
	})
	return err
}

// terminalContent is session s's terminal over gtx's area.
func (u *window) terminalContent(gtx C, s sessionView, keys bool) error {
	resume, ok := "", u.terms.has(s.ID)
	if !ok {
		resume, ok = u.gate.release(u.ctx, s)
	}
	if !ok {
		return nil
	}
	t, err := u.terms.show(u.ctx, gtx, s, resume)
	if err != nil {
		return err
	}
	if a := u.chats.viewFade(gtx, s.ID); a < 1 {
		defer paint.PushOpacity(gtx.Ops, a).Pop()
	}
	err = u.terms.layout(gtx, t, keys)
	u.backdrops.stirOf(s.ID).keep(gtx.Now, spins(s.status), t.typed, false)
	// A closed session frees its terminal off the frame goroutine; one shown
	// since is replaced on the next frame, which the window must survive.
	if errors.Is(err, gioterm.ErrClosed) {
		gtx.Execute(op.InvalidateCmd{})
		return nil
	}
	return err
}
