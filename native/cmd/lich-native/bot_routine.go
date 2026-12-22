package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icBot        = icons.Lucide("bot")
	icBotPaused  = icons.Lucide("pause")
	icRoutine    = icons.Lucide("repeat")
	icRoutineAt  = icons.Lucide("clock")
	icRoutineDel = icons.Lucide("trash-2")
)

var (
	routineRowHeight = ui.Space(11)
	// routineFieldW is the form's short fields: an interval, an hour ("09:00"
	// in mono) or a number of minutes.
	routineFieldW = ui.Space(18)
	routineDoesH  = ui.Space(24)
)

// What wakes a routine, the form's Wakes. A routine's mode is one of the
// schedules or, for routineOnEvent, the event itself.
const (
	routineEvery   = "every"
	routineAt      = "at"
	routineOnEvent = "event"
)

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
	days       [7]ui.Bool
	back       ui.Clickable
	run        ui.Clickable
	remove     ui.Clickable
	cancel     ui.Clickable
	save       ui.Clickable
	more       ui.Clickable
	// checkOpen shows the check command, folded behind its line.
	checkOpen bool
	list      widget.List
	// opened is the routine as the form opened on it: Run now runs the saved
	// one, so it waits while they differ.
	opened api.Routine
	// model and effort are the routine's own, "" for its bot's; chip draws
	// them in the Runs on row, set by the tab each frame.
	model, effort string
	chip          layout.Widget
}

// start opens the form on r, or for a new routine on every half hour of the
// weekdays.
func (f *routineForm) start(r api.Routine) {
	f.open, f.editing, f.checkOpen = true, r.ID, r.Check != ""
	f.model, f.effort = r.Model, r.Effort
	f.typed, f.mode = map[string]string{}, ""
	f.list.Position = layout.Position{}
	f.event.Close()
	for _, e := range []*widget.Editor{&f.name, &f.value, &f.from, &f.to, &f.base, &f.label} {
		e.SingleLine = true
	}
	f.name.SetText(r.Name)
	if r.Event != "" && r.Name == eventTitle(r.Event) {
		f.name.SetText("")
	}
	if r.ID == "" {
		f.pick(routineEvery)
	} else {
		f.pick(routineMode(r))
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
	f.opened, _ = f.routine(r.SessionID)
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
		r.Filter = eventFilter(in)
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

// eventFilter is the filter the form shows for its event: one left from
// another event would match nothing, unseen.
func eventFilter(in routineFields) api.RoutineFilter {
	f := api.RoutineFilter{Base: strings.TrimSpace(in.base), Label: strings.TrimSpace(in.label), Drafts: in.drafts}
	switch in.mode {
	case api.EventIssueOpened:
		f.Base, f.Drafts = "", false
	case api.EventRunFinished:
		f.Drafts = false
	}
	return f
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
// on which days, and who added it when the bot did. An event routine says its
// event, unless its name does, how often lich looks and its filters.
func routineWhen(r api.Routine, by string) string {
	var parts []string
	switch {
	case r.Event != "":
		if title := eventTitle(r.Event); title != r.Name {
			parts = append(parts, title)
		}
		parts = append(parts, i18n.T("bots.routine.looks", i18n.Args{"count": r.Every}))
		parts = append(parts, routineFilters(r.Filter)...)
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

func routineFilters(f api.RoutineFilter) []string {
	var parts []string
	if f.Base != "" {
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

// routineStands is what a routine's row ends with: its run in flight, the
// bot's pause, or when it runs next.
func routineStands(bot api.Bot, r api.Routine, now time.Time) string {
	inFlight := bot.Running != "" && bot.Running == r.Name
	switch {
	case inFlight && bot.RunState == api.RunWaiting:
		return i18n.T("bots.outcome.waiting")
	case inFlight:
		return i18n.T("bots.outcome.running")
	case botPaused(bot, now):
		return i18n.T("bots.tab.paused")
	}
	return routineNext(r, now)
}

// routineRow is one routine: its glyph, its name over when it runs, and when
// it runs next. A click opens it.
func (t *botTab) routineRow(gtx C, th *ui.Theme, id string, bot api.Bot, r api.Routine) D {
	sv, _ := t.session(id)
	now := time.Now()
	next := routineStands(bot, r, now)
	return th.NavRow(gtx, t.row(r.ID), false, routineRowHeight, botRowPad, func(gtx C, th *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(iconGlyph(routineGlyph(r), th.MutedForeground)),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.Y = 0
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(th.Text(ui.TextXS, r.Name).Weight(font.Medium).Truncated().Layout),
					layout.Rigid(th.Text(ui.Text2XS, routineWhen(r, sv.Label)).Leading(text2XSLeading).Muted().Truncated().Layout),
				)
			}),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.Text2XS, next).Leading(text2XSLeading).Mono().Muted().Layout),
		)
	})
}
