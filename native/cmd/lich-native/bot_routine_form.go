package main

import (
	"image"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	// narrowBelow is the width of a form under which its schedule stacks: the
	// interval on a line of its own and the week's days smaller.
	narrowBelow = ui.Space(95)
	eventPickW  = ui.Space(80)
	// whenPad is the schedule card's padding, and whenRowH its height folded.
	whenPad  = ui.Space(3)
	whenRowH = ui.Space(9)
	// whenLabelW is the column of the schedule's labels, which a longer one in
	// another language widens up to whenLabelMax, then wraps.
	whenLabelW, whenLabelNarrow = ui.Space(18), ui.Space(13)
	whenLabelMax                = ui.Space(26)
	// chipPad is a chip's own padding, which hangs out of the line its words
	// stand on.
	chipPad = ui.Space(2)
	// dayNarrow is a day's side in a narrow dock, less where the labels leave
	// no room.
	dayNarrow = ui.Space(7)
	// smallInputH is the height of a field on the bot's pages.
	smallInputH = ui.Space(8)
)

var icFoldUp = icons.Lucide("chevron-up")

// The wake check's lines: it is one tall until typed in, and stops growing at
// checkRows; checkLeading is its line height.
const (
	checkRows    = 4
	checkLeading = unit.Sp(16)
)

func (f *routineForm) update(gtx C) {
	if f.wakes.Update(gtx) && f.wakes.Value != wakesOf(f.mode) {
		mode := f.wakes.Value
		if mode == routineOnEvent {
			mode = api.RoutineEvents[0]
		}
		f.pick(mode)
	}
	f.writersSet = f.writers.Update(gtx) || f.writersSet
	if f.more.Clicked(gtx) {
		f.checkOpen = !f.checkOpen
	}
	if f.whenFold.Clicked(gtx) {
		f.whenOpen = !f.whenOpen
	}
	// A schedule that cannot be one has no sentence to fold into.
	f.whenOpen = f.whenOpen || !f.scheduled()
	keepClock(&f.from)
	keepClock(&f.to)
	if f.mode == routineAt {
		keepClock(&f.value)
	}
}

// fields are the form's rows: its name, what it does, when it runs and what it
// runs on.
func (f *routineForm) fields(th *ui.Theme, root *ui.Root) []layout.Widget {
	name, does := i18n.T("bots.tab.namePlaceholder"), i18n.T("bots.tab.promptPlaceholder")
	if isEvent(f.mode) {
		name, does = eventTitle(f.mode), i18n.T("bots.kind.promptPlaceholder")
	}
	return []layout.Widget{
		underLabel(th, i18n.T("bots.tab.name"), smallInput(th, &f.name, name, 0)),
		underLabel(th, i18n.T("bots.tab.does"), f.does(th, does)),
		underLabel(th, i18n.T("bots.tab.whenRuns"), f.when(th, root)),
		chipRow(th.Text(ui.TextXS, i18n.T("bots.tab.runsOn")).Muted(), f.runsOn),
	}
}

func (f *routineForm) does(th *ui.Theme, hint string) layout.Widget {
	area := th.Textarea(&f.prompt, hint)
	area.MinHeight, area.MaxHeight, area.Size, area.Leading = routineDoesH, schedulePromptH, ui.TextXS, checkLeading
	return area.Layout
}

// when is the schedule as one sentence, or unfolded to its fields.
func (f *routineForm) when(th *ui.Theme, root *ui.Root) layout.Widget {
	if !f.whenOpen {
		return func(gtx C) D { return f.whenSaid(gtx, th) }
	}
	on := th.On(th.Raised())
	return func(gtx C) D {
		narrow := gtx.Constraints.Max.X < gtx.Dp(narrowBelow)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, on.Surface, ui.RadiusXL) },
			func(gtx C) D {
				return layout.UniformInset(whenPad).Layout(gtx, func(gtx C) D {
					rows := append([]layout.Widget{f.wakesRow(on, narrow)}, f.whenRows(gtx, on, root, narrow)...)
					return ui.Stack(3, rows...)(gtx)
				})
			})
	}
}

func (f *routineForm) whenSaid(gtx C, th *ui.Theme) D {
	r, _ := f.routine(f.stored.SessionID)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return f.whenFold.Layout(gtx, func(gtx C) D {
		on := th.On(th.Raised())
		if f.whenFold.Hovered() {
			on = th.On(th.Lifted())
		}
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, on.Surface, ui.RadiusXL) },
			func(gtx C) D {
				return layout.Inset{Left: whenPad, Right: whenPad, Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min.Y = gtx.Dp(whenRowH - ui.Space(4))
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(iconGlyph(routineGlyph(r), th.MutedForeground)), ui.Gap(2),
						layout.Flexed(1, func(gtx C) D {
							gtx.Constraints.Min.Y = 0
							return on.Text(ui.TextXS, routineSentence(r)).Wrapped().Layout(gtx)
						}),
						ui.Gap(2), layout.Rigid(iconGlyph(icChevronDown, on.Dim())))
				})
			})
	})
}

// wakesRow is Every, At or On an event, a schedule's value beside it unless
// the dock is narrow, and the way back to the sentence.
func (f *routineForm) wakesRow(th *ui.Theme, narrow bool) layout.Widget {
	group := th.ToggleGroup(&f.wakes,
		ui.ToggleItem{Value: routineEvery, Text: i18n.T("bots.tab.every")},
		ui.ToggleItem{Value: routineAt, Text: i18n.T("bots.tab.at")},
		ui.ToggleItem{Value: routineOnEvent, Text: i18n.T("bots.tab.onEvent")})
	group.Size, group.ItemHeight, group.ItemText = ui.ToggleSizeSM, ui.Space(6), ui.TextXS
	row := []layout.FlexChild{layout.Rigid(group.Layout)}
	if !narrow && !isEvent(f.mode) {
		row = append(row, ui.Gap(2), layout.Rigid(f.valueField(th, routineFieldW)))
	}
	row = append(row, ui.FlexSpace(), layout.Rigid(func(gtx C) D {
		return f.whenFold.Layout(gtx, func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Top: ui.Space(1.5), Bottom: ui.Space(1.5)}.Layout(gtx, iconGlyph(icFoldUp, th.Dim()))
		})
	}))
	return func(gtx C) D { return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...) }
}

func (f *routineForm) valueField(th *ui.Theme, width unit.Dp) layout.Widget {
	hint := i18n.T("bots.tab.everyHint")
	if f.mode == routineAt {
		hint = i18n.T("bots.tab.atHint")
	}
	return smallInput(th, &f.value, hint, width)
}

// whenRow is a row of the schedule: a label in the column they share, then its
// field, a chip hanging left to stand its words on the column. stacked is a
// field of several lines, the label on its first.
type whenRow struct {
	label   string
	field   layout.Widget
	stacked bool
}

// whenRows are the rows under the schedule's kind: an event's, or a clock's
// days, an interval's hours and its check.
func (f *routineForm) whenRows(gtx C, th *ui.Theme, root *ui.Root, narrow bool) []layout.Widget {
	if isEvent(f.mode) {
		pick, rows := f.eventPick(th, root), f.eventRows(th, narrow)
		if narrow {
			// Alone on its row, the longest event name fits; Every, At and
			// On an event above it already say "When".
			alone := func(gtx C) D { return layout.W.Layout(gtx, pick) }
			return append([]layout.Widget{alone}, laidRows(gtx, th, narrow, rows)...)
		}
		return laidRows(gtx, th, narrow, append([]whenRow{{label: i18n.T("bots.kind.when"), field: pick}}, rows...))
	}
	width, gap := routineFieldW, float32(2)
	var rows []whenRow
	if narrow {
		width, gap = routineFieldNarrow, 1.5
		label := i18n.T("bots.tab.interval")
		if f.mode == routineAt {
			label = i18n.T("bots.tab.time")
		}
		rows = append(rows, whenRow{label: label, field: f.valueField(th, width)})
	}
	rows = append(rows, whenRow{label: i18n.T("bots.tab.days"), field: func(gtx C) D { return f.dayToggles(gtx, th, narrow) }})
	if f.mode == routineEvery {
		rows = append(rows, whenRow{label: i18n.T("bots.tab.hours"), field: ui.Row(gap,
			smallInput(th, &f.from, newFrom, width),
			th.Text(ui.TextXS, "–").Muted().Layout,
			smallInput(th, &f.to, newTo, width))})
	}
	return append(laidRows(gtx, th, narrow, rows), f.checkFold(th))
}

// laidRows are rows with their labels in one column, as wide as the longest.
func laidRows(gtx C, th *ui.Theme, narrow bool, rows []whenRow) []layout.Widget {
	least := whenLabelW
	if narrow {
		least = whenLabelNarrow
	}
	column := gtx.Dp(least)
	for _, r := range rows {
		column = max(column, textWidth(gtx, th.Text(ui.TextXS, r.label))+gtx.Dp(ui.Space(2)))
	}
	column = min(column, gtx.Dp(whenLabelMax))
	out := make([]layout.Widget, len(rows))
	for i, r := range rows {
		align, first := layout.Middle, 0
		if r.stacked {
			align, first = layout.Start, gtx.Dp(smallInputH)
		}
		out[i] = func(gtx C) D {
			return layout.Flex{Alignment: align}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min = image.Pt(column, first)
					gtx.Constraints.Max.X = column
					return layout.W.Layout(gtx, func(gtx C) D {
						return layout.Inset{Right: ui.Space(2)}.Layout(gtx, th.Text(ui.TextXS, r.label).Muted().Wrapped().Layout)
					})
				}),
				layout.Flexed(1, func(gtx C) D {
					gtx.Constraints.Min.Y = 0
					return layout.W.Layout(gtx, r.field)
				}))
		}
	}
	return out
}

// eventRows are an event's own, under the event picked: which of its things
// count and how often lich looks.
func (f *routineForm) eventRows(th *ui.Theme, narrow bool) []whenRow {
	filter := func(e *widget.Editor, hint string) layout.Widget { return smallInput(th, e, hint, 0) }
	both := func(base, label string) layout.Widget {
		if narrow {
			return ui.Stack(2, filter(&f.base, base), filter(&f.label, label))
		}
		return ui.Columns(2, filter(&f.base, base), filter(&f.label, label))
	}
	check := func(box *ui.Bool, label string) layout.Widget {
		return func(gtx C) D { return checkLine(gtx, th, box, label) }
	}
	writers := check(&f.writers, i18n.T("bots.kind.writers"))
	only := i18n.T("bots.kind.only")
	var rows []whenRow
	switch f.mode {
	case api.EventIssueOpened:
		rows = append(rows, whenRow{label: only, field: filter(&f.label, i18n.T("bots.kind.label"))}, whenRow{field: writers})
	case api.EventRunFinished:
		boxes := []layout.Widget{check(&f.failed, i18n.T("bots.kind.failed"))}
		if namesAuthor(f.mode, f.gitLab) {
			boxes = append(boxes, writers)
		}
		rows = append(rows, whenRow{label: only, field: both(i18n.T("bots.kind.branch"), i18n.T("bots.kind.workflow")), stacked: narrow},
			whenRow{field: ui.Stack(2, boxes...)})
	default:
		rows = append(rows, whenRow{label: only, field: both(i18n.T("bots.kind.base"), i18n.T("bots.kind.label")), stacked: narrow},
			whenRow{field: ui.Stack(2, check(&f.skipDrafts, i18n.T("bots.kind.skipDrafts")), writers)})
	}
	return append(rows, whenRow{label: i18n.T("bots.kind.lookEvery"), field: func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(smallInput(th, &f.value, strconv.Itoa(api.EventEveryDefault), ui.Space(14))), ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, i18n.T("bots.kind.minutes")).Muted().Wrapped().Layout))
	}})
}

// checkLine is a checkbox on the first line of its label, at the form's own size.
func checkLine(gtx C, th *ui.Theme, box *ui.Bool, label string) D {
	return layout.Flex{Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(th.Checkbox(box).Layout), ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextXS, label).Leading(checkLeading).Wrapped().Layout))
}

// checkFold is the wake check behind its line: a mono field that grows as it is
// typed, with what its exit status means under it.
func (f *routineForm) checkFold(th *ui.Theme) layout.Widget {
	icon := icChevronRight
	if f.checkOpen {
		icon = icChevronDown
	}
	line := func(gtx C) D {
		return f.more.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(iconGlyph(icon, th.Dim())), ui.Gap(1.5),
				layout.Rigid(th.Text(ui.TextXS, i18n.T("bots.tab.checkFold")).Muted().Wrapped().Layout))
		})
	}
	if !f.checkOpen {
		return line
	}
	return ui.Stack(2, line, f.checkField(th), th.Text(ui.TextXS, i18n.T("bots.tab.checkHelp")).Muted().Wrapped().Layout)
}

func (f *routineForm) checkField(th *ui.Theme) layout.Widget {
	area := th.Textarea(&f.check, "")
	area.Compact, area.Mono, area.Size, area.Leading, area.PadY = true, true, ui.TextXS, checkLeading, ui.Space(1.5)
	area.MaxHeight = unit.Dp(checkRows*checkLeading) + 2*ui.Space(1.5)
	return area.Layout
}

// runsOn is the routine's model chip, nothing before the tab has set it.
func (f *routineForm) runsOn(gtx C) D {
	if f.chip == nil {
		return D{}
	}
	return f.chip(gtx)
}

func (f *routineForm) dayToggles(gtx C, th *ui.Theme, narrow bool) D {
	letters := strings.Split(i18n.T("bots.tab.dayLetters"), ",")
	gap, side := float32(1), unit.Dp(0)
	if narrow {
		gap = 0.5
		room := gtx.Constraints.Max.X - (len(weekOrder)-1)*gtx.Dp(ui.Space(gap))
		side = min(dayNarrow, gtx.Metric.PxToDp(room/len(weekOrder)))
	}
	row := make([]layout.Widget, len(weekOrder))
	for i := range weekOrder {
		t := th.Toggle(&f.days[i], letters[i%len(letters)])
		t.Size = ui.ToggleSizeSM
		if narrow {
			t.Height, t.PadX, t.TextSize = side, ui.Space(0.5), ui.TextXS
		}
		row[i] = func(gtx C) D {
			if narrow {
				// A toggle is at least its size's own square, unless there is
				// no room for it.
				gtx.Constraints.Max.X = gtx.Dp(side)
			}
			return t.Layout(gtx)
		}
	}
	return ui.Row(gap, row...)(gtx)
}

// underLabel is a field under its label.
func underLabel(th *ui.Theme, label string, field layout.Widget) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Left: botRowPad, Right: botRowPad}.Layout(gtx, ui.Stack(1.5, th.Text(ui.TextXS, label).Muted().Layout, field))
	}
}

// chipRow is a label with a chip at the row's end, hung out by its own padding
// so its words end where the fields do.
func chipRow(label ui.LabelStyle, chip layout.Widget) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Left: botRowPad, Right: botRowPad - chipPad}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(label.Layout), ui.Gap(2), layout.Flexed(1, ui.AlignEnd(chip)))
		})
	}
}

// hungLeft is a chip hung left by its own padding, its words on the line the
// fields above and under it start on.
func hungLeft(chip layout.Widget) layout.Widget {
	return func(gtx C) D {
		pad := gtx.Dp(chipPad)
		defer op.Offset(image.Pt(-pad, 0)).Push(gtx.Ops).Pop()
		gtx.Constraints.Max.X += pad
		d := chip(gtx)
		d.Size.X -= pad
		return d
	}
}

func smallInput(th *ui.Theme, e *widget.Editor, hint string, width unit.Dp) layout.Widget {
	in := th.Input(e, hint)
	in.Height, in.TextSize, in.Mono, in.Width = smallInputH, ui.TextXS, width != 0, width
	return in.Layout
}
