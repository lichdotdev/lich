package main

import (
	"image"
	"image/color"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The ⋯ menu's geometry is a menu's: rows 26 high, 190 wide in the gockup.
var (
	railMenuWidth  = unit.Dp(190)
	railRowHeight  = unit.Dp(26)
	railMenuPad    = ui.Space(1)
	railGhostWidth = unit.Dp(140)
	railDash       = ui.Space(1)
)

var (
	icRailMore   = icons.Lucide("ellipsis")
	icRailUp     = icons.Lucide("arrow-up")
	icRailDown   = icons.Lucide("arrow-down")
	icRailHide   = icons.Lucide("eye-off")
	icRailHidden = icons.Lucide("eye")
	icRailReset  = icons.Lucide("rotate-ccw")
	icRailSub    = icons.Lucide("chevron-right")
)

// railMenuKey drives the open menu as a menu's keys do.
func (t *topbar) railMenuKey(gtx C, name key.Name, items map[string]railScreen, act *topbarAction) {
	a := &t.arrange
	n := len(a.rows)
	if len(t.railHiddenScreens(items)) > 0 {
		n++
	}
	if n == 0 || !a.panel.Opened() {
		return
	}
	a.reveal = true
	switch h := a.highlight; name {
	case key.NameDownArrow:
		a.highlight = (h + 1) % n
	case key.NameUpArrow:
		a.highlight = (max(h, 0) - 1 + n) % n
	case key.NameHome:
		a.highlight = 0
	case key.NameEnd:
		a.highlight = n - 1
	case key.NameF10:
		if h >= 0 && h < len(a.rows) {
			origin, _ := gtx.Source.Origin(&a.menuTag)
			at := origin.Round().Add(image.Pt(a.menuBox.Max.X, h*gtx.Dp(railRowHeight)-a.scroll))
			t.openRailContext(items, a.rows[h], at)
		}
	case key.NameRightArrow:
		if h == len(a.rows) && h < n {
			t.openRailHidden(gtx)
		}
	default:
		switch {
		case h >= 0 && h < len(a.rows):
			// The rows are the last frame's: one's screen may have left since.
			if it, ok := items[a.rows[h]]; ok {
				t.railChoose(gtx, it, act)
			}
		case h == len(a.rows) && h < n:
			t.openRailHidden(gtx)
		}
	}
}

// railChoose opens a screen from the menu.
func (t *topbar) railChoose(gtx C, it railScreen, act *topbarAction) {
	a := &t.arrange
	a.panel.Close()
	switch it.id {
	case railBell:
		t.bell.popover.OpenFromKeys()
	case railGuides:
		t.menu.OpenAt(a.guidesAt(gtx))
	default:
		it.open(act)
	}
	gtx.Execute(op.InvalidateCmd{})
}

// guidesAt is where the guides' menu opens from when Guides is in the ⋯ menu:
// beside the ⋯.
func (a *railArrange) guidesAt(gtx C) image.Point {
	origin, _ := gtx.Source.Origin(&a.tag)
	return origin.Round().Add(image.Pt(a.more.Max.X+gtx.Dp(ui.Space(2)), a.more.Min.Y))
}

// moreButton is the ⋯ after the top's last screen, with the menu of the ones
// that do not fit. It lights while its menu or one of its screens is open and
// wears the worst dot among them.
func (t *topbar) moreButton(gtx C, th *ui.Theme, f topbarFrame, items map[string]railScreen, menu []string, act *topbarAction) D {
	a := &t.arrange
	on := th.On(th.Canvas)
	size := image.Pt(gtx.Dp(appRailButtonW), gtx.Dp(ui.RowHeight))
	gtx.Constraints = layout.Exact(size)
	e := railEntry{click: &a.moreClick, icon: icRailMore, key: "more", hint: i18n.T("tabs.rail.more"), on: a.panel.Opened()}
	for _, id := range menu {
		it := items[id]
		e.on = e.on || it.on
		e.news = e.news || it.news
		if e.dot.A == 0 || it.alert == on.Destructive {
			e.dot = it.alert
		}
	}
	// The popups of a bell or Guides in the menu open from here, under the ⋯,
	// which keeps the presses.
	if slices.Contains(menu, railBell) {
		e.on = e.on || t.bell.popover.Opened()
		t.bellPopup(gtx, th, f.pending, act, func(C) D { return D{Size: size} })
	}
	if slices.Contains(menu, railGuides) {
		e.on = e.on || t.menu.Opened()
		at := a.guidesAt(gtx)
		origin, _ := gtx.Source.Origin(&a.tag)
		rel := at.Sub(origin.Round()).Sub(a.more.Min)
		off := op.Offset(rel).Push(gtx.Ops)
		t.guidesMenu(gtx, th, f.guides, act, func(C) D { return D{} })
		off.Pop()
	}
	content := func(gtx C, th *ui.Theme) D { return t.moreMenu(gtx, th, items, menu, act) }
	pop := th.DropdownPanel(t.root, &a.panel, railMenuWidth, content).Beside().Rounded(ui.RadiusMenu)
	// No taller than the rail, so the panel's two measures give the rows one
	// height: a scroll taken in a taller first pass would stop short of the end.
	pop.MaxHeight = gtx.Metric.PxToDp(a.size.Y)
	return pop.Layout(gtx, func(gtx C) D { return t.railButton(gtx, on, e) })
}

// railMenuContent draws what a menu row holds, in the row's ink.
type railMenuContent func(gtx C, th *ui.Theme, fg color.NRGBA) D

// moreRow is the ⋯ menu's row i: highlighted, or the dashed slot of the screen
// dragged into it.
func (t *topbar) moreRow(gtx C, th *ui.Theme, i int, id string, w railMenuContent) D {
	a := &t.arrange
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(railRowHeight))
	gtx.Constraints = layout.Exact(size)
	return t.railClick("menu:"+id).Layout(gtx, func(gtx C) D {
		radius := ui.InnerRadius(ui.RadiusMenu, railMenuPad)
		if a.dragging(id) {
			ui.DashedBorder(gtx, size, gtx.Dp(radius), th.Dim(), railDash, railDash)
			return D{Size: size}
		}
		bg, fg := th.Popover, th.PopoverForeground
		if a.highlight == i {
			bg, fg = th.Accent, th.AccentForeground
			ui.Fill(gtx, bg, radius)
		}
		return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D { return w(gtx, th.On(bg), fg) })
	})
}

// moreMenu is the ⋯ menu's rows, and Hidden items after them.
func (t *topbar) moreMenu(gtx C, th *ui.Theme, items map[string]railScreen, menu []string, act *topbarAction) D {
	a := &t.arrange
	var rows []layout.Widget
	hovered := ""
	row := func(i int, id string, w railMenuContent) layout.Widget {
		return func(gtx C) D {
			if t.railClick("menu:" + id).Hovered() {
				hovered = id
				if a.hovered != id {
					a.highlight = i
				}
			}
			return t.moreRow(gtx, th, i, id, w)
		}
	}
	for i, id := range menu {
		it := items[id]
		if t.railClick("menu:" + id).Clicked(gtx) {
			t.railChoose(gtx, it, act)
		}
		rows = append(rows, row(i, id, func(gtx C, th *ui.Theme, fg color.NRGBA) D {
			tint := fg
			if it.ink.A != 0 {
				tint = it.ink
			}
			return railMenuRow(gtx, th, it.icon, tint, it.name, fg, func(gtx C) D {
				switch {
				case it.alert.A != 0:
					return ui.Dot(gtx, it.alert, appRailDot)
				case it.news:
					return ui.Dot(gtx, th.Foreground, appRailNewsDot)
				}
				return D{}
			})
		}))
	}
	if len(t.railHiddenScreens(items)) > 0 {
		if t.railClick("menu:hidden").Clicked(gtx) {
			t.openRailHidden(gtx)
		}
		rows = append(rows, railMenuSeparated(th, row(len(menu), "hidden", func(gtx C, th *ui.Theme, fg color.NRGBA) D {
			return railMenuRow(gtx, th, icRailHidden, fg, i18n.T("tabs.rail.hidden"), fg, func(gtx C) D {
				return icRailSub.Layout(gtx, appRailIcon, fg)
			})
		})))
	}
	// The rows report the pointer as they are laid out.
	d := a.menuArea(gtx, th, rows)
	a.hovered = hovered
	return d
}

// menuArea lays the rows out under the handler that reads the menu's presses.
func (a *railArrange) menuArea(gtx C, th *ui.Theme, rows []layout.Widget) D {
	m := op.Record(gtx.Ops)
	d := a.menuList(gtx, th, rows)
	call := m.Stop()
	a.menuBox = image.Rectangle{Max: d.Size}
	defer clip.Rect{Max: d.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &a.menuTag)
	call.Add(gtx.Ops)
	return d
}

// menuList stacks the menu's rows, scrolling them when the room is shorter:
// the panel's own scroll would not follow the keyboard, nor say how far it
// went to what is dragged over a row.
func (a *railArrange) menuList(gtx C, th *ui.Theme, rows []layout.Widget) D {
	row := gtx.Dp(railRowHeight)
	// Hidden items, past the screens' rows, has the menu's rule over it.
	rule := 0
	if len(rows) > len(a.rows) {
		rule = gtx.Dp(2*ui.Space(1) + 1)
	}
	total := len(rows)*row + rule
	if total <= gtx.Constraints.Max.Y {
		a.scroll = 0
		children := make([]layout.FlexChild, len(rows))
		for i, w := range rows {
			children[i] = layout.Rigid(w)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	view := gtx.Constraints.Max.Y
	a.list.Axis = layout.Vertical
	if h := a.highlight; a.reveal && h >= 0 {
		top := a.list.Position.First*row + a.list.Position.Offset
		bottom := (h + 1) * row
		if h == len(a.rows) {
			bottom += rule
		}
		top = min(max(top, bottom-view), h*row)
		a.list.Position.First, a.list.Position.Offset, a.list.Position.BeforeEnd = top/row, top%row, true
		a.reveal = false
	}
	gtx.Constraints.Min.Y = view
	list := th.ThinScrollArea(&a.list)
	// The rows end in a dot or a chevron, which the bar would touch.
	list.AnchorStrategy = material.Occupy
	d := list.Layout(gtx, len(rows), func(gtx C, i int) D { return rows[i](gtx) })
	a.scroll = a.list.Position.First*row + a.list.Position.Offset
	return d
}

// railMenuSeparated sets a row apart from the ones above it, by the rule
// between a menu's groups.
func railMenuSeparated(th *ui.Theme, row layout.Widget) layout.Widget {
	return func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(th.MenuLine), layout.Rigid(row))
	}
}

// railMenuRow is a menu row's content: icon, name, and what ends it.
func railMenuRow(gtx C, th *ui.Theme, icon icons.Glyph, tint color.NRGBA, name string, fg color.NRGBA, end layout.Widget) D {
	gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return icon.Layout(gtx, appRailIcon, tint) }),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextSM, name).In(fg).Truncated().Layout),
		layout.Rigid(end),
	)
}

// railContextMenu lays out the right-click menu where it was asked for.
func (t *topbar) railContextMenu(gtx C, th *ui.Theme, items map[string]railScreen, ext []string, act *topbarAction) {
	a := &t.arrange
	origin, _ := gtx.Source.Origin(&a.tag)
	defer op.Offset(a.contextAt.Sub(origin.Round())).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Max: gtx.Constraints.Max}
	th.ContextMenuLazy(t.root, &a.context, func() []ui.MenuEntry {
		return t.railContextEntries(gtx, th, items, ext, act)
	}).Layout(gtx, func(C) D { return D{} })
}

func (t *topbar) railContextEntries(gtx C, th *ui.Theme, items map[string]railScreen, ext []string, act *topbarAction) []ui.MenuEntry {
	a := &t.arrange
	var hidden []ui.MenuEntry
	for _, it := range t.railHiddenScreens(items) {
		hidden = append(hidden, ui.MenuEntry{Label: it.name, Lead: func(gtx C, size unit.Dp) D {
			return it.icon.Layout(gtx, size, th.PopoverForeground)
		}, OnClick: func() { a.commit(gtx, a.layout.unhide(it.id)) }})
	}
	if a.contextHidden {
		return hidden
	}
	var entries []ui.MenuEntry
	id := a.contextFor
	if it, ok := items[id]; ok {
		shown := t.railKeeps(items, "")
		move := func(label string, icon *icons.Icon, dir int) ui.MenuEntry {
			next, can := a.layout.step(ext, shown, id, dir)
			return ui.MenuEntry{Label: label, Icon: icon, Disabled: !can, OnClick: func() { a.commit(gtx, next) }}
		}
		entries = append(entries, move(i18n.T("tabs.rail.moveUp"), icRailUp, -1), move(i18n.T("tabs.rail.moveDown"), icRailDown, 1))
		if !railLists(id) {
			entries = append(entries, ui.MenuEntry{Label: i18n.T("tabs.rail.hide"), Icon: icRailHide, OnClick: func() {
				a.commit(gtx, a.layout.hide(id))
				// The open screen has no button left to say where one is.
				act.agents = act.agents || it.on
			}})
		}
	}
	var more []ui.MenuEntry
	if id != "" && a.layout.changed(ext) {
		more = append(more, ui.MenuEntry{Label: i18n.T("tabs.rail.reset"), Icon: icRailReset, OnClick: func() { a.commit(gtx, a.layout.reset()) }})
	}
	if len(hidden) > 0 {
		more = append(more, ui.MenuEntry{Kind: ui.MenuSubTrigger, Label: i18n.T("tabs.rail.hidden"), Icon: icRailHidden, Sub: hidden})
	}
	if len(entries) > 0 && len(more) > 0 {
		entries = append(entries, ui.MenuEntry{Kind: ui.MenuSeparator})
	}
	return append(entries, more...)
}

// railGhost is the dragged screen under the pointer: its button's box over the
// rail, its row over the menu.
func (t *topbar) railGhost(gtx C, th *ui.Theme, items map[string]railScreen) {
	a := &t.arrange
	if a.drag == nil {
		return
	}
	it, ok := items[a.press.id]
	if !ok {
		return
	}
	origin, _ := gtx.Source.Origin(&a.tag)
	m := op.Record(gtx.Ops)
	pop := th.On(th.Popover)
	size := image.Pt(gtx.Dp(appRailButtonW), gtx.Dp(ui.RowHeight))
	row := a.panel.Opened() && slices.Contains(a.rows, it.id)
	radius := ui.RadiusXL
	if row {
		size, radius = image.Pt(gtx.Dp(railGhostWidth), gtx.Dp(railRowHeight)), ui.InnerRadius(ui.RadiusMenu, railMenuPad)
	}
	// It hangs where it was grabbed; a menu row grabbed past the button it
	// turns into hangs from its middle.
	hold := a.press.hold
	if hold.X > float32(size.X) {
		hold.X = float32(size.X) / 2
	}
	at := op.Offset(a.drag.at.Sub(hold).Sub(origin).Round()).Push(gtx.Ops)
	gtx.Constraints = layout.Exact(size)
	ui.Fill(gtx, th.FloatEdge(), radius)
	inner := gtx
	inner.Constraints = layout.Exact(size.Sub(image.Pt(2*gtx.Dp(1), 2*gtx.Dp(1))))
	edge := op.Offset(image.Pt(gtx.Dp(1), gtx.Dp(1))).Push(gtx.Ops)
	ui.Fill(inner, th.Popover, radius-1)
	edge.Pop()
	if row {
		layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return railMenuRow(gtx, pop, it.icon, pop.Foreground, it.name, pop.Foreground, func(C) D { return D{} })
		})
	} else {
		layout.Center.Layout(gtx, func(gtx C) D { return it.icon.Layout(gtx, appRailIcon, pop.Foreground) })
	}
	at.Pop()
	grab := clip.Rect{Min: image.Pt(-ghostReach, -ghostReach), Max: image.Pt(ghostReach, ghostReach)}.Push(gtx.Ops)
	pointer.CursorGrabbing.Add(gtx.Ops)
	grab.Pop()
	op.Defer(gtx.Ops, m.Stop())
}

// ghostReach carries the drag's cursor past the edge of any window.
const ghostReach = 1 << 20
