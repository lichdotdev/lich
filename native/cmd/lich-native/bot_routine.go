package main

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icBot        = icons.BotMark()
	icBotPaused  = icons.Lucide("pause")
	icRoutine    = icons.Lucide("repeat")
	icRoutineAt  = icons.Lucide("clock")
	icRoutineDel = icons.Lucide("trash-2")
)

var (
	routineRowHeight = ui.Space(11)
	// routineFieldW is the form's short fields: an interval, an hour ("09:00"
	// in mono) or a number of minutes, routineFieldNarrow in a narrow dock.
	routineFieldW      = ui.Space(18)
	routineFieldNarrow = ui.Space(17)
	routineDoesH       = ui.Space(19)
)

// What wakes a routine, the form's Wakes. A routine's mode is one of the
// schedules or, for routineOnEvent, the event itself.
const (
	routineEvery   = "every"
	routineAt      = "at"
	routineOnEvent = "event"
)

// newFrom and newTo are the hours a new routine that repeats starts with.
const newFrom, newTo = "09:00", "18:00"

// weekOrder is the form's day toggles, Monday first, as time.Weekday numbers:
// the order a week reads in the languages lich ships.
var weekOrder = []int{1, 2, 3, 4, 5, 6, 0}

// routineForm is the page a routine is made and edited on, in the tab's place.
// mode is an event of api.RoutineEvents, routineEvery or routineAt.
type routineForm struct {
	open    bool
	editing string
	mode    string
	wakes   ui.Enum
	// typed keeps, by wakes, what value held before another was picked.
	typed      map[string]string
	event      ui.DropdownPanelState
	events     map[string]*ui.Clickable
	name       widget.Editor
	value      widget.Editor
	from       widget.Editor
	to         widget.Editor
	prompt     widget.Editor
	check      widget.Editor
	base       widget.Editor
	label      widget.Editor
	skipDrafts ui.Bool
	// writers and failed are api.RoutineFilter's; gitLab is whether the routine
	// looks at a GitLab repository, set by the tab each frame. A routine not on an
	// event yet follows each event's default until writersSet, the person's click.
	writers, failed    ui.Bool
	writersSet, gitLab bool
	days               [7]ui.Bool
	back               ui.Clickable
	run                ui.Clickable
	remove             ui.Clickable
	cancel             ui.Clickable
	save               ui.Clickable
	more               ui.Clickable
	// checkOpen shows the check command, folded behind its line, and whenOpen
	// the schedule's fields, folded behind its sentence.
	checkOpen, whenOpen bool
	whenFold            ui.Clickable
	list                widget.List
	// stored is the routine the form was filled from, or last saved, and filled
	// the fields as they were then, which an edit is told from.
	stored api.Routine
	filled routineEdit
	// asking is whether the foot asks what to do with the edit, then what
	// leaving goes on to, nil for the tab's page, and away whether it asks
	// because another session is on screen.
	asking, away bool
	then         func()
	discard      ui.Clickable
	// saving is the save in flight: the form stays until it is through, so a
	// refused one loses nothing.
	saving chan savedRoutine
	// on is the routine's switch, and turning what it was last set to until the
	// store says the same.
	on      ui.SwitchState
	turning *bool
	// moreRuns shows the last runs past lastRunsShown, which allRuns says are
	// out.
	moreRuns ui.Clickable
	allRuns  bool
	// model and effort are the routine's own, "" for its bot's; chip draws
	// them in the Runs on row, set by the tab each frame.
	model, effort string
	chip          layout.Widget
}

// start opens the form on r, or for a new routine on every half hour of the
// weekdays.
func (f *routineForm) start(r api.Routine) {
	f.open, f.editing, f.checkOpen, f.whenOpen = true, r.ID, r.Check != "", r.ID == ""
	f.asking, f.away, f.then, f.saving, f.turning, f.allRuns = false, false, nil, nil, nil, false
	f.list.Position = layout.Position{}
	f.event.Close()
	f.fill(r)
}

// fill puts r in the fields.
func (f *routineForm) fill(r api.Routine) {
	f.stored = r
	f.model, f.effort = r.Model, r.Effort
	f.typed, f.mode = map[string]string{}, ""
	f.failed.Value = r.Filter.Failed
	f.writers.Value, f.writersSet = r.Filter.Writers, false
	for _, e := range []*widget.Editor{&f.name, &f.value, &f.from, &f.to, &f.base, &f.label} {
		e.SingleLine = true
	}
	f.name.SetText(r.Name)
	if r.Event != "" && r.Name == eventTitle(r.Event) {
		f.name.SetText("")
	}
	f.from.SetText(r.ActiveFrom)
	f.to.SetText(r.ActiveTo)
	if r.ID == "" {
		f.from.SetText(newFrom)
		f.to.SetText(newTo)
		f.pick(routineEvery)
	} else {
		f.pick(routineMode(r))
		f.value.SetText(routineWhenText(r))
		if r.Event != "" {
			f.value.SetText(strconv.Itoa(r.Every))
		}
	}
	f.base.SetText(branchWords(r.Filter.Base))
	f.label.SetText(r.Filter.Label)
	f.skipDrafts.Value = !r.Filter.Drafts
	f.prompt.SetText(r.Prompt)
	f.check.SetText(r.Check)
	days := r.Days
	if r.ID == "" {
		days = []int{1, 2, 3, 4, 5}
	}
	for i, d := range weekOrder {
		f.days[i].Value = len(days) == 0 || slices.Contains(days, d)
	}
	f.filled = f.edit()
}

// routineEdit is all a person can change in the form, as it stands: a schedule
// or a routine not finished yet counts too.
type routineEdit struct {
	routineFields
	model, effort string
}

func (f *routineForm) edit() routineEdit { return routineEdit{f.held(), f.model, f.effort} }

// changed is whether the form holds what no save has.
func (f *routineForm) changed() bool {
	return !reflect.DeepEqual(f.edit(), f.filled)
}

// follow fills an untouched form again with a routine changed elsewhere, by
// its bot or in another window.
func (f *routineForm) follow(r api.Routine) {
	if !sameRoutine(r, f.stored) && !f.changed() && f.saving == nil {
		f.fill(r)
	}
}

// sameRoutine is whether a form would hold the same of a and b.
func sameRoutine(a, b api.Routine) bool {
	for _, r := range []*api.Routine{&a, &b} {
		r.Next, r.Seat, r.Off = 0, "", false
	}
	return reflect.DeepEqual(a, b)
}

// wakesOf is mode as the form's Wakes names it.
func wakesOf(mode string) string {
	if isEvent(mode) {
		return routineOnEvent
	}
	return mode
}

// pick sets what wakes the routine: value comes back as it was last typed for
// it, or as a new one suggests.
func (f *routineForm) pick(mode string) {
	was, now := wakesOf(f.mode), wakesOf(mode)
	if isEvent(mode) && f.stored.Event == "" && !f.writersSet {
		f.writers.Value = api.WritersByDefault(mode)
	}
	f.mode, f.wakes.Value = mode, now
	if was == now {
		return
	}
	f.typed[was] = f.value.Text()
	suggested := map[string]string{routineEvery: "30m", routineAt: "09:00", routineOnEvent: strconv.Itoa(api.EventEveryDefault)}
	value, ok := f.typed[now]
	if !ok {
		value = suggested[now]
	}
	f.value.SetText(value)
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
	if isEvent(f.mode) && strings.TrimSpace(name) == "" {
		name = eventTitle(f.mode)
	}
	in := f.held()
	in.name = name
	r, ok := routineFromForm(sessionID, f.editing, in)
	r.Model, r.Effort = f.model, f.effort
	return r, ok
}

func (f *routineForm) held() routineFields {
	return routineFields{
		name: f.name.Text(), mode: f.mode, value: f.value.Text(), days: f.picked(),
		from: f.from.Text(), to: f.to.Text(), prompt: f.prompt.Text(), check: f.check.Text(),
		base: f.base.Text(), label: f.label.Text(), drafts: !f.skipDrafts.Value,
		writers: f.writers.Value && namesAuthor(f.mode, f.gitLab), failed: f.failed.Value,
	}
}

// scheduled is whether the form's schedule is one, whatever else it lacks.
func (f *routineForm) scheduled() bool {
	in := f.held()
	in.name, in.prompt = "routine", "prompt"
	_, ok := routineFromForm("", "", in)
	return ok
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
	writers, failed   bool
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
		r.Filter = eventFilter(in)
		return r, err == nil && every >= api.EventEveryMin && r.Name != "" && r.Prompt != ""
	}
	if in.mode == routineAt {
		// Hours bound an interval alone.
		r.ActiveFrom, r.ActiveTo = "", ""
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

// eventFilter is the filter the form shows for its event: one left from
// another event would match nothing, unseen.
func eventFilter(in routineFields) api.RoutineFilter {
	f := api.RoutineFilter{Base: branchTyped(in.base), Label: strings.TrimSpace(in.label), Drafts: in.drafts,
		Writers: in.writers, Failed: in.failed && in.mode == api.EventRunFinished}
	switch in.mode {
	case api.EventIssueOpened:
		f.Base, f.Drafts = "", false
	case api.EventRunFinished:
		f.Drafts = false
	}
	return f
}

// namesAuthor is whether the forge says who an event's items come from, which a
// GitLab pipeline does not.
func namesAuthor(mode string, gitLab bool) bool {
	return mode != api.EventRunFinished || !gitLab
}

// branchWords is a filter's branch as the form's field holds it, and
// branchTyped what it means: api.BranchDefault stands there in words.
func branchWords(base string) string {
	if base == api.BranchDefault {
		return i18n.T("bots.kind.defaultBranch")
	}
	return base
}

func branchTyped(text string) string {
	base := strings.TrimSpace(text)
	// Any language's: the interface's may change while the form is open.
	if slices.ContainsFunc(i18n.Locales, func(l i18n.Locale) bool { return strings.EqualFold(base, i18n.In(l, "bots.kind.defaultBranch")) }) {
		return api.BranchDefault
	}
	return base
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

// routineWhen is routineSentence on the routine's row: an event its name says
// already is left out, and who added it follows when the bot did.
func routineWhen(r api.Routine, by string) string {
	when := routineSentence(r)
	if r.Event != "" && eventTitle(r.Event) == r.Name {
		when = sentence(routineParts(r)[1:])
	}
	if r.By != "" && by != "" {
		when += " · " + i18n.T("bots.routine.addedBy", i18n.Args{"name": by})
	}
	return when
}

// routineSentence is when a routine runs, in one sentence: "Every 30m,
// weekdays, 09:00 to 18:00".
func routineSentence(r api.Routine) string { return sentence(routineParts(r)) }

// sentence is parts one after the other, its first letter a capital.
func sentence(parts []string) string {
	return capitalized(strings.Join(parts, i18n.T("bots.routine.separator")))
}

func capitalized(s string) string {
	first, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return ""
	}
	return string(unicode.ToUpper(first)) + s[size:]
}

// routineParts are what routineSentence says: the event, how often lich looks
// and its filters, or the interval or clock, the days, an interval's hours and the check.
func routineParts(r api.Routine) []string {
	if r.Event != "" {
		return append([]string{eventTitle(r.Event), i18n.T("bots.routine.looks", i18n.Args{"count": r.Every})}, routineFilters(r.Filter)...)
	}
	parts := []string{i18n.T("bots.routine.every", i18n.Args{"when": routineWhenText(r)})}
	if r.Clock != "" {
		parts = []string{i18n.T("bots.routine.at", i18n.Args{"time": r.Clock})}
	}
	if len(r.Days) > 0 {
		parts = append(parts, daysSaid(r.Days))
	}
	if r.ActiveFrom != "" && r.Clock == "" {
		parts = append(parts, i18n.T("bots.routine.between", i18n.Args{"from": r.ActiveFrom, "to": r.ActiveTo}))
	}
	if r.Check != "" {
		parts = append(parts, i18n.T("bots.routine.checked"))
	}
	return parts
}

// daysSaid is a routine's days as its sentence says them: weekdays, weekends,
// one day by its name, else daysLabel.
func daysSaid(days []int) string {
	sorted := slices.Sorted(slices.Values(days))
	switch {
	case slices.Equal(sorted, []int{1, 2, 3, 4, 5}):
		return i18n.T("bots.routine.weekdays")
	case slices.Equal(sorted, []int{0, 6}):
		return i18n.T("bots.routine.weekends")
	case len(sorted) == 1:
		if names := strings.Split(i18n.T("bots.routine.onDay"), ","); sorted[0] < len(names) {
			return names[sorted[0]]
		}
	}
	return daysLabel(days, dayNames())
}

func routineFilters(f api.RoutineFilter) []string {
	var parts []string
	if f.Base == api.BranchDefault {
		parts = append(parts, i18n.T("bots.routine.intoDefault"))
	} else if f.Base != "" {
		parts = append(parts, i18n.T("bots.routine.into", i18n.Args{"base": f.Base}))
	}
	if f.Label != "" {
		parts = append(parts, f.Label)
	}
	return parts
}

// routineNext is when a routine runs next, short: in 12m, 14:30, tomorrow
// 09:00.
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
		return i18n.T("bots.routine.tomorrow", i18n.Args{"time": at.Format("15:04")})
	}
	return scheduleTipWhen(at, now)
}

// routineStands is what a routine's row ends with: its run in flight, that it
// is off, the bot's pause, or when it runs next.
func routineStands(bot api.Bot, r api.Routine, now time.Time) string {
	inFlight := bot.Running != "" && bot.Running == r.Name
	switch {
	case inFlight && bot.RunState == api.RunWaiting:
		return i18n.T("bots.outcome.waiting")
	case inFlight:
		return i18n.T("bots.outcome.running")
	case r.Off:
		return i18n.T("bots.routine.off")
	case botPaused(bot, now):
		return i18n.T("bots.tab.paused")
	}
	return routineNext(r, now)
}

// routineRow is one routine: its glyph, its name over when it runs, and when
// it runs next, dimmed while it is off. A click opens it.
func (t *botTab) routineRow(gtx C, th *ui.Theme, id string, bot api.Bot, r api.Routine) D {
	sv, _ := t.session(id)
	now := time.Now()
	next := routineStands(bot, r, now)
	glyph, name, when := th.MutedForeground, th.Foreground, th.MutedForeground
	if r.Off {
		glyph, name, when = th.Faint(), th.Dim(), th.Dim()
	}
	return th.NavRow(gtx, t.row(r.ID), false, routineRowHeight, botRowPad, func(gtx C, th *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(iconGlyph(routineGlyph(r), glyph)),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.Y = 0
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(th.Text(ui.TextXS, r.Name).In(name).Weight(font.Medium).Truncated().Layout),
					layout.Rigid(th.Text(ui.Text2XS, routineWhen(r, sv.Label)).In(when).Leading(text2XSLeading).Truncated().Layout),
				)
			}),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.Text2XS, next).Leading(text2XSLeading).Mono().Muted().Layout),
		)
	})
}
