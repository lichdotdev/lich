package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
)

// DropdownPanelState is a DropdownPanel's open state, owned by the caller like a
// MenuState.
type DropdownPanelState struct {
	open     bool
	focus    bool
	origin   image.Point
	anchor   image.Rectangle
	trigger  struct{ _ byte }
	backdrop popupBackdrop
	panel    menuLevel // only its shown time, for the animate-in
	// scroll holds the content of a panel taller than the room it has, when the
	// content did not keep to the height it was given.
	scroll widget.List
	box    image.Rectangle
	byKeys bool
}

// Box is where the panel last stood, in window coordinates: empty until it has
// been drawn.
func (s *DropdownPanelState) Box() image.Rectangle { return s.box }

// Opened reports whether the panel is showing.
func (s *DropdownPanelState) Opened() bool { return s.open }

// OpenAtPointer opens a panel whose Layout sits at the window's origin where
// the pointer is, for a panel asked for by something other than its trigger.
func (s *DropdownPanelState) OpenAtPointer(root *Root) { s.OpenAt(root.pointer.Round()) }

// OpenAt opens a panel whose Layout sits at the window's origin under at, as
// OpenAtPointer does: a still frame of it for -shot, which has no pointer.
func (s *DropdownPanelState) OpenAt(at image.Point) {
	s.open, s.focus, s.origin = true, true, image.Point{}
	s.anchor = image.Rectangle{Min: at, Max: at}
	s.panel = menuLevel{}
}

// OpenFromKeys asks for the panel under its trigger on the next Layout, for a
// trigger the keyboard activated: Layout opens it on a press alone. On a panel
// already open it does nothing.
func (s *DropdownPanelState) OpenFromKeys() { s.byKeys = true }

// openUnder opens the panel on a trigger of size standing at origin in the
// window.
func (s *DropdownPanelState) openUnder(origin, size image.Point) {
	s.open, s.focus, s.origin = true, true, origin
	s.anchor = image.Rectangle{Min: origin, Max: origin.Add(size)}
	s.panel = menuLevel{}
}

// FocusTag holds the focus of an open panel that nothing else has taken.
func (s *DropdownPanelState) FocusTag() event.Tag { return &s.backdrop }

// Close hides the panel, as a row of its content does once chosen.
func (s *DropdownPanelState) Close() { s.open = false }

// DropdownPanelStyle is a DropdownMenuContent whose rows the caller draws: the
// same trigger, surface, placement and dismissal as DropdownMenu, for rows a
// MenuEntry cannot say (two lines, a control of their own). Content lays the
// rows out on the popover, inside its p-1, Width wide.
type DropdownPanelStyle struct {
	Root    *Root
	State   *DropdownPanelState
	Width   unit.Dp
	Content func(gtx C, th *Theme) D
	// AlignEnd lines the panel's right edge up with the trigger's
	// (align="end"); the default is its left edge.
	AlignEnd bool
	// MaxHeight caps the panel's height, 0 for the room it has alone. Either
	// way Content is laid out with the height it may take as its maximum, and
	// scrolls inside it if it asks for more.
	MaxHeight unit.Dp
	over      event.Tag
	above     bool
	beside    bool
	span      bool
	centered  bool
	radius    unit.Dp
	theme     *Theme
}

// Rounded rounds the panel's corners by r, RadiusXL unless set.
func (p DropdownPanelStyle) Rounded(r unit.Dp) DropdownPanelStyle { p.radius = r; return p }

// Above makes the panel prefer the room above its trigger to the room below.
func (p DropdownPanelStyle) Above() DropdownPanelStyle { p.above = true; return p }

// OverBox opens the panel over the box whose top left corner holds box, on its
// left edge, whatever the trigger's place in it.
func (p DropdownPanelStyle) OverBox(box event.Tag) DropdownPanelStyle { p.over = box; return p }

// Centered centres the panel on its trigger, for one centred in its column.
func (p DropdownPanelStyle) Centered() DropdownPanelStyle { p.centered = true; return p }

// Beside opens the panel to the right of its trigger, their bottoms level, for
// a trigger in the column at the window's left, which a panel above it covers.
func (p DropdownPanelStyle) Beside() DropdownPanelStyle { p.beside = true; return p }

// Spanning makes the panel as wide as its trigger, on the same left and right
// edges and following it as it resizes; Width is then ignored.
func (p DropdownPanelStyle) Spanning() DropdownPanelStyle { p.span = true; return p }

func (th *Theme) DropdownPanel(root *Root, state *DropdownPanelState, width unit.Dp, content func(gtx C, th *Theme) D) DropdownPanelStyle {
	return DropdownPanelStyle{Root: root, State: state, Width: width, Content: content, radius: RadiusXL, theme: th.Floating()}
}

// Layout lays out trigger, and the panel when open, which a press on the
// trigger opens and a press outside it or Escape closes.
func (p DropdownPanelStyle) Layout(gtx C, trigger layout.Widget) D {
	s := p.State
	dims := menuLayoutTrigger(gtx, &s.trigger, func(gtx C) D { return hand(gtx, trigger) })
	if at, ok := menuTriggerPress(gtx, &s.trigger, pointer.ButtonPrimary); ok && !s.open {
		s.openUnder(p.Root.origin(at), dims.Size)
	}
	if s.byKeys && !s.open {
		if at, ok := gtx.Source.Origin(&s.trigger); ok {
			s.openUnder(at.Round(), dims.Size)
		}
	}
	s.byKeys = false
	if !s.open {
		return dims
	}
	if s.backdrop.pressed(gtx) || p.escaped(gtx, &s.backdrop) {
		s.open = false
		return dims
	}
	p.theme.Overlays.count()
	p.Root.menus++
	macro := op.Record(gtx.Ops)
	p.overlay(gtx)
	op.Defer(gtx.Ops, macro.Stop())
	return dims
}

// escaped reports an Escape pressed with the focus on focus, or anywhere when
// that is nil.
func (p DropdownPanelStyle) escaped(gtx C, focus event.Tag) bool {
	escaped := false
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &p.State.backdrop}, key.Filter{Focus: focus, Name: key.NameEscape})
		if !ok {
			return escaped
		}
		p.theme.Overlays.Took(gtx, ev)
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			escaped = true
		}
	}
}

// overlay runs deferred, in window coordinates: the modal backdrop, then the
// panel below the trigger.
func (p DropdownPanelStyle) overlay(gtx C) {
	s := p.State
	defer op.Offset(s.origin.Mul(-1)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Max: p.Root.window}
	s.backdrop.layout(gtx, p.Root.window)
	// Nobody holds the focus once a dialog over the panel took it and closed.
	if s.focus || gtx.Focused(nil) {
		gtx.Execute(key.FocusCmd{Tag: &s.backdrop})
		s.focus = false
	}
	if p.span {
		p.Width = gtx.Metric.PxToDp(s.anchor.Dx())
	}
	core := menuCore{th: p.theme}
	on := p.theme.On(p.theme.Popover)
	place := dropdownGeometry.root
	if p.above {
		place.side = SideTop
	}
	if p.centered {
		place.align = alignCenter
	}
	if p.beside {
		place.side, place.sideOffset = SideRight, Space(2)
	}
	window := image.Rectangle{Max: p.Root.window}
	maxH := p.Root.window.Y
	if p.MaxHeight > 0 {
		maxH = min(maxH, gtx.Dp(p.MaxHeight))
	}
	size, call := p.measure(gtx, core, on, maxH)
	place, anchor := p.place(gtx, place, size)
	// A panel taller than the room on its side is laid out again in what the
	// room is, so its content holds to it, never moved over the trigger.
	if lim := place.limit(gtx, anchor, size, window); size.Y > lim.Y {
		size, call = p.measure(gtx, core, on, min(maxH, lim.Y))
	}
	if p.escaped(gtx, nil) {
		// Asked once the content has been: a field of it that answers Escape,
		// or a menu open in it, takes its own first.
		s.open = false
		p.Root.menus--
	}
	place, anchor = p.place(gtx, place, size)
	box, side := place.box(gtx, anchor, size, window)
	s.box = box
	area := clip.Rect(box).Push(gtx.Ops)
	event.Op(gtx.Ops, &s.panel)
	area.Pop()
	defer op.Offset(box.Min).Push(gtx.Ops).Pop()
	enter, motion := menuEnter(gtx, &s.panel, side, s.anchor.Min.Sub(box.Min), size)
	defer enter()
	p.Root.popups = append(p.Root.popups, menuCover(gtx, motion, box.Min, size, p.radius))
	call.Add(gtx.Ops)
}

// place is where a panel of size goes: by its trigger, or over the box.
func (p DropdownPanelStyle) place(gtx C, place popupPlace, size image.Point) (popupPlace, image.Rectangle) {
	anchor := p.anchor(size)
	if p.over == nil {
		return place, anchor
	}
	place, anchor, corner := place.over(gtx, p.over, anchor)
	anchor.Min.X = corner.X
	return place, anchor
}

// anchor is the trigger's box, its start moved so that a panel of size ends
// level with it where the panel is aligned that way.
func (p DropdownPanelStyle) anchor(size image.Point) image.Rectangle {
	a := p.State.anchor
	if p.AlignEnd {
		a.Min.X = a.Max.X - size.X
	}
	if p.beside {
		a.Min.Y = a.Max.Y - size.Y
	}
	return a
}

// measure records the panel, no taller than maxH, and answers its size.
func (p DropdownPanelStyle) measure(gtx C, core menuCore, on *Theme, maxH int) (image.Point, op.CallOp) {
	s := p.State
	macro := op.Record(gtx.Ops)
	size := p.panel(gtx, core, on, maxH)
	if !s.open {
		// A row closed the panel while it was drawn, open, in this frame.
		gtx.Execute(op.InvalidateCmd{})
	}
	return size, macro.Stop()
}

// panel draws the surface and the content in it, and answers its size. The
// content gets maxH less the padding as its height; one that is taller anyway
// is put in a scroll area.
func (p DropdownPanelStyle) panel(gtx C, core menuCore, on *Theme, maxH int) image.Point {
	pad := gtx.Dp(menuPanelPad)
	inner := gtx
	inner.Constraints = layout.Exact(image.Pt(gtx.Dp(p.Width)-2*pad, 0))
	inner.Constraints.Max.Y = max(maxH-2*pad, 0)
	macro := op.Record(gtx.Ops)
	d := p.Content(inner, on)
	content := macro.Stop()
	if d.Size.Y > inner.Constraints.Max.Y {
		p.State.scroll.Axis = layout.Vertical
		macro = op.Record(gtx.Ops)
		d = on.ThinScrollArea(&p.State.scroll).Layout(inner, 1, func(gtx C, _ int) D { return p.Content(gtx, on) })
		content = macro.Stop()
	}
	size := image.Pt(gtx.Dp(p.Width), d.Size.Y+2*pad)
	core.drawSurface(gtx, size, p.radius)
	defer op.Offset(image.Pt(pad, pad)).Push(gtx.Ops).Pop()
	content.Add(gtx.Ops)
	return size
}

// PopoverPanel draws content on the surface a DropdownPanel draws, inside its
// p-1, as wide as the room it is given: for a panel with no trigger that
// takes no focus, as a list over a field that keeps the keyboard. The caller
// places it.
func (th *Theme) PopoverPanel(gtx C, content func(gtx C, th *Theme) D) D {
	pad := gtx.Dp(menuPanelPad)
	inner := gtx
	inner.Constraints = layout.Exact(image.Pt(max(gtx.Constraints.Max.X-2*pad, 0), 0))
	inner.Constraints.Max.Y = max(gtx.Constraints.Max.Y-2*pad, 0)
	macro := op.Record(gtx.Ops)
	d := content(inner, th.On(th.Popover))
	call := macro.Stop()
	size := image.Pt(gtx.Constraints.Max.X, d.Size.Y+2*pad)
	th.floatSurface(gtx, size, RadiusXL)
	defer op.Offset(image.Pt(pad, pad)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return D{Size: size}
}
