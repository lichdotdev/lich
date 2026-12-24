package main

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

func phaseChipLabel(p sessionPhase) string {
	switch p {
	case phaseWaiting:
		return i18n.T("sidebar.sessionPhaseChips.phase.waiting")
	case phaseRunning:
		return i18n.T("sidebar.sessionPhaseChips.phase.running")
	case phaseUnread:
		return i18n.T("sidebar.sessionPhaseChips.phase.unread")
	}
	return i18n.T("sidebar.sessionPhaseChips.phase.idle")
}

var (
	icPlus     = icons.Lucide("plus")
	icSearch   = icons.Lucide("search")
	icCollapse = icons.Lucide("panel-left-close")
)

// sidebarHeader is the sidebar's top row and the filter it reveals. The
// filter is never persisted (sidebarFilter says why).
type sidebarHeader struct {
	newMenu    ui.MenuState
	newHover   ui.Clickable // the trigger's hover; the menu takes the press
	search     ui.Clickable
	collapse   ui.Clickable
	open       bool
	query      widget.Editor
	clearQuery ui.Clickable
	// focusQuery asks for the field's focus once it is laid out: the press
	// that opened it is the request for it (autoFocus).
	focusQuery    bool
	searchFocused bool
	// panelPress and fieldPress see every press on the panel and on the
	// field, past whatever takes it.
	panelPress, fieldPress int
	chips                  [5]ui.Clickable // All, then sessionPhases
	phases                 map[sessionPhase]bool
}

func (h *sidebarHeader) filter() sidebarFilter {
	if !h.open {
		return sidebarFilter{}
	}
	return sidebarFilter{query: h.query.Text(), phases: h.phases}
}

// toggle opens or closes the filter, clearing it either way: a filter
// outliving its own field would hide cards with nothing on screen to say why.
func (h *sidebarHeader) toggle() {
	h.query.SetText("")
	clear(h.phases)
	h.open = !h.open
	h.focusQuery = h.open
}

// seek opens the filter with the keyboard in its field, as it stands when it
// is open already.
func (h *sidebarHeader) seek() {
	if !h.open {
		h.toggle()
	}
	h.focusQuery = true
}

// escape is the field's Escape: with text it clears the query and keeps the
// field; on an empty field it closes it, which hands the keyboard back to the
// terminal.
func (h *sidebarHeader) escape() {
	if h.query.Text() != "" {
		h.query.SetText("")
		return
	}
	clear(h.phases)
	h.open = false
}

// clicks carries out the filter button and the phase chips before the panel
// reads the filter.
func (h *sidebarHeader) clicks(gtx C) {
	if h.search.Clicked(gtx) {
		h.toggle()
	}
	if h.chips[0].Clicked(gtx) {
		clear(h.phases)
	}
	for i, p := range sessionPhases {
		if !h.chips[i+1].Clicked(gtx) {
			continue
		}
		if h.phases[p] {
			delete(h.phases, p)
		} else {
			h.phases[p] = true
		}
	}
}

// leaveField hands the keyboard back to the session when a press lands in
// the panel off the filter field: Gio moves focus only to what takes it, so a
// press on a chip or a header would leave the field holding it.
func (h *sidebarHeader) leaveField(gtx C) {
	panel, field := pressed(gtx, &h.panelPress), pressed(gtx, &h.fieldPress)
	if panel && !field && gtx.Focused(&h.query) {
		gtx.Execute(key.FocusCmd{})
		// The terminal takes the keyboard on the frame the field is seen
		// without it.
		gtx.Execute(op.InvalidateCmd{})
	}
}

// watchPresses lays tag over size, letting every press through to what is
// under it.
func watchPresses(gtx C, tag event.Tag, size image.Point) {
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
}

func pressed(gtx C, tag event.Tag) bool {
	pressed := false
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press}); !ok {
			return pressed
		}
		pressed = true
	}
}

// headerRow is New, the filter toggle and the collapse button.
func (s *sidebar) headerRow(gtx C, th *ui.Theme, m *model, act *sidebarAction) D {
	h := &s.header
	toggle, toggleLabel := s.collapseToggle(gtx, act)
	entries := s.newEntries(act)
	trigger := func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		tip := th.Tooltip(s.root, s.hint("new"), i18n.T("sidebar.sessionSidebar.newSession"))
		tip.Side = ui.SideBottom
		return tip.Layout(gtx, sideButton{click: &h.newHover, icon: icPlus, label: i18n.T("sidebar.sessionSidebar.newSessionButton"), fill: th.Primary, ink: th.PrimaryForeground, morph: &s.morph, glyph: glyphNew}.layout(th))
	}
	square := func(key, label string, b sideButton) layout.FlexChild {
		b.fill, b.ink = th.Raised(), th.MutedForeground
		return layout.Rigid(func(gtx C) D {
			tip := th.Tooltip(s.root, s.hint(key), label)
			tip.Side = ui.SideBottom
			return tip.Layout(gtx, b.layout(th))
		})
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D {
			return s.tour.Anchor(gtx, tourNew, func(gtx C) D {
				menu := th.DropdownMenu(s.root, &h.newMenu, entries)
				menu.MinWidth = newMenuMinWidth
				return menu.Layout(gtx, trigger)
			})
		}),
		ui.Gap(1),
		square("filter", i18n.T("sidebar.sessionSidebar.filter"), sideButton{click: &h.search, icon: icSearch, on: h.open}),
		ui.Gap(1),
		square("collapse", toggleLabel, sideButton{click: &h.collapse, icon: toggle, morph: &s.morph, glyph: glyphToggle}),
	)
}

// newMenuMinWidth is New's menu in the drawing.
var newMenuMinWidth = ui.Space(44)

// newEntries is New's menu: a session, a terminal, then the kinds that ask
// first: a worktree, a channel, a bot.
func (s *sidebar) newEntries(act *sidebarAction) []ui.MenuEntry {
	open := func(kind string) { act.launch = launchRequest{kind: kind} }
	return append(sessionEntry(s.launchProviders, s.defaultKind, open),
		ui.MenuEntry{Label: i18n.T("sidebar.sessionLaunchMenuItems.terminal"), Icon: icLaunchTerminal, OnClick: func() { open("shell") }},
		ui.MenuEntry{Kind: ui.MenuSeparator},
		ui.MenuEntry{Label: i18n.T("sidebar.sessionLaunchMenuItems.worktree"), Icon: icWtBranch, OnClick: func() { act.worktree = true },
			Spot: func(gtx C, row layout.Widget) D { return s.tour.Anchor(gtx, worktreesItem, row) }},
		ui.MenuEntry{Label: i18n.T("bots.channels.newItem"), Icon: icChannel, OnClick: func() { act.newChannel = true }},
		ui.MenuEntry{Label: i18n.T("bots.newBot.item"), Icon: icBot, OnClick: func() { act.newBot = true }})
}

// filterRow is the SearchInput, then the phase chips.
func (s *sidebar) filterRow(gtx C, th *ui.Theme, view sidebarView) D {
	h := &s.header
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &h.query, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, isKey := ev.(key.Event); isKey && e.State == key.Press {
			h.escape()
		}
	}
	// The morph's capture frame lays the field out disabled, and would drop it.
	if h.focusQuery && gtx.Enabled() {
		gtx.Execute(key.FocusCmd{Tag: &h.query})
		h.focusQuery = false
	}
	field := th.Input(&h.query, i18n.T("sidebar.sessionSidebar.filter"))
	field.Leading, field.Height, field.TextSize, field.Clear = icSearch, ui.Space(7), ui.TextXS, &h.clearQuery
	d := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			d := field.Layout(gtx)
			watchPresses(gtx, &h.fieldPress, d.Size)
			return d
		}),
		ui.VGap(1.5),
		layout.Rigid(func(gtx C) D { return s.phaseChips(gtx, th, view.counts) }),
	)
	// Read once the field took its press: the terminal, laid out after the
	// sidebar, takes the keyboard back in this frame unless the sidebar holds
	// it.
	h.searchFocused = gtx.Focused(&h.query)
	return d
}

// phaseChips is SessionPhaseChips: All is on while no phase is, and clears
// them; every other chip toggles its phase.
func (s *sidebar) phaseChips(gtx C, th *ui.Theme, counts map[sessionPhase]int) D {
	h := &s.header
	total := 0
	for _, p := range sessionPhases {
		total += counts[p]
	}
	kids := []ui.WrapChild{ui.WrapItem(th.Chip(&h.chips[0], i18n.T("sidebar.sessionPhaseChips.all"), total, len(h.phases) == 0).Layout)}
	for i, p := range sessionPhases {
		kids = append(kids, ui.WrapItem(th.Chip(&h.chips[i+1], phaseChipLabel(p), counts[p], h.phases[p]).Layout))
	}
	return ui.Wrap{GapX: ui.Space(0.5), GapY: ui.Space(0.5)}.Layout(gtx, kids...)
}

// sideButton is the sidebar's buttons: ghost, or filled where the header
// draws one. A labelled one is the header's New; a square one is a row tall,
// muted until hovered or on.
type sideButton struct {
	click *ui.Clickable
	icon  *icons.Icon
	label string
	on    bool    // aria-pressed or aria-expanded: bg-accent
	hover float32 // the hover fill's bg-accent opacity, 0 for the ghost's
	// fill and ink, both zero for a ghost, are a filled button's at rest.
	fill, ink color.NRGBA
	// glyph names the icon for the sidebar's morph, "" for none.
	morph *sidebarMorph
	glyph string
}

// ghostHoverFill is the opacity of the fill under a hovered ghost button.
const ghostHoverFill = ui.GhostHoverFill

// primaryHover is a filled white button's opacity under the pointer.
const primaryHover = 0.9

func (b sideButton) layout(th *ui.Theme) layout.Widget {
	return func(gtx C) D {
		return b.click.Layout(gtx, func(gtx C) D {
			hovered := b.click.Hovered()
			bg, fg := b.fill, th.MutedForeground
			if b.ink.A != 0 {
				fg = b.ink
			}
			switch {
			case b.on:
				bg, fg = th.Accent, th.Foreground
			case hovered && b.fill == th.Primary:
				bg = th.Over(ui.Alpha(th.Primary, primaryHover))
			case hovered && b.hover > 0:
				bg, fg = th.Over(ui.Alpha(th.Accent, b.hover)), th.Foreground
			case hovered && b.fill.A != 0:
				bg, fg = th.Lifted(), th.Foreground
			case hovered:
				bg, fg = th.Over(ui.Alpha(th.Muted, ghostHoverFill)), th.Foreground
			}
			if b.label == "" {
				return sideFace(gtx, gtx.Dp(railRow), bg, b.iconWidget(fg))
			}
			return sideLabel(gtx, th, bg, b.iconWidget(fg), fg, b.label)
		})
	}
}

// sideGlyph is the size of the icons of the header and the rail's buttons.
// A filled one's is odd, so the plus's strokes fall on whole pixels and keep
// their ink.
var (
	sideGlyph       = ui.Space(3.5)
	filledSideGlyph = unit.Dp(13)
)

// sideFace is icon centred on a row-tall box of bg, width wide.
func sideFace(gtx C, width int, bg color.NRGBA, icon layout.Widget) D {
	gtx.Constraints = layout.Exact(image.Pt(width, gtx.Dp(railRow)))
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, bg, ui.RadiusLG) },
		func(gtx C) D { return layout.Center.Layout(gtx, icon) },
	)
}

// sideLabel is icon and label on bg, a header row tall.
func sideLabel(gtx C, th *ui.Theme, bg color.NRGBA, icon layout.Widget, ink color.NRGBA, label string) D {
	h := gtx.Dp(railHeaderRow)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, bg, ui.RadiusLG) },
		func(gtx C) D {
			return layout.Inset{Left: sideLabelPad, Right: sideLabelPad}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.Y = h
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(icon),
					ui.Gap(1.5),
					layout.Flexed(1, th.Text(ui.TextSM, label).In(ink).Weight(font.SemiBold).Layout),
				)
			})
		},
	)
}

// sideLabelPad is a control's edge to its leading icon (DESIGN.md › Spacing).
var sideLabelPad = ui.Space(2.5)

func (b sideButton) iconWidget(fg color.NRGBA) layout.Widget {
	size := sideGlyph
	if b.icon == icPlus {
		size = filledSideGlyph
	}
	icon := func(gtx C) D { return b.icon.Layout(gtx, size, fg) }
	if b.glyph == "" {
		return icon
	}
	return func(gtx C) D { return b.morph.glyph(gtx, b.glyph, icon) }
}

func noticeText(gtx C, th *ui.Theme, text string) D {
	l := th.Text(ui.TextXS, text).Muted()
	l.MaxLines = 0
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(3), Bottom: ui.Space(3)}.Layout(gtx, l.Layout)
}
