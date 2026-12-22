package main

import (
	"reflect"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

var (
	// routineLabelW is the column the labels of the tab's forms share, and
	// stackedBelow the width under which a label goes over its field instead,
	// so the week's seven days stay in the dock.
	routineLabelW = ui.Space(26)
	stackedBelow  = ui.Space(95)
	eventPickW    = ui.Space(80)
)

// The wake check's lines: it is one tall until typed in, and stops growing at
// checkRows; checkLeading is its line height.
const (
	checkRows    = 4
	checkLeading = unit.Sp(16)
)

// layout draws the form: its title with Run now, the fields, and Delete,
// Cancel and Save at its foot. running is the bot's run in flight.
func (f *routineForm) layout(gtx C, th *ui.Theme, root *ui.Root, sessionID, running string) D {
	f.update(gtx)
	r, ok := f.routine(sessionID)
	title := i18n.T("bots.tab.newRoutine")
	var run layout.Widget
	if f.editing != "" {
		title = f.opened.Name
		b := th.Button(&f.run, i18n.T("bots.tab.runNow"))
		b.Variant, b.Size = ui.VariantSecondary, ui.SizeXS
		b.Disabled = running == f.opened.Name || !reflect.DeepEqual(r, f.opened)
		run = b.Layout
	}
	fields := func(gtx C) D {
		return layout.Inset{Left: botRowPad, Right: botRowPad, Bottom: ui.Space(3)}.Layout(gtx, ui.Stack(3, f.fields(th, root)...))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(botPageHead(th, &f.back, title, run)),
		layout.Flexed(1, func(gtx C) D { return scrolled(gtx, th, &f.list, []layout.Widget{fields}) }),
		layout.Rigid(f.foot(th, ok)),
	)
}

func (f *routineForm) update(gtx C) {
	if f.wakes.Update(gtx) && f.wakes.Value != wakesOf(f.mode) {
		mode := f.wakes.Value
		if mode == routineOnEvent {
			mode = api.RoutineEvents[0]
		}
		f.pick(mode)
	}
	if f.more.Clicked(gtx) {
		f.checkOpen = !f.checkOpen
	}
	keepClock(&f.from)
	keepClock(&f.to)
	if f.mode == routineAt {
		keepClock(&f.value)
	}
}

// fields are the form's rows: an event's, which has no days, hours or check,
// or a schedule's.
func (f *routineForm) fields(th *ui.Theme, root *ui.Root) []layout.Widget {
	hint := i18n.T("bots.tab.namePlaceholder")
	if isEvent(f.mode) {
		hint = eventTitle(f.mode)
	}
	rows := []layout.Widget{
		labelledRow(th, i18n.T("bots.tab.name"), smallInput(th, &f.name, hint, 0)),
		labelledRow(th, i18n.T("bots.tab.wakes"), f.wakesField(th)),
	}
	runsOn := labelledRow(th, i18n.T("bots.tab.runsOn"), f.runsOn)
	if isEvent(f.mode) {
		rows = append(rows, f.eventFields(th, root)...)
		return append(rows, f.does(th, i18n.T("bots.kind.promptPlaceholder")), runsOn)
	}
	hours := ui.Row(2,
		smallInput(th, &f.from, "09:00", routineFieldW),
		th.Text(ui.TextXS, "–").Muted().Layout,
		smallInput(th, &f.to, "18:00", routineFieldW))
	return append(rows,
		labelledRow(th, i18n.T("bots.tab.days"), func(gtx C) D { return f.dayToggles(gtx, th) }),
		labelledRow(th, i18n.T("bots.tab.hours"), hours),
		f.does(th, i18n.T("bots.tab.promptPlaceholder")),
		runsOn,
		labelledRow(th, "", f.checkFold(th)))
}

// wakesField is Every, At or On an event, a schedule's value beside it or, in
// a dock too narrow for both, under it.
func (f *routineForm) wakesField(th *ui.Theme) layout.Widget {
	group := th.ToggleGroup(&f.wakes,
		ui.ToggleItem{Value: routineEvery, Text: i18n.T("bots.tab.every")},
		ui.ToggleItem{Value: routineAt, Text: i18n.T("bots.tab.at")},
		ui.ToggleItem{Value: routineOnEvent, Text: i18n.T("bots.tab.onEvent")})
	group.Size, group.ItemHeight, group.ItemText = ui.ToggleSizeSM, ui.Space(6), ui.TextXS
	children := []ui.WrapChild{ui.WrapItem(group.Layout)}
	switch f.mode {
	case routineEvery:
		children = append(children, ui.WrapItem(smallInput(th, &f.value, i18n.T("bots.tab.everyHint"), routineFieldW)))
	case routineAt:
		children = append(children, ui.WrapItem(smallInput(th, &f.value, i18n.T("bots.tab.atHint"), routineFieldW)))
	}
	return func(gtx C) D { return ui.Wrap{GapX: ui.Space(2), GapY: ui.Space(2)}.Layout(gtx, children...) }
}

func (f *routineForm) does(th *ui.Theme, hint string) layout.Widget {
	area := th.Textarea(&f.prompt, hint)
	area.MinHeight, area.MaxHeight, area.Size, area.Leading = routineDoesH, schedulePromptH, ui.TextXS, checkLeading
	return labelledRow(th, i18n.T("bots.tab.does"), area.Layout)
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
				layout.Rigid(iconGlyph(icon, th.MutedForeground)), ui.Gap(1.5),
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

func (f *routineForm) dayToggles(gtx C, th *ui.Theme) D {
	letters := strings.Split(i18n.T("bots.tab.dayLetters"), ",")
	row := make([]layout.Widget, len(weekOrder))
	for i := range weekOrder {
		t := th.Toggle(&f.days[i], letters[i%len(letters)])
		t.Size = ui.ToggleSizeSM
		row[i] = t.Layout
	}
	return ui.Row(1, row...)(gtx)
}

// foot is Delete for a routine there is, then Cancel and Add, or Save.
func (f *routineForm) foot(th *ui.Theme, ok bool) layout.Widget {
	cancel := th.Button(&f.cancel, i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantGhost
	label := i18n.T("bots.tab.add")
	if f.editing != "" {
		label = i18n.T("bots.tab.save")
	}
	save := th.Button(&f.save, label)
	save.Variant, save.Disabled = ui.VariantPrimary, !ok
	return func(gtx C) D {
		remove := layout.Spacer{}.Layout
		if f.editing != "" {
			remove = func(gtx C) D {
				return th.GhostTextButton(gtx, &f.remove, i18n.T("bots.tab.delete"), th.Destructive)
			}
		}
		return layout.Inset{Right: botRowPad, Top: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(remove), layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(cancel.Layout), ui.Gap(2), layout.Rigid(save.Layout))
		})
	}
}

// labelledRow is a label in the shared column, then its field, or over it in a
// dock narrower than stackedBelow. A row with no label keeps the column.
func labelledRow(th *ui.Theme, label string, field layout.Widget) layout.Widget {
	text := th.Text(ui.TextXS, label).Muted()
	return func(gtx C) D {
		if gtx.Constraints.Max.X < gtx.Dp(stackedBelow) {
			under := func(gtx C) D { return layout.W.Layout(gtx, field) }
			if label == "" {
				return under(gtx)
			}
			return ui.Stack(1.5, text.Layout, under)(gtx)
		}
		return layout.Flex{Alignment: layout.Start}.Layout(gtx,
			ui.FixedColumn(routineLabelW, func(gtx C) D {
				return layout.Inset{Top: ui.Space(2)}.Layout(gtx, text.Wrapped().Layout)
			}),
			ui.Gap(3),
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.Y = 0
				return layout.W.Layout(gtx, field)
			}),
		)
	}
}

func smallInput(th *ui.Theme, e *widget.Editor, hint string, width unit.Dp) layout.Widget {
	in := th.Input(e, hint)
	in.Height, in.TextSize, in.Mono, in.Width = ui.Space(8), ui.TextXS, width != 0, width
	return in.Layout
}

// eventFields are an event's own: which event, which of its things count and
// how often lich looks.
func (f *routineForm) eventFields(th *ui.Theme, root *ui.Root) []layout.Widget {
	filter := func(e *widget.Editor, hint string) layout.Widget { return smallInput(th, e, hint, 0) }
	rows := []layout.Widget{labelledRow(th, i18n.T("bots.kind.when"), f.eventPick(th, root))}
	switch f.mode {
	case api.EventIssueOpened:
		rows = append(rows, labelledRow(th, i18n.T("bots.kind.onlyIssues"), filter(&f.label, i18n.T("bots.kind.label"))))
	case api.EventRunFinished:
		rows = append(rows, labelledRow(th, i18n.T("bots.kind.onlyRuns"),
			ui.Columns(2, filter(&f.base, i18n.T("bots.kind.branch")), filter(&f.label, i18n.T("bots.kind.workflow")))))
	default:
		rows = append(rows,
			labelledRow(th, i18n.T("bots.kind.onlyPRs"),
				ui.Columns(2, filter(&f.base, i18n.T("bots.kind.base")), filter(&f.label, i18n.T("bots.kind.label")))),
			labelledRow(th, "", func(gtx C) D {
				return th.CheckRow(gtx, &f.skipDrafts, i18n.T("bots.kind.skipDrafts"), "")
			}))
	}
	look := ui.Row(2,
		smallInput(th, &f.value, strconv.Itoa(api.EventEveryDefault), routineFieldW),
		th.Text(ui.TextXS, i18n.T("bots.kind.minutes")).Muted().Layout)
	note := th.Text(ui.TextXS, i18n.T("bots.kind.footnote")).Muted().Wrapped().Layout
	return append(rows, labelledRow(th, i18n.T("bots.kind.lookEvery"), ui.Stack(2, look, note)))
}
