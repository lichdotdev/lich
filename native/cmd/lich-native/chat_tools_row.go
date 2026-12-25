package main

import (
	"image"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/ui"
)

// A panel's list is panelItems: each panel builds them from what it read, and
// the same list is what the clicks and keys walk and what is drawn.

var (
	panelRowH = ui.Space(8)
	// panelSwitchPad is the room above and below a switch that takes its
	// click too: the track alone is too thin to hit.
	panelSwitchPad = ui.Space(1.25)
)

// panelAddDetail is the row that unfolds a form to add to the panel's list.
const panelAddDetail = "+add"

// panelItem is one row of a panel's list.
type panelItem struct {
	// key is what a click unfolds, "" for a row that unfolds nothing.
	key string
	// heading and file head the group this row is the first of.
	heading, file string
	// path is the heading's file in full, where file is it cut short.
	path    string
	body    func(gtx C, th *ui.Theme) D
	buttons []panelButton
	toggle  *panelToggle
	// enter and click are what Enter and a click do where they do not fold the
	// row open and shut.
	enter, click func()
	// more is what the row shows unfolded, extra the buttons at its end.
	more  func(th *ui.Theme) []layout.Widget
	extra []panelButton
}

// panelButton is a button of a row or of its unfolded card, id unique in the
// panel.
type panelButton struct {
	id, label      string
	variant        ui.Variant
	busy, disabled bool
	run            func()
}

// panelToggle is a row's switch: on as the backend said it last, live where
// the person may turn it, tip what turning it does or why it cannot.
type panelToggle struct {
	id       string
	on, live bool
	tip      string
	run      func()
}

// panelSwitch is a switch's state across frames. click takes the press, on a
// switch that cannot be turned too, so it never unfolds the row under it.
type panelSwitch struct {
	click ui.Clickable
	state ui.SwitchState
	tip   ui.Tooltip
}

func (t *chatTools) switchOf(id string) *panelSwitch {
	if t.switches == nil {
		t.switches = map[string]*panelSwitch{}
	}
	s, ok := t.switches[id]
	if !ok {
		s = new(panelSwitch)
		t.switches[id] = s
	}
	return s
}

// raise is keys that need the person ahead of the rest, in their order. One
// raised stays raised while the panel is open: a row that moved once mended
// would put another row's button under the pointer for a double click.
func raise[T any](t *chatTools, all []T, key func(T) string, needs func(T) bool) []T {
	if t.raised == nil {
		t.raised = map[string]bool{}
	}
	var first, rest []T
	for _, v := range all {
		if needs(v) {
			t.raised[key(v)] = true
		}
		if t.raised[key(v)] {
			first = append(first, v)
		} else {
			rest = append(rest, v)
		}
	}
	return append(first, rest...)
}

// itemActs runs the clicks of the rows and of their controls, and gives
// toolsActs how many rows there are and what Enter does on one.
func (t *chatTools) itemActs(gtx C, items []panelItem) (int, func(int)) {
	t.ensureRows(len(items))
	enter := func(i int) {
		if i >= len(items) {
			return
		}
		if it := items[i]; it.enter != nil {
			it.enter()
		} else {
			t.unfold(it.key)
			t.moved = true
		}
	}
	for i, it := range items {
		hit := false
		if tg := it.toggle; tg != nil {
			s := t.switchOf(tg.id)
			// The track takes presses a little past itself, so either may
			// answer; both are read, or one is left for the next frame.
			clicked, flipped := s.click.Clicked(gtx), s.state.Update(gtx)
			if clicked || flipped {
				hit = true
				if tg.live {
					tg.run()
				}
			}
		}
		for _, b := range slices.Concat(it.buttons, it.extra) {
			if t.act(b.id).Clicked(gtx) {
				hit = true
				if !b.busy && !b.disabled {
					b.run()
				}
			}
		}
		if !t.rows[i].Clicked(gtx) || hit {
			continue
		}
		t.cursor = i
		if it.click != nil {
			it.click()
		} else {
			t.unfold(it.key)
		}
	}
	return len(items), enter
}

// unfold opens the row key names, shutting the one open, or shuts it when it
// is the one open.
func (t *chatTools) unfold(key string) {
	if key == "" {
		return
	}
	if t.detail == key {
		t.detail = ""
	} else {
		t.detail = key
	}
	t.showTools, t.focus = false, true
}

// itemList is head over items, then the trailing lines in the same scroll,
// and foot pinned under them.
func (u *window) itemList(gtx C, th *ui.Theme, t *chatTools, head layout.Widget, items []panelItem, trailing []layout.Widget, foot layout.Widget) D {
	t.ensureRows(len(items))
	var lines []layout.Widget
	at := 0
	for i, it := range items {
		if it.heading != "" {
			top := ui.Space(2)
			if len(lines) == 0 {
				top = 0
			}
			lines = append(lines, u.pathTip(th, t, it.path, it.file, panelHeading(th, it.heading, it.file, top)))
		}
		if i == t.cursor {
			at = len(lines)
		}
		lines = append(lines, func(gtx C) D { return u.itemView(gtx, th, t, i, it) })
	}
	if t.moved {
		t.list.ScrollTo(max(at-2, 0))
		t.moved = false
	}
	return t.scrolled(gtx, th, head, append(lines, trailing...), foot)
}

// pathTip is w with path in its tooltip where w shows it cut short.
func (u *window) pathTip(th *ui.Theme, t *chatTools, path, shown string, w layout.Widget) layout.Widget {
	if path == "" || path == shown {
		return w
	}
	return func(gtx C) D {
		if t.tipsOf == nil {
			t.tipsOf = map[string]*ui.Tooltip{}
		}
		tip, ok := t.tipsOf[path]
		if !ok {
			tip = new(ui.Tooltip)
			t.tipsOf[path] = tip
		}
		return th.Tooltip(&u.root, tip, path).Layout(gtx, w)
	}
}

// itemView is row i: folded, or unfolded in place on a card with what it
// holds under its line.
func (u *window) itemView(gtx C, th *ui.Theme, t *chatTools, i int, it panelItem) D {
	line := func(gtx C, th *ui.Theme) D { return u.itemLine(gtx, th, t, it) }
	if it.key == "" || it.key != t.detail || it.more == nil {
		return th.NavRow(gtx, &t.rows[i], i == t.cursor, panelRowH, ui.Space(2), line)
	}
	bg := th.Over(ui.Alpha(th.Accent, ui.GhostHoverFill))
	on := th.On(bg)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return widget.Border{Color: th.Border, Width: 1, CornerRadius: ui.RadiusLG}.Layout(gtx, func(gtx C) D {
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, bg, ui.RadiusLG) },
			func(gtx C) D { return u.cardLines(gtx, on, t, i, it, line) },
		)
	})
}

func (u *window) cardLines(gtx C, th *ui.Theme, t *chatTools, i int, it panelItem, line func(gtx C, th *ui.Theme) D) D {
	side := layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min.Y = 0
	row := t.rows[i].Layout(g, func(gtx C) D {
		return side.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.Y = gtx.Dp(panelRowH)
			return layout.W.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return line(gtx, th)
			})
		})
	})
	call := m.Stop()
	children := []layout.FlexChild{layout.Rigid(func(C) D {
		call.Add(gtx.Ops)
		return row
	})}
	more := it.more(th)
	for n, w := range more {
		if n == len(more)-1 && len(it.extra) > 0 {
			w = t.withButtons(th, w, it.extra)
		}
		children = append(children, layout.Rigid(func(gtx C) D { return side.Layout(gtx, w) }))
	}
	if len(more) == 0 && len(it.extra) > 0 {
		w := t.withButtons(th, nil, it.extra)
		children = append(children, layout.Rigid(func(gtx C) D { return side.Layout(gtx, w) }))
	}
	return layout.Inset{Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

// withButtons is line with buttons at its end, or on a line of their own
// under it where they would leave it less than half the card.
func (t *chatTools) withButtons(th *ui.Theme, line layout.Widget, buttons []panelButton) layout.Widget {
	return func(gtx C) D {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints.Min.X, g.Constraints.Min.Y = 0, 0
		var row []layout.FlexChild
		for i, b := range buttons {
			if i > 0 {
				row = append(row, ui.Gap(1.5))
			}
			row = append(row, layout.Rigid(t.button(th, b)))
		}
		d := layout.Flex{Alignment: layout.Middle}.Layout(g, row...)
		call := m.Stop()
		placed := func(C) D {
			call.Add(gtx.Ops)
			return d
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		if line != nil && d.Size.X <= gtx.Constraints.Max.X/2 {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Flexed(1, line), ui.Gap(2), layout.Rigid(placed))
		}
		below := []layout.FlexChild{layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: ui.Space(1)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.E.Layout(gtx, placed)
			})
		})}
		if line != nil {
			below = append([]layout.FlexChild{layout.Rigid(line)}, below...)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, below...)
	}
}

func (t *chatTools) button(th *ui.Theme, b panelButton) layout.Widget {
	return func(gtx C) D {
		s := th.Button(t.act(b.id), b.label)
		s.Variant, s.Size, s.Busy, s.Disabled = b.variant, ui.SizeXS, b.busy, b.disabled
		return s.Layout(gtx)
	}
}

// itemLine is a row's line: its words, then its buttons and its switch.
func (u *window) itemLine(gtx C, th *ui.Theme, t *chatTools, it panelItem) D {
	row := []layout.FlexChild{layout.Flexed(1, func(gtx C) D { return it.body(gtx, th) })}
	for _, b := range it.buttons {
		row = append(row, ui.Gap(2), layout.Rigid(t.button(th, b)))
	}
	if tg := it.toggle; tg != nil {
		row = append(row, ui.Gap(2), layout.Rigid(func(gtx C) D { return u.toggleView(gtx, th, t.switchOf(tg.id), *tg) }))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
}

// toggleView draws the switch at what the backend said, never at what was
// clicked: itemActs reads the click before this sets the value back.
func (u *window) toggleView(gtx C, th *ui.Theme, s *panelSwitch, tg panelToggle) D {
	s.state.Value = tg.on
	sw := th.Switch(&s.state)
	sw.Size, sw.Disabled = ui.SwitchSizeSM, !tg.live
	draw := func(gtx C) D {
		return layout.Inset{Top: panelSwitchPad, Bottom: panelSwitchPad}.Layout(gtx, sw.Layout)
	}
	return th.Tooltip(&u.root, &s.tip, tg.tip).Layout(gtx, func(gtx C) D {
		if !tg.live {
			// no hand over a switch that does not turn
			return s.click.Clickable.Layout(gtx, draw)
		}
		return s.click.Layout(gtx, draw)
	})
}

// panelBody is a row's words: its name, what says more of it on the rest of
// the line and its facts muted at the end.
func panelBody(name ui.LabelStyle, desc ui.LabelStyle, meta string) func(gtx C, th *ui.Theme) D {
	return panelBodyOf(name, desc.Truncated().Layout, meta)
}

// unboundedLine is room no line of a row fills.
const unboundedLine = 1 << 24

// cutLabel is l on one line, telling cut whether the room fell short of it:
// what an unfolded row reads to say the whole of it again, so the row is laid
// out before what unfolds under it.
func cutLabel(l ui.LabelStyle, cut *bool) layout.Widget {
	l = l.Truncated()
	return func(gtx C) D {
		free := gtx
		free.Constraints = layout.Constraints{Max: image.Pt(unboundedLine, gtx.Constraints.Max.Y)}
		m := op.Record(gtx.Ops)
		whole := l.Layout(free)
		m.Stop()
		*cut = whole.Size.X > gtx.Constraints.Max.X
		return l.Layout(gtx)
	}
}

// saidWhole is whether an unfolded row says s again under its line: its line
// cut it, or it is more than one.
func saidWhole(s string, cut bool) bool {
	return cut || strings.Contains(strings.TrimSpace(s), "\n")
}

func panelBodyOf(name ui.LabelStyle, desc layout.Widget, meta string) func(gtx C, th *ui.Theme) D {
	return func(gtx C, th *ui.Theme) D {
		row := []layout.FlexChild{
			layout.Rigid(toolsName(name.Truncated().Layout)),
			ui.Gap(2),
			layout.Flexed(1, desc),
		}
		if meta != "" {
			row = append(row, ui.Gap(toolsMetaGap), layout.Rigid(th.Text(ui.TextXS, meta).Muted().Layout))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	}
}

// panelName is a row's name, muted on one that is off.
func panelName(th *ui.Theme, s string, off bool) ui.LabelStyle {
	l := th.Text(ui.TextSM, cleanLine(s)).Weight(font.Medium)
	if off {
		return l.Muted()
	}
	return l
}

// panelHeading is a group's label over its rows, and its file muted beside
// it.
func panelHeading(th *ui.Theme, label, file string, top unit.Dp) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: top, Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.Y = gtx.Dp(ui.Space(5))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.SW.Layout(gtx, func(gtx C) D {
				row := []layout.FlexChild{layout.Rigid(th.Text(ui.TextXS, label).Weight(font.SemiBold).Muted().Layout)}
				if file != "" {
					row = append(row, ui.Gap(2), layout.Flexed(1, th.Text(ui.TextXS, file).Mono().Muted().Truncated().Layout))
				}
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, row...)
			})
		})
	}
}
