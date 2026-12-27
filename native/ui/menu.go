package ui

import (
	"image"
	"image/color"
	"slices"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui/icons"
)

// MenuEntryKind is the shadcn menu part an entry draws.
type MenuEntryKind uint8

const (
	MenuItem MenuEntryKind = iota
	MenuCheckboxItem
	MenuRadioItem
	MenuSubTrigger
	MenuLabel
	MenuSeparator
	// MenuSwatch is a color swatch cell of a grid submenu; Label is its Hint.
	MenuSwatch
)

// MenuEntry is one row of a DropdownMenu or ContextMenu. Variant is
// VariantDefault, VariantDestructive, or VariantSecondary for the raised row
// of a menu's main action.
type MenuEntry struct {
	Kind  MenuEntryKind
	Label string
	// Detail says more about an item, muted, in a column of its own past the
	// widest label of the panel that has one.
	Detail   string
	Icon     *icons.Icon
	Shortcut string
	// ShortcutDestructive draws the shortcut in the destructive color, for a
	// trailing note that is a warning.
	ShortcutDestructive bool
	// Lead is a mark of the caller's own, an avatar, drawn in the Icon's
	// place at the icon's size.
	Lead func(gtx C, size unit.Dp) D
	// Mark is a mark of the caller's own that takes the row's ink where it has
	// no color of its own: in the Icon's place, or, on a row that has an Icon,
	// at its end.
	Mark     func(gtx C, size unit.Dp, ink color.NRGBA) D
	Variant  Variant
	Inset    bool
	Disabled bool
	// Checked is the state a checkbox or radio item draws, or the current
	// swatch's outline.
	Checked bool
	// Sub is the submenu a MenuSubTrigger opens.
	Sub []MenuEntry
	// Columns lays a MenuSubTrigger's Sub out as a min-w-0 grid this many
	// cells wide; 0 is the usual column of rows.
	Columns int
	// Swatch is a MenuSwatch's color; the zero color is the theme option,
	// half accent and half background.
	Swatch color.NRGBA
	// OnClick runs when an item or radio item is chosen; an item closes the
	// menu first, a radio item keeps it open, as base-ui does. A sub trigger
	// with one runs it on a click or Enter, the default of what its submenu
	// lists, and leaves its submenu to hover and the right arrow.
	OnClick func()
	// OnCheckedChange runs with the new state when a checkbox item is
	// chosen; the menu stays open.
	OnCheckedChange func(checked bool)
	// Rainbow draws the label in the rainbow.
	Rainbow bool
	// Spot, when set, is handed a widget of the row's size laid at the row,
	// for a guided tour to point at it.
	Spot func(gtx C, row layout.Widget) D
}

func (e MenuEntry) actionable() bool {
	return !e.Disabled && e.Kind != MenuLabel && e.Kind != MenuSeparator
}

// MenuState is a menu's open state, owned by the caller like a
// Clickable.
type MenuState struct {
	open   bool
	focus  bool
	origin image.Point
	anchor image.Rectangle
	levels []*menuLevel
	// under puts the root panel below anchor, not beside it.
	under    bool
	trigger  struct{ _ byte }
	backdrop popupBackdrop
}

// menuLevel is one open panel: the root menu, then each open submenu.
type menuLevel struct {
	highlight int
	pressed   bool
	rows      []image.Rectangle
	// hints are a grid's per-cell tooltips.
	hints []Tooltip
	// shown is when the panel first drew, the start of its animate-in.
	shown time.Time
	// scroll is how far a panel taller than the room it has is scrolled, and
	// revealed the row last brought into view by the keyboard.
	scroll, revealed int
}

// Opened reports whether the menu is showing.
func (s *MenuState) Opened() bool { return s.open }

// Close hides the menu.
func (s *MenuState) Close() { s.open, s.levels = false, nil }

// OpenAt opens the menu as if the pointer had come to origin and walked path,
// a row per level with each submenu on it open: a still frame of a menu for
// -shot, which has no pointer to walk it.
func (s *MenuState) OpenAt(origin image.Point, path ...int) {
	s.menuOpen(image.Rectangle{Min: origin, Max: origin}, origin)
	for i, row := range path {
		s.levels[i].highlight = row
		if i < len(path)-1 {
			s.levels = append(s.levels, &menuLevel{highlight: -1})
		}
	}
}

// OpenAtPointer opens a menu whose Layout sits at the window's origin where the
// pointer is, for a menu asked for by something other than its trigger.
func (s *MenuState) OpenAtPointer(root *Root) {
	at := root.pointer.Round()
	s.menuOpen(image.Rectangle{Min: at, Max: at}, image.Point{})
}

// OpenUnder opens, as OpenAtPointer does, a menu below at, or above it where
// there is no room, starting where it starts, so what at holds stays readable.
func (s *MenuState) OpenUnder(at image.Rectangle) {
	s.menuOpen(at, image.Point{})
	s.under = true
}

// OpenFrom opens a ContextMenu as a right press at local, in the coordinates
// its Layout sits at, does: for a menu whose trigger cannot hold the presses
// of what it covers, as content drawn past the trigger's bounds.
func (s *MenuState) OpenFrom(root *Root, local f32.Point) {
	at := root.pointer.Round()
	s.menuOpen(image.Rectangle{Min: at, Max: at}, root.origin(local))
}

func (s *MenuState) menuOpen(anchor image.Rectangle, origin image.Point) {
	s.open, s.focus, s.anchor, s.origin, s.under = true, true, anchor, origin, false
	s.levels = []*menuLevel{{highlight: -1}}
}

// menuPrune drops the highlights and submenus that entries rebuilt since the
// last frame no longer have.
func (s *MenuState) menuPrune(entries []MenuEntry) {
	for k, lv := range s.levels {
		if lv.highlight >= len(entries) {
			lv.highlight = -1
		}
		if k+1 == len(s.levels) {
			return
		}
		if lv.highlight < 0 || entries[lv.highlight].Kind != MenuSubTrigger {
			s.levels = s.levels[:k+1]
			return
		}
		entries = entries[lv.highlight].Sub
	}
}

// menuGeometry is what differs between the dropdown and the context menu;
// every other class is shared.
type menuGeometry struct {
	minWidth, subMinWidth unit.Dp
	itemPadX, shortcutPL  unit.Dp
	root, sub             popupPlace
	// over, when set, is what the root panel opens over (DropdownMenu.OverBox).
	over event.Tag
}

const (
	menuSubGap          unit.Dp = 4  // between a submenu and its parent's edge
	menuLineSM          unit.Dp = 20 // text-sm's line-height, 1.25rem
	menuLineXS          unit.Dp = 16 // text-xs's, 1rem
	menuRingOpacity             = 0.07
	menuDestructiveFill         = 0.2 // dark:focus:bg-destructive/20
)

// The shares of Foreground a dark popover takes for the line between groups
// and for the raised row, the drawing's #333333, #242424 and, lit, #3d3d3d
// round #2e2e2e. Derived, so a theme file needs no token for them.
const (
	menuLineFill        = 0.108
	menuRaisedFill      = 0.04
	menuRaisedLitFill   = 0.085
	menuRaisedLitEdge   = 0.15
	menuRaisedLightEdge = 0.2
)

var (
	menuPanelPad = Space(1)
	// menuRowPadY round the 20px line makes the 26px row.
	menuRowPadY    = Space(0.75)
	menuRaisedPadY = Space(1.5) // 32 round the line
	menuRaisedGap  = Space(1)
	menuLinePadX   = Space(2)
	menuLinePadY   = Space(1)
	menuGap        = Space(2)
	// menuDetailGap is the room between the labels and their details.
	menuDetailGap = Space(6)
	menuIconSize  = Space(4)
	menuInsetPL   = Space(8)
	// menuRaisedMinWidth is a row of the drawing's 224 panel.
	menuRaisedMinWidth = unit.Dp(214)
	menuIndicatorRight = Space(2)
	menuChevron        = icons.Lucide("chevron-right")
	menuCheck          = icons.Lucide("check")
)

// box is a row's padding: px-2 unless the menu's geometry says otherwise,
// data-inset:pl-8 on top.
func (g *menuGeometry) box(e MenuEntry) (padL, padR, padY unit.Dp) {
	padL, padR, padY = Space(2), Space(2), menuRowPadY
	switch e.Kind {
	case MenuItem:
		padL, padR = g.itemPadX, g.itemPadX
	case MenuCheckboxItem, MenuRadioItem:
		padR = Space(8)
	}
	if e.Inset {
		padL = menuInsetPL
	}
	if e.Variant == VariantSecondary {
		padY = menuRaisedPadY
	}
	return padL, padR, padY
}

// menuCore is the behaviour and drawing both menus share; they differ only in
// how they open and in their geometry.
type menuCore struct {
	th      *Theme
	root    *Root
	s       *MenuState
	entries []MenuEntry
	geo     *menuGeometry
	// panel is th on the popover, for what the panels hold.
	panel *Theme
	// detailAt is where the panel being laid out starts its details.
	detailAt int
}

// menuLayoutTrigger lays out the trigger under an area of its own, the parent
// of the trigger's handlers, so the menu sees presses the trigger's own
// Clickable also takes.
func menuLayoutTrigger(gtx C, tag event.Tag, w layout.Widget) D {
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
	call.Add(gtx.Ops)
	return dims
}

// menuTriggerPress returns where, in the trigger's coordinates, the last
// press of button landed this frame.
func menuTriggerPress(gtx C, tag event.Tag, button pointer.Buttons) (f32.Point, bool) {
	var at f32.Point
	pressed := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press})
		if !ok {
			return at, pressed
		}
		if pe, ok := ev.(pointer.Event); ok && pe.Buttons.Contain(button) {
			at, pressed = pe.Position, true
		}
	}
}

func (m menuCore) layout(gtx C) {
	if !m.s.open {
		return
	}
	m.s.menuPrune(m.entries)
	if m.s.backdrop.pressed(gtx) {
		m.close(gtx)
	}
	for k := 0; m.s.open && k < len(m.s.levels); k++ {
		m.panelEvents(gtx, k)
	}
	m.keyEvents(gtx)
	if !m.s.open {
		return
	}
	m.th.Overlays.count()
	m.root.menus++
	m.panel = m.th.On(m.th.Popover)
	macro := op.Record(gtx.Ops)
	m.drawOverlay(gtx)
	op.Defer(gtx.Ops, macro.Stop())
}

func (m menuCore) close(gtx C) {
	if gtx.Focused(&m.s.backdrop) {
		gtx.Execute(key.FocusCmd{})
	}
	m.s.open, m.s.levels = false, nil
}

// levelEntries walks the open submenus down to level k.
func (m menuCore) levelEntries(k int) []MenuEntry {
	entries := m.entries
	for _, lv := range m.s.levels[:k] {
		entries = entries[lv.highlight].Sub
	}
	return entries
}

func (m menuCore) panelEvents(gtx C, k int) {
	lv := m.s.levels[k]
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: lv, Kinds: pointer.Move | pointer.Enter | pointer.Leave | pointer.Press | pointer.Release | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -menuScrollRange, Max: menuScrollRange}})
		if !ok {
			return
		}
		pe, ok := ev.(pointer.Event)
		if ok {
			// The deferred panels are outside the root's area, so it never
			// sees these events; a panel's are in window coordinates already,
			// what the root would have recorded for a tooltip inside it.
			m.root.pointer = pe.Position
		}
		live := m.s.open && k < len(m.s.levels) && m.s.levels[k] == lv
		if ok && live && pe.Kind == pointer.Scroll {
			lv.scroll += int(pe.Scroll.Y)
			continue
		}
		if ok && live {
			m.panelPointer(gtx, k, pe)
		}
	}
}

func (m menuCore) panelPointer(gtx C, k int, pe pointer.Event) {
	lv, entries := m.s.levels[k], m.levelEntries(k)
	i := menuRowAt(lv.rows, pe.Position.Round())
	hit := i >= 0 && i < len(entries) && entries[i].actionable()
	switch pe.Kind {
	case pointer.Move, pointer.Enter:
		if hit && lv.highlight != i {
			m.highlight(k, i)
			m.openSub(k, entries[i], false)
		}
	case pointer.Leave:
		if len(m.s.levels) == k+1 {
			lv.highlight = -1
		}
	case pointer.Press:
		lv.pressed = true
	case pointer.Release:
		if lv.pressed && hit {
			m.activate(gtx, k, i, false)
		}
		lv.pressed = false
	}
}

func menuRowAt(rows []image.Rectangle, pt image.Point) int {
	for i, r := range rows {
		if pt.In(r) {
			return i
		}
	}
	return -1
}

// highlight moves level k's highlight to row i and closes any submenu below.
func (m menuCore) highlight(k, i int) {
	m.s.levels[k].highlight = i
	m.s.levels = m.s.levels[:k+1]
}

// openSub opens e's submenu under level k; from the keyboard its first item
// is highlighted, as base-ui does on ArrowRight.
func (m menuCore) openSub(k int, e MenuEntry, keyboard bool) {
	if e.Kind != MenuSubTrigger || len(m.s.levels) > k+1 {
		return
	}
	first := -1
	if keyboard {
		first = menuStep(e.Sub, -1, 1)
	}
	m.s.levels = append(m.s.levels, &menuLevel{highlight: first})
}

func (m menuCore) activate(gtx C, k, i int, keyboard bool) {
	e := m.levelEntries(k)[i]
	switch e.Kind {
	case MenuSubTrigger:
		if e.OnClick == nil {
			m.highlight(k, i)
			m.openSub(k, e, keyboard)
			return
		}
		m.close(gtx)
		e.OnClick()
	case MenuCheckboxItem:
		if e.OnCheckedChange != nil {
			e.OnCheckedChange(!e.Checked)
		}
	case MenuRadioItem:
		if e.OnClick != nil {
			e.OnClick()
		}
	default:
		m.close(gtx)
		if e.OnClick != nil {
			e.OnClick()
		}
	}
}

// menuStep is the next actionable row from `from` in direction dir, looping
// as base-ui's loopFocus does; from -1 or len(entries) starts at an end.
func menuStep(entries []MenuEntry, from, dir int) int {
	n := len(entries)
	if from < 0 && dir < 0 {
		from = n
	}
	for j := 1; j <= n; j++ {
		i := ((from+dir*j)%n + n) % n
		if entries[i].actionable() {
			return i
		}
	}
	return -1
}

var menuKeys = []key.Name{
	key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow,
	key.NameHome, key.NameEnd, key.NameReturn, key.NameEnter, key.NameSpace, key.NameEscape,
}

// keyEvents reads the keys on the backdrop: it is the one handler laid out
// under the whole menu for as long as it is open, so it holds the focus.
func (m menuCore) keyEvents(gtx C) {
	filters := []event.Filter{key.FocusFilter{Target: &m.s.backdrop}}
	for _, name := range menuKeys {
		filters = append(filters, key.Filter{Focus: &m.s.backdrop, Name: name})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		m.th.Overlays.Took(gtx, ev)
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press && m.s.open {
			m.key(gtx, ke.Name)
		}
	}
}

// keyLevel is the panel the keyboard drives: the deepest one with a
// highlight, so a submenu opened by hover leaves the keys in its parent until
// ArrowRight moves into it.
func (m menuCore) keyLevel() int {
	for k := len(m.s.levels) - 1; k > 0; k-- {
		if m.s.levels[k].highlight >= 0 {
			return k
		}
	}
	return 0
}

func (m menuCore) key(gtx C, name key.Name) {
	k := m.keyLevel()
	if cols := m.levelColumns(k); cols > 0 && m.gridKey(k, cols, name) {
		return
	}
	lv, entries := m.s.levels[k], m.levelEntries(k)
	h := lv.highlight
	switch name {
	case key.NameEscape:
		m.close(gtx)
	case key.NameDownArrow:
		m.highlight(k, menuStep(entries, h, 1))
	case key.NameUpArrow:
		m.highlight(k, menuStep(entries, h, -1))
	case key.NameHome:
		m.highlight(k, menuStep(entries, -1, 1))
	case key.NameEnd:
		m.highlight(k, menuStep(entries, len(entries), -1))
	case key.NameRightArrow:
		if h >= 0 {
			m.openSub(k, entries[h], true)
		}
	case key.NameLeftArrow:
		if k > 0 {
			m.s.levels = m.s.levels[:k]
		}
	case key.NameReturn, key.NameEnter, key.NameSpace:
		if h >= 0 {
			m.activate(gtx, k, h, true)
		}
	}
}

// drawOverlay runs deferred, under the trigger's transform: it moves back to
// window coordinates, lays the backdrop over the whole window (the menu is
// modal, as base-ui's is), then each open panel beside the row that opened it.
func (m menuCore) drawOverlay(gtx C) {
	defer op.Offset(m.s.origin.Mul(-1)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Max: m.root.window}
	m.s.backdrop.layout(gtx, m.root.window)
	// Nobody holds the focus once a dialog over the menu took it and closed.
	if m.s.focus || gtx.Focused(nil) {
		gtx.Execute(key.FocusCmd{Tag: &m.s.backdrop})
		m.s.focus = false
	}
	anchor, place, minWidth, entries, cols := m.s.anchor, m.geo.root, m.geo.minWidth, m.entries, 0
	if m.s.under {
		place = popupPlace{side: SideBottom, align: alignStart, sideOffset: menuSubGap}
	}
	if m.geo.over != nil {
		place, anchor, _ = place.over(gtx, m.geo.over, anchor)
	}
	for _, lv := range m.s.levels {
		box := m.drawPanel(gtx, lv, anchor, place, func(gtx C, maxH int) image.Point {
			if cols > 0 {
				return m.layoutGrid(gtx, lv, entries, cols)
			}
			return m.layoutPanel(gtx, lv, entries, minWidth, maxH)
		})
		if lv.highlight < 0 || lv.highlight >= len(entries) {
			return
		}
		trigger, row := entries[lv.highlight], lv.rows[lv.highlight]
		// The panel's edges, not the row's inside its padding: a submenu
		// anchored on the row lands over its parent on either side.
		anchor = image.Rect(box.Min.X, row.Min.Y, box.Max.X, row.Max.Y)
		place, minWidth, entries, cols = m.geo.sub, m.geo.subMinWidth, trigger.Sub, trigger.Columns
	}
}

// drawPanel places what layout draws at its origin beside anchor, and returns
// where it landed.
func (m menuCore) drawPanel(gtx C, lv *menuLevel, anchor image.Rectangle, place popupPlace, layout func(C, int) image.Point) image.Rectangle {
	window := image.Rectangle{Max: m.root.window}
	macro := op.Record(gtx.Ops)
	size := layout(gtx, 0)
	call := macro.Stop()
	// A panel taller than the room on its side is laid out again in what the
	// room is, scrolling inside it, and never moved over its anchor.
	if lim := place.limit(gtx, anchor, size, window); size.Y > lim.Y {
		macro = op.Record(gtx.Ops)
		size = layout(gtx, lim.Y)
		call = macro.Stop()
	}
	box, side := place.box(gtx, anchor, size, window)
	pos := box.Min
	for i := range lv.rows {
		lv.rows[i] = lv.rows[i].Add(pos)
	}
	area := clip.Rect{Min: pos, Max: pos.Add(size)}.Push(gtx.Ops)
	event.Op(gtx.Ops, lv)
	area.Pop()
	defer op.Offset(pos).Push(gtx.Ops).Pop()
	enter, motion := menuEnter(gtx, lv, side, anchor.Min.Sub(pos), size)
	defer enter()
	m.root.popups = append(m.root.popups, menuCover(gtx, motion, pos, size, RadiusMenu))
	call.Add(gtx.Ops)
	return box
}

// menuEnter starts a panel's animate-in: fade-in-0, a zoom from
// surfaceZoomFrom from the
// anchor (origin-(--transform-origin)) and slide-in-2 from the anchor's
// side, over surfaceEnter from its first frame. Hit testing stays on the
// final box. The returned func pops what it pushed, and the transform is
// where the panel stands this frame.
//
// ponytail: no animate-out; a closed menu is gone at once. Adding it means
// drawing the last entries for surfaceEnter after close.
func menuEnter(gtx C, lv *menuLevel, side Side, anchor, size image.Point) (func(), f32.Affine2D) {
	if lv.shown.IsZero() {
		lv.shown = gtx.Now
	}
	elapsed := gtx.Now.Sub(lv.shown)
	if elapsed >= MotionSpan(surfaceEnter) {
		return func() {}, f32.Affine2D{}
	}
	gtx.Execute(op.InvalidateCmd{})
	p := easeOut(float32(elapsed) / float32(surfaceEnter))
	origin, toward := menuOrigin(side, anchor, size)
	slide := toward.Mul(float32(gtx.Dp(Space(2))) * (1 - p))
	scale := surfaceZoomFrom + (1-surfaceZoomFrom)*p
	motion := f32.Affine2D{}.Scale(origin, f32.Pt(scale, scale)).Offset(slide)
	transform := op.Affine(motion).Push(gtx.Ops)
	opacity := paint.PushOpacity(gtx.Ops, p)
	return func() {
		opacity.Pop()
		transform.Pop()
	}, motion
}

// menuCover is a panel's cover (drawSurface) at at, where its entrance has
// it this frame.
func menuCover(gtx C, motion f32.Affine2D, at, size image.Point, radius unit.Dp) Cover {
	return coverOf(motion, at, size, gtx.Dp(radius), gtx.Dp(1))
}

// menuOrigin is base-ui's transform origin for a panel placed on side of an
// anchor at the panel-local point anchor: the panel edge facing it, at the
// anchor's position along that edge. toward points back at the anchor.
func menuOrigin(side Side, anchor, size image.Point) (origin, toward f32.Point) {
	x := float32(min(max(anchor.X, 0), size.X))
	y := float32(min(max(anchor.Y, 0), size.Y))
	switch side {
	case SideRight:
		return f32.Pt(0, y), f32.Pt(-1, 0)
	case SideLeft:
		return f32.Pt(float32(size.X), y), f32.Pt(1, 0)
	case SideTop:
		return f32.Pt(x, float32(size.Y)), f32.Pt(0, 1)
	}
	return f32.Pt(x, 0), f32.Pt(0, -1)
}

// layoutPanel draws the popup at its origin and records each row's rectangle
// in lv.rows. The panel is as wide as its widest row (w-auto), never
// narrower than minWidth.
func (m menuCore) layoutPanel(gtx C, lv *menuLevel, entries []MenuEntry, minWidth unit.Dp, maxH int) image.Point {
	pad := gtx.Dp(menuPanelPad)
	width, height := gtx.Dp(minWidth)-2*pad, 2*pad
	rows := make([]menuRow, len(entries))
	m.detailAt = m.widestDetailed(gtx, entries)
	for i, e := range entries {
		if e.Kind != MenuSeparator || partsGroups(entries, i) {
			rows[i] = m.measureRow(gtx, e, i == lv.highlight)
		}
		if e.Variant == VariantSecondary {
			if i > 0 {
				rows[i].above = gtx.Dp(menuRaisedGap)
			}
			if i < len(entries)-1 {
				rows[i].below = gtx.Dp(menuRaisedGap)
			}
		}
		width, height = max(width, rows[i].natural), height+rows[i].outer()
	}
	view := height
	if maxH > 0 && height > maxH {
		view = maxH
	}
	// The first sight of a panel (maxH 0) only measures it: what it scrolled to
	// is for the pass that lays it out in the room it has.
	if maxH > 0 {
		lv.scroll = m.scrolled(lv, rows, pad, view, height)
	}
	scroll := lv.scroll
	if view >= height {
		scroll = 0
	}
	size := image.Pt(width+2*pad, view)
	m.drawSurface(gtx, size, RadiusMenu)
	inner := image.Rect(0, pad, size.X, view-pad)
	if view == height {
		inner = image.Rectangle{Max: size}
	}
	defer clip.Rect(inner).Push(gtx.Ops).Pop()
	lv.rows = lv.rows[:0]
	y := pad - scroll
	for i, r := range rows {
		rect := image.Rect(pad, y+r.above, pad+width, y+r.above+r.height)
		// A row scrolled out of view cannot be pointed at.
		if seen := rect.Intersect(inner); seen.Empty() {
			lv.rows = append(lv.rows, image.Rectangle{})
		} else {
			lv.rows = append(lv.rows, seen)
		}
		if r.separator && r.height > 0 {
			at := op.Offset(rect.Min).Push(gtx.Ops)
			m.panel.paintMenuLine(gtx, width)
			at.Pop()
		}
		r.draw(gtx, rect)
		menuHand(gtx, entries[i], rect)
		if spot := entries[i].Spot; spot != nil {
			at := op.Offset(rect.Min).Push(gtx.Ops)
			spot(gtx, func(C) D { return D{Size: rect.Size()} })
			at.Pop()
		}
		y += r.outer()
	}
	return size
}

// menuHand puts the hand over an entry a click can choose.
func menuHand(gtx C, e MenuEntry, rect image.Rectangle) {
	if !e.actionable() {
		return
	}
	defer clip.Rect(rect).Push(gtx.Ops).Pop()
	HandCursor(gtx)
}

// menuScrollRange is how far one wheel event may move a panel.
const menuScrollRange = 1 << 20

// scrolled is the scroll of a panel showing view of height, within its
// bounds, moved to show the highlighted row when the keyboard just put the
// highlight on it.
func (m menuCore) scrolled(lv *menuLevel, rows []menuRow, pad, view, height int) int {
	if view >= height {
		return 0
	}
	scroll := lv.scroll
	if h := lv.highlight; h >= 0 && h < len(rows) && h != lv.revealed {
		top := pad
		for _, r := range rows[:h] {
			top += r.outer()
		}
		bottom := top + rows[h].outer()
		switch {
		case top-scroll < pad:
			scroll = top - pad
		case bottom-scroll > view-pad:
			scroll = bottom - (view - pad)
		}
	}
	lv.revealed = lv.highlight
	return min(max(scroll, 0), height-view)
}

// drawSurface is a floating surface of corner radius: the popover, a 1px
// ring over the middle elevation. The ring is a 2px stroke on the edge whose
// inner half the fill covers, leaving 1px outside the box as a box-shadow ring
// does. It is composed over the popover, as a toast's is: composed over the
// ground the opener's theme stands on, it can come out the popover's own color.
func (m menuCore) drawSurface(gtx C, size image.Point, radius unit.Dp) {
	m.th.floatSurface(gtx, size, radius)
}

// floatSurface is drawSurface without a menu.
func (th *Theme) floatSurface(gtx C, size image.Point, radius unit.Dp) {
	ElevationMid.Paint(gtx, th, size, gtx.Dp(radius))
	rr := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(radius))
	ring := clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(2 * gtx.Dp(1))}.Op()
	paint.FillShape(gtx.Ops, th.On(th.Popover).FloatEdge(), ring)
	paint.FillShape(gtx.Ops, th.Popover, rr.Op(gtx.Ops))
}

// menuRow is one measured row: its leading group (icon, label) and trailing
// group (shortcut, chevron or check), recorded to draw once the panel's
// width is known.
type menuRow struct {
	left, right            op.CallOp
	leftW, rightW          int
	padL, padY, rightInset int
	height, natural        int
	bg, edge               color.NRGBA
	separator              bool
	// above and below are the room a raised row keeps from its neighbours,
	// outside what the pointer lights.
	above, below int
}

func (r menuRow) outer() int { return r.above + r.height + r.below }

// partsGroups reports whether the separator at i stands between two groups:
// one that leads, ends or repeats takes no room, so an empty group goes with
// its line.
func partsGroups(entries []MenuEntry, i int) bool {
	return i > 0 && entries[i-1].Kind != MenuSeparator &&
		slices.ContainsFunc(entries[i+1:], func(e MenuEntry) bool { return e.Kind != MenuSeparator })
}

// menuLine is the rule between a menu's groups.
func (th *Theme) menuLine() color.NRGBA {
	if isLight(th) {
		return th.FloatEdge()
	}
	return th.Over(Alpha(th.Foreground, menuLineFill))
}

// MenuLine is the rule between a menu's groups, for a panel of rows a
// MenuEntry cannot say, across the width it is given.
func (th *Theme) MenuLine(gtx C) D {
	return D{Size: image.Pt(gtx.Constraints.Max.X, th.paintMenuLine(gtx, gtx.Constraints.Max.X))}
}

// paintMenuLine draws the rule across width and returns the height it takes,
// its own pixel and the room over and under it.
func (th *Theme) paintMenuLine(gtx C, width int) int {
	x, y := gtx.Dp(menuLinePadX), gtx.Dp(menuLinePadY)
	line := gtx.Dp(1)
	paint.FillShape(gtx.Ops, th.menuLine(), clip.Rect(image.Rect(x, y, width-x, y+line)).Op())
	return 2*y + line
}

type menuColors struct{ bg, edge, fg, icon, shortcut, chevron color.NRGBA }

// rowColors are the dark-mode classes of a row, at rest or focused, with
// the translucent ones composited onto the popover.
func (m menuCore) rowColors(e MenuEntry, highlighted bool) menuColors {
	p := m.panel.Palette
	c := menuColors{fg: m.panel.Soft(), icon: p.MutedForeground, shortcut: p.MutedForeground, chevron: m.panel.Dim()}
	if e.Kind == MenuLabel {
		c.fg = p.MutedForeground
	}
	if highlighted {
		c = menuColors{bg: p.Accent, fg: p.AccentForeground, icon: p.AccentForeground, shortcut: p.AccentForeground, chevron: p.AccentForeground}
	}
	if e.Variant == VariantSecondary {
		c = m.raisedColors(highlighted)
	}
	if e.ShortcutDestructive {
		c.shortcut = p.Destructive
	}
	if e.Variant == VariantDestructive {
		c.fg, c.icon = p.Destructive, p.Destructive
		if highlighted {
			c.bg = m.panel.Over(Alpha(p.Destructive, menuDestructiveFill))
		}
	}
	if e.Disabled {
		faded := func(c color.NRGBA) color.NRGBA { return m.panel.Over(Alpha(c, disabledOpacity)) }
		c = menuColors{fg: faded(c.fg), icon: faded(c.icon), shortcut: faded(c.shortcut), chevron: faded(c.chevron)}
	}
	return c
}

func (m menuCore) raisedColors(highlighted bool) menuColors {
	th := m.panel
	over := func(share float32) color.NRGBA { return th.Over(Alpha(th.Foreground, share)) }
	c := menuColors{bg: over(menuRaisedFill), edge: th.menuLine(), fg: th.Foreground, icon: th.Foreground, shortcut: th.MutedForeground, chevron: th.MutedForeground}
	if !highlighted {
		return c
	}
	if isLight(th) {
		c.bg, c.edge = th.Over(th.Accent), over(menuRaisedLightEdge)
	} else {
		c.bg, c.edge = over(menuRaisedLitFill), over(menuRaisedLitEdge)
	}
	return c
}

func (m menuCore) measureRow(gtx C, e MenuEntry, highlighted bool) menuRow {
	if e.Kind == MenuSeparator {
		return menuRow{height: 2*gtx.Dp(menuLinePadY) + gtx.Dp(1), separator: true}
	}
	padL, padR, padY := m.geo.box(e)
	col := m.rowColors(e, highlighted)
	line := menuLineSM
	if e.Kind == MenuLabel {
		line = menuLineXS
	}
	lineGtx := gtx
	lineGtx.Constraints = layout.Constraints{Min: image.Pt(0, gtx.Dp(line)), Max: image.Pt(gtx.Constraints.Max.X, gtx.Dp(line))}
	row := menuRow{bg: col.bg, edge: col.edge, padL: gtx.Dp(padL), padY: gtx.Dp(padY)}
	row.left, row.leftW = menuRecord(lineGtx, func(gtx C) D { return m.leading(gtx, e, col) })
	row.right, row.rightW = menuRecord(lineGtx, func(gtx C) D { return m.trailing(gtx, e, col) })
	row.height = 2*row.padY + gtx.Dp(line)
	var trail int
	row.rightInset, trail = m.trailRoom(gtx, e, row.rightW, padR)
	row.natural = row.padL + row.leftW + trail
	if e.Variant == VariantSecondary {
		row.natural = max(row.natural, gtx.Dp(menuRaisedMinWidth))
	}
	return row
}

func menuRecord(gtx C, w layout.Widget) (op.CallOp, int) {
	macro := op.Record(gtx.Ops)
	d := w(gtx)
	return macro.Stop(), d.Size.X
}

// trailRoom is the room right of the label: the ml-auto group after its
// gap (and a context menu shortcut's pl-5), or the pr-8 a checkbox's
// absolute indicator sits in.
func (m menuCore) trailRoom(gtx C, e MenuEntry, rightW int, padR unit.Dp) (inset, trail int) {
	inset = gtx.Dp(padR)
	switch {
	case e.Kind == MenuCheckboxItem || e.Kind == MenuRadioItem:
		return gtx.Dp(menuIndicatorRight), inset
	case rightW > 0:
		gap := gtx.Dp(menuGap)
		if e.Kind == MenuItem {
			gap += gtx.Dp(m.geo.shortcutPL)
		}
		return inset, gap + rightW + inset
	}
	return inset, inset
}

func (m menuCore) leading(gtx C, e MenuEntry, col menuColors) D {
	if e.Kind == MenuLabel {
		return layout.W.Layout(gtx, m.panel.Text(TextXS, e.Label).In(col.fg).Weight(font.Medium).Layout)
	}
	var children []layout.FlexChild
	switch {
	case e.Lead != nil:
		children = append(children,
			layout.Rigid(func(gtx C) D { return e.Lead(gtx, menuIconSize) }),
			layout.Rigid(layout.Spacer{Width: menuGap}.Layout))
	case e.Icon != nil:
		children = append(children,
			layout.Rigid(func(gtx C) D { return e.Icon.Layout(gtx, menuIconSize, col.icon) }),
			layout.Rigid(layout.Spacer{Width: menuGap}.Layout))
	case e.Mark != nil:
		children = append(children,
			layout.Rigid(func(gtx C) D { return e.Mark(gtx, menuIconSize, col.icon) }),
			layout.Rigid(layout.Spacer{Width: menuGap}.Layout))
	}
	label := m.panel.Text(TextSM, e.Label).In(col.fg)
	if e.Variant == VariantSecondary {
		label = label.Weight(font.Medium)
	}
	if e.Rainbow {
		label = label.Rainbow()
	}
	if e.Detail == "" {
		children = append(children, layout.Rigid(label.Layout))
	} else {
		children = append(children,
			layout.Rigid(func(gtx C) D {
				d := label.Layout(gtx)
				d.Size.X = max(d.Size.X, m.detailAt)
				return d
			}),
			layout.Rigid(layout.Spacer{Width: menuDetailGap}.Layout),
			layout.Rigid(m.panel.Text(TextXS, e.Detail).In(col.shortcut).Layout))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// widestDetailed is the width of the widest label among the entries that have
// a Detail.
func (m menuCore) widestDetailed(gtx C, entries []MenuEntry) int {
	gtx.Constraints = layout.Constraints{Max: gtx.Constraints.Max}
	widest := 0
	for _, e := range entries {
		if e.Detail == "" {
			continue
		}
		macro := op.Record(gtx.Ops)
		d := m.panel.Text(TextSM, e.Label).Layout(gtx)
		macro.Stop()
		widest = max(widest, d.Size.X)
	}
	return widest
}

// trailing is the ml-auto group: a shortcut, a checked item's indicator, or a
// sub trigger's note, mark and chevron.
// ponytail: the shortcut has no tracking-widest; LabelStyle has no letter
// spacing yet.
func (m menuCore) trailing(gtx C, e MenuEntry, col menuColors) D {
	var parts []layout.Widget
	switch {
	case e.Kind == MenuItem && e.Shortcut != "":
		parts = []layout.Widget{m.panel.Text(TextXS, e.Shortcut).In(col.shortcut).Layout}
	case e.Kind == MenuSubTrigger:
		if e.Shortcut != "" {
			parts = append(parts, m.panel.Text(TextXS, e.Shortcut).In(col.shortcut).Layout)
		}
		if e.Mark != nil && e.Icon != nil {
			parts = append(parts, func(gtx C) D { return e.Mark(gtx, menuIconSize, col.icon) })
		}
		parts = append(parts, func(gtx C) D { return menuChevron.Layout(gtx, menuIconSize, col.chevron) })
	case (e.Kind == MenuCheckboxItem || e.Kind == MenuRadioItem) && e.Checked:
		parts = []layout.Widget{func(gtx C) D { return menuCheck.Layout(gtx, menuIconSize, col.fg) }}
	default:
		return D{}
	}
	children := make([]layout.FlexChild, 0, 2*len(parts))
	for i, w := range parts {
		if i > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Width: menuGap}.Layout))
		}
		children = append(children, layout.Rigid(w))
	}
	return layout.W.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = image.Point{}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func (r menuRow) draw(gtx C, rect image.Rectangle) {
	defer op.Offset(rect.Min).Push(gtx.Ops).Pop()
	size := rect.Size()
	if r.separator {
		return
	}
	radius := gtx.Dp(InnerRadius(RadiusMenu, menuPanelPad))
	if r.bg.A > 0 {
		paint.FillShape(gtx.Ops, r.bg, clip.UniformRRect(image.Rectangle{Max: size}, radius).Op(gtx.Ops))
	}
	if r.edge.A > 0 {
		IslandBorder(gtx, size, radius, r.edge)
	}
	left := op.Offset(image.Pt(r.padL, r.padY)).Push(gtx.Ops)
	r.left.Add(gtx.Ops)
	left.Pop()
	right := op.Offset(image.Pt(size.X-r.rightInset-r.rightW, r.padY)).Push(gtx.Ops)
	r.right.Add(gtx.Ops)
	right.Pop()
}
