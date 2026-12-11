package main

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icBot         = icons.Lucide("bot")
	icBotPaused   = icons.Lucide("pause")
	icRoutine     = icons.Lucide("repeat")
	icRoutineAt   = icons.Lucide("clock")
	icRoutineDel  = icons.Lucide("trash-2")
	icRoutineRun  = icons.Lucide("play")
	icRoutineEdit = icons.Lucide("pencil")
	icCheckCmd    = icons.Lucide("terminal")
)

// routineHourW is an hour field of the form's Hours row: "09:00" in mono.
var routineHourW = ui.Space(16)

// routineFieldW is the form's short fields, an interval or a clock: the
// mockup's 80dp.
var routineFieldW = ui.Space(20)

// Routine modes, the form's Every/At toggle.
const (
	routineEvery = "every"
	routineAt    = "at"
)

// weekOrder is the form's day toggles, Monday first, as time.Weekday numbers:
// the order a week reads in the languages lich ships.
var weekOrder = []int{1, 2, 3, 4, 5, 6, 0}

// routineForm is the Bot tab's inline New routine / Edit routine form: first
// what wakes the bot (mode ""), then that kind's fields. mode is an event of
// api.RoutineEvents, routineEvery or routineAt.
type routineForm struct {
	open       bool
	editing    string
	mode       string
	name       widget.Editor
	value      widget.Editor
	from       widget.Editor
	to         widget.Editor
	prompt     widget.Editor
	check      widget.Editor
	base       widget.Editor
	label      widget.Editor
	skipDrafts ui.Bool
	days       [7]ui.Bool
	cancel     ui.Clickable
	save       ui.Clickable
	back       ui.Clickable
	more       ui.Clickable
	// moreOpen shows a schedule's days, hours and check, folded behind their
	// summary.
	moreOpen bool
	kinds    map[string]*ui.Clickable
	// model and effort are the routine's own, "" for its bot's; chip draws
	// them in the Runs on row, set by the tab each frame.
	model, effort string
	chip          layout.Widget
}

// start opens the form on r: its kind's fields, or for a new routine the list
// of what can wake the bot.
func (f *routineForm) start(r api.Routine) {
	f.open, f.editing, f.moreOpen = true, r.ID, false
	f.model, f.effort = r.Model, r.Effort
	if f.kinds == nil {
		f.kinds = map[string]*ui.Clickable{}
	}
	for _, e := range []*widget.Editor{&f.name, &f.value, &f.from, &f.to, &f.base, &f.label} {
		e.SingleLine = true
	}
	f.name.SetText(r.Name)
	f.mode = ""
	if r.ID != "" {
		f.mode = routineMode(r)
		f.value.SetText(routineWhenText(r))
		if r.Event != "" {
			f.value.SetText(strconv.Itoa(r.Every))
		}
	}
	f.base.SetText(r.Filter.Base)
	f.label.SetText(r.Filter.Label)
	f.skipDrafts.Value = !r.Filter.Drafts
	f.from.SetText(r.ActiveFrom)
	f.to.SetText(r.ActiveTo)
	f.prompt.SetText(r.Prompt)
	f.check.SetText(r.Check)
	days := r.Days
	if r.ID == "" {
		days = []int{1, 2, 3, 4, 5}
	}
	for i, d := range weekOrder {
		f.days[i].Value = len(days) == 0 || slices.Contains(days, d)
	}
}

func (f *routineForm) picked() []int {
	var days []int
	for i, d := range weekOrder {
		if f.days[i].Value {
			days = append(days, d)
		}
	}
	slices.Sort(days)
	if len(days) == len(weekOrder) {
		return nil
	}
	return days
}

func (f *routineForm) routine(sessionID string) (api.Routine, bool) {
	name := f.name.Text()
	if isEvent(f.mode) {
		name = eventTitle(f.mode)
	}
	r, ok := routineFromForm(sessionID, f.editing, routineFields{
		name: name, mode: f.mode, value: f.value.Text(), days: f.picked(),
		from: f.from.Text(), to: f.to.Text(), prompt: f.prompt.Text(), check: f.check.Text(),
		base: f.base.Text(), label: f.label.Text(), drafts: !f.skipDrafts.Value,
	})
	r.Model, r.Effort = f.model, f.effort
	return r, ok
}

// routineMode is the form's kind for r.
func routineMode(r api.Routine) string {
	switch {
	case r.Event != "":
		return r.Event
	case r.Clock != "":
		return routineAt
	}
	return routineEvery
}

func isEvent(mode string) bool { return slices.Contains(api.RoutineEvents, mode) }

// routineFields is what the form holds, as typed.
type routineFields struct {
	name, mode, value string
	days              []int
	from, to          string
	prompt, check     string
	base, label       string
	drafts            bool
}

// routineFromForm is the routine the form describes, false while it cannot
// be one: Every takes an interval (30m, 2h, 1h30), At a clock time, an event
// a whole number of minutes between looks.
func routineFromForm(sessionID, id string, in routineFields) (api.Routine, bool) {
	r := api.Routine{ID: id, SessionID: sessionID, Name: strings.TrimSpace(in.name), Prompt: strings.TrimSpace(in.prompt),
		Check: strings.TrimSpace(in.check), Days: in.days, ActiveFrom: strings.TrimSpace(in.from), ActiveTo: strings.TrimSpace(in.to)}
	if isEvent(in.mode) {
		every, err := strconv.Atoi(strings.TrimSpace(in.value))
		r.Event, r.Every, r.Check, r.Days, r.ActiveFrom, r.ActiveTo = in.mode, every, "", nil, "", ""
		r.Filter = api.RoutineFilter{Base: strings.TrimSpace(in.base), Label: strings.TrimSpace(in.label), Drafts: in.drafts}
		return r, err == nil && every >= api.EventEveryMin && r.Name != "" && r.Prompt != ""
	}
	every, clock, ok := parseRoutineWhen(in.value)
	if !ok || r.Name == "" || r.Prompt == "" || (in.mode == routineAt) != (clock != "") {
		return r, false
	}
	if (r.ActiveFrom == "") != (r.ActiveTo == "") || !isClock(r.ActiveFrom) || !isClock(r.ActiveTo) {
		return r, false
	}
	if len(in.days) == 0 && in.days != nil {
		return r, false
	}
	r.Every, r.Clock = every, clock
	return r, true
}

// clockTyped is what a clock field holds once typed: digits only, at most
// HH:MM, the colon put in after the hour; an hour typed with its own colon
// ("9:00") keeps it.
func clockTyped(s string) string {
	digits := func(s string, n int) string {
		var b strings.Builder
		for _, r := range s {
			if r >= '0' && r <= '9' && b.Len() < n {
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	if h, m, ok := strings.Cut(s, ":"); ok {
		return digits(h, 2) + ":" + digits(m, 2)
	}
	d := digits(s, 4)
	if len(d) <= 2 {
		return d
	}
	return d[:2] + ":" + d[2:]
}

// keepClock formats e as clockTyped, the caret at its end.
func keepClock(e *widget.Editor) {
	if t := e.Text(); clockTyped(t) != t {
		e.SetText(clockTyped(t))
		n := e.Len()
		e.SetCaret(n, n)
	}
}

func isClock(s string) bool {
	if s == "" {
		return true
	}
	_, err := time.Parse("15:04", s)
	return err == nil
}

// parseRoutineWhen reads 30m, 2h or 1h30 as an interval in minutes and 09:00
// as a clock time.
func parseRoutineWhen(raw string) (every int, clock string, ok bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if t, err := time.Parse("15:04", s); err == nil {
		return 0, t.Format("15:04"), true
	}
	if !strings.HasSuffix(s, "m") && !strings.HasSuffix(s, "h") && !strings.Contains(s, "h") {
		return 0, "", false
	}
	if strings.Contains(s, "h") && !strings.HasSuffix(s, "h") && !strings.HasSuffix(s, "m") {
		s += "m"
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < time.Minute {
		return 0, "", false
	}
	return int(d / time.Minute), "", true
}

func routineWhenText(r api.Routine) string {
	if r.Clock != "" {
		return r.Clock
	}
	if r.Every%60 == 0 {
		return fmt.Sprintf("%dh", r.Every/60)
	}
	return fmt.Sprintf("%dm", r.Every)
}

// dayNames are the week's short names in the interface language, Sunday
// first as time.Weekday counts.
func dayNames() []string { return strings.Split(i18n.T("bots.routine.days"), ",") }

// daysLabel names a routine's days: a run of three or more as its ends
// (Mon–Fri), the rest one by one.
func daysLabel(days []int, names []string) string {
	sorted := slices.Clone(days)
	// The week reads Monday first: Sunday closes it.
	slices.SortFunc(sorted, func(a, b int) int { return (a+6)%7 - (b+6)%7 })
	var parts []string
	for i := 0; i < len(sorted); {
		j := i
		for j+1 < len(sorted) && (sorted[j]+1)%7 == sorted[j+1] {
			j++
		}
		switch {
		case j-i >= 2:
			parts = append(parts, names[sorted[i]]+"–"+names[sorted[j]])
		default:
			for k := i; k <= j; k++ {
				parts = append(parts, names[sorted[k]])
			}
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}

// routineWhen is a routine's schedule on one line: when, inside which hours,
// on which days, and who added it when the bot did. An event routine says
// how often lich looks and its filters; its name is the event.
func routineWhen(r api.Routine, by string) string {
	var parts []string
	switch {
	case r.Event != "":
		parts = append([]string{i18n.T("bots.routine.looks", i18n.Args{"count": r.Every})}, routineFilters(r)...)
	case r.Clock != "":
		parts = []string{r.Clock}
	default:
		parts = []string{i18n.T("bots.routine.every", i18n.Args{"when": routineWhenText(r)})}
	}
	if more := routineMore(r); more != "" {
		parts = append(parts, more)
	}
	if r.By != "" && by != "" {
		parts = append(parts, i18n.T("bots.routine.addedBy", i18n.Args{"name": by}))
	}
	return strings.Join(parts, " · ")
}

// routineMore is a schedule's hours, days and check, joined, or "" for none.
func routineMore(r api.Routine) string {
	var parts []string
	if r.ActiveFrom != "" {
		parts = append(parts, r.ActiveFrom+"–"+r.ActiveTo)
	}
	if len(r.Days) > 0 {
		parts = append(parts, daysLabel(r.Days, dayNames()))
	}
	if r.Check != "" {
		parts = append(parts, i18n.T("bots.routine.checked"))
	}
	return strings.Join(parts, " · ")
}

func routineFilters(r api.Routine) []string {
	var parts []string
	f := r.Filter
	switch {
	case f.Base != "" && r.Event == api.EventRunFinished:
		parts = append(parts, i18n.T("bots.routine.onBranch", i18n.Args{"base": f.Base}))
	case f.Base != "":
		parts = append(parts, i18n.T("bots.routine.into", i18n.Args{"base": f.Base}))
	}
	if f.Label != "" {
		parts = append(parts, f.Label)
	}
	return parts
}

// routineNext is when a routine runs next, short: in 12m, 14:30, tomorrow.
func routineNext(r api.Routine, now time.Time) string {
	if r.Next == 0 {
		return ""
	}
	at := time.Unix(r.Next, 0)
	if left := at.Sub(now); left < time.Hour {
		return i18n.T("bots.routine.inMinutes", i18n.Args{"count": max(int(left.Minutes()), 1)})
	}
	y, m, d := now.Date()
	switch at.Sub(time.Date(y, m, d, 0, 0, 0, 0, now.Location())) / (24 * time.Hour) {
	case 0:
		return at.Format("15:04")
	case 1:
		return i18n.T("bots.routine.tomorrow")
	}
	return scheduleTipWhen(at, now)
}

func runOutcomeText(outcome string) string {
	switch outcome {
	case api.RunQuiet:
		return i18n.T("bots.outcome.quiet")
	case api.RunReported:
		return i18n.T("bots.outcome.reported")
	case api.RunFailed:
		return i18n.T("bots.outcome.failed")
	case api.RunSkipped:
		return i18n.T("bots.outcome.skipped")
	case api.RunWaiting:
		return i18n.T("bots.outcome.waiting")
	case api.RunStopped:
		return i18n.T("bots.outcome.stopped")
	}
	return i18n.T("bots.outcome.running")
}

// form is the inline routine form, laid out as the mockup's "Adding a
// routine": name, Every/At and its value, the days, the hours, the prompt and
// the check.
func (f *routineForm) layout(gtx C, th *ui.Theme, sessionID string) D {
	for _, k := range routineKinds {
		if clickable(f.kinds, k.mode).Clicked(gtx) {
			f.pick(k.mode)
		}
	}
	if f.back.Clicked(gtx) {
		f.mode = ""
	}
	if f.more.Clicked(gtx) {
		f.moreOpen = !f.moreOpen
	}
	switch {
	case f.mode == "":
		return f.kindList(gtx, th)
	case isEvent(f.mode):
		return f.eventForm(gtx, th, sessionID)
	}
	return f.scheduleForm(gtx, th, sessionID)
}

// scheduleForm is a schedule's fields: name, when, what it does, and its
// days, hours and check folded behind their summary.
func (f *routineForm) scheduleForm(gtx C, th *ui.Theme, sessionID string) D {
	keepClock(&f.from)
	keepClock(&f.to)
	hint := i18n.T("bots.tab.everyHint")
	if f.mode == routineAt {
		keepClock(&f.value)
		hint = i18n.T("bots.tab.atHint")
	}
	_, ok := f.routine(sessionID)
	area := th.Textarea(&f.prompt, i18n.T("bots.tab.promptPlaceholder"))
	area.MaxHeight = schedulePromptH
	rows := []layout.Widget{
		f.formHead(th),
		formField(th, i18n.T("bots.tab.name"), smallInput(th, &f.name, i18n.T("bots.tab.namePlaceholder"), 0)),
		formField(th, i18n.T("bots.tab."+f.mode), smallInput(th, &f.value, hint, routineFieldW)),
		formField(th, i18n.T("bots.tab.eachTime"), area.Layout),
		f.moreLine(th),
	}
	if f.moreOpen {
		rows = append(rows, f.moreFields(th))
	}
	return ui.Stack(3, append(rows, f.actions(th, ok))...)(gtx)
}

// routineLabelW is the column the labels of the form's rows share.
var routineLabelW = ui.Space(16)

// The wake check's lines: it is one tall until typed in, and stops growing at
// checkRows; checkLeading is its line height.
const (
	checkRows    = 4
	checkLeading = unit.Sp(16)
)

// labelledRow is a label in the shared column, then its field.
func labelledRow(th *ui.Theme, label string, field layout.Widget) layout.Widget {
	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(routineLabelW), gtx.Constraints.Min.Y))
				return layout.Inset{Top: ui.Space(1.5)}.Layout(gtx, th.Text(ui.TextXS, label).Muted().Layout)
			}),
			ui.Gap(2),
			layout.Flexed(1, field),
		)
	}
}

// checkField is the wake check: a mono field that grows to checkRows lines as
// it is typed, with what its exit status means under it.
func (f *routineForm) checkField(th *ui.Theme) layout.Widget {
	area := th.Textarea(&f.check, i18n.T("bots.tab.checkPlaceholder"))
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

// moreFields are a schedule's days, hours, wake check and model, each a
// labelled row.
func (f *routineForm) moreFields(th *ui.Theme) layout.Widget {
	hours := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(smallInput(th, &f.from, "09:00", routineHourW)), ui.Gap(2),
			layout.Rigid(th.Text(ui.TextXS, "–").Muted().Layout), ui.Gap(2),
			layout.Rigid(smallInput(th, &f.to, "18:00", routineHourW)),
		)
	}
	check := ui.Stack(1, f.checkField(th), th.Footnote(i18n.T("bots.tab.checkHelp")).Layout)
	return layout.Widget(ui.Stack(2,
		labelledRow(th, i18n.T("bots.tab.days"), func(gtx C) D { return f.dayToggles(gtx, th) }),
		labelledRow(th, i18n.T("bots.tab.hours"), hours),
		labelledRow(th, i18n.T("bots.tab.wakeIf"), check),
		labelledRow(th, i18n.T("bots.tab.runsOn"), f.runsOn),
	))
}

func smallInput(th *ui.Theme, e *widget.Editor, hint string, width unit.Dp) layout.Widget {
	in := th.Input(e, hint)
	in.Height, in.TextSize, in.Mono, in.Width = ui.Space(8), ui.TextXS, width != 0, width
	return in.Layout
}

// formField is a label over its field.
func formField(th *ui.Theme, label string, field layout.Widget) layout.Widget {
	return ui.Stack(1, th.Label(label).Layout, field)
}

// actions is Cancel and Add (Save while editing), at the form's end.
func (f *routineForm) actions(th *ui.Theme, ok bool) layout.Widget {
	cancel := th.Button(&f.cancel, i18n.T("common.action.cancel"))
	cancel.Variant, cancel.Size = ui.VariantGhost, ui.SizeSM
	label := i18n.T("bots.tab.add")
	if f.editing != "" {
		label = i18n.T("bots.tab.save")
	}
	save := th.Button(&f.save, label)
	save.Size, save.Disabled = ui.SizeSM, !ok
	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, layout.Spacer{}.Layout), layout.Rigid(cancel.Layout), ui.Gap(2), layout.Rigid(save.Layout))
	}
}

func (f *routineForm) dayToggles(gtx C, th *ui.Theme) D {
	letters := strings.Split(i18n.T("bots.tab.dayLetters"), ",")
	row := make([]layout.FlexChild, 0, 2*len(weekOrder))
	for i := range weekOrder {
		if i > 0 {
			row = append(row, ui.Gap(1))
		}
		t := th.Toggle(&f.days[i], letters[i%len(letters)])
		t.Size = ui.ToggleSizeSM
		row = append(row, layout.Rigid(t.Layout))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
}
