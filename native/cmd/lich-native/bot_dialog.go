package main

import (
	"context"
	"fmt"
	"image"
	"strconv"
	"strings"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icBot        = icons.Lucide("bot")
	icBotPaused  = icons.Lucide("circle-pause")
	icRoutine    = icons.Lucide("repeat")
	icRoutineAt  = icons.Lucide("clock")
	icRoutineDel = icons.Lucide("trash-2")
	// botBodyMax is the most of the window the dialog's body takes before it
	// scrolls: routines and history grow, the window does not.
	botBodyMax = ui.Space(120)
)

// botHistory is how many runs the dialog lists.
const botHistory = 20

// weekdayNames are how a routine's days are typed, in every language: the
// field is data, as a clock is.
var weekdayNames = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

// botDialog is the card's Make it a bot… / Bot…: the session's role, and for
// a bot its routines, their history and its daily limit.
type botDialog struct {
	id, label  string
	open       bool
	dialog     ui.DialogState
	body       widget.List
	role       widget.Editor
	editing    string
	name, when widget.Editor
	days       widget.Editor
	hours      widget.Editor
	prompt     widget.Editor
	check      widget.Editor
	limit      widget.Editor
	saveRole   ui.Clickable
	removeRole ui.Clickable
	cancel     ui.Clickable
	addRoutine ui.Clickable
	resume     ui.Clickable
	saveLimit  ui.Clickable
	runs, dels map[string]*ui.Clickable
	edits      map[string]*ui.Clickable
	// history is read off the frame; mu guards it.
	mu      sync.Mutex
	history []api.RoutineRun
	// seen is the bot's run state the history was read at: a change reads it again.
	seen string
}

func (d *botDialog) show(sv sessionView, bot api.Bot, isBot bool) {
	d.id, d.label, d.open = sv.ID, sv.Label, true
	if d.runs == nil {
		d.runs, d.dels, d.edits = map[string]*ui.Clickable{}, map[string]*ui.Clickable{}, map[string]*ui.Clickable{}
	}
	d.body.Axis = layout.Vertical
	d.role.SingleLine = true
	d.role.SetText(bot.Role)
	d.limit.SetText("")
	if isBot {
		d.limit.SetText(strconv.Itoa(bot.DailyLimit))
	}
	d.clearForm()
	d.mu.Lock()
	d.history, d.seen = nil, "\x00"
	d.mu.Unlock()
}

func (d *botDialog) clearForm() {
	d.editing = ""
	for _, e := range []*widget.Editor{&d.name, &d.when, &d.days, &d.hours, &d.check} {
		e.SingleLine = true
		e.SetText("")
	}
	d.prompt.SetText("")
}

func (d *botDialog) fill(r api.Routine) {
	d.editing = r.ID
	d.name.SetText(r.Name)
	d.when.SetText(routineWhenText(r))
	d.days.SetText(daysText(r.Days))
	d.hours.SetText("")
	if r.ActiveFrom != "" {
		d.hours.SetText(r.ActiveFrom + "-" + r.ActiveTo)
	}
	d.prompt.SetText(r.Prompt)
	d.check.SetText(r.Check)
}

// routineFromForm is the routine the form describes, false while it cannot
// be one.
func routineFromForm(sessionID, id, name, when, days, hours, prompt, check string) (api.Routine, bool) {
	r := api.Routine{ID: id, SessionID: sessionID, Name: strings.TrimSpace(name), Prompt: strings.TrimSpace(prompt), Check: strings.TrimSpace(check)}
	every, clock, ok := parseRoutineWhen(when)
	if !ok || r.Name == "" || r.Prompt == "" {
		return r, false
	}
	r.Every, r.Clock = every, clock
	if r.Days, ok = parseDays(days); !ok {
		return r, false
	}
	if h := strings.TrimSpace(hours); h != "" {
		from, to, found := strings.Cut(h, "-")
		if !found {
			return r, false
		}
		r.ActiveFrom, r.ActiveTo = strings.TrimSpace(from), strings.TrimSpace(to)
	}
	return r, true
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

func parseDays(raw string) ([]int, bool) {
	var days []int
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.ToLower(strings.TrimSpace(part))
		if part == "" {
			continue
		}
		i := -1
		for d, name := range weekdayNames {
			if strings.HasPrefix(part, name) {
				i = d
			}
		}
		if i < 0 {
			return nil, false
		}
		days = append(days, i)
	}
	return days, true
}

func daysText(days []int) string {
	var names []string
	for _, d := range days {
		names = append(names, weekdayNames[d])
	}
	return strings.Join(names, ",")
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

// routineSummary is a routine's schedule on one line: when, on which days,
// inside which hours, and when it runs next.
func routineSummary(r api.Routine, now time.Time) string {
	parts := []string{i18n.T("bots.routine.every", i18n.Args{"when": routineWhenText(r)})}
	if r.Clock != "" {
		parts[0] = r.Clock
	}
	if len(r.Days) > 0 {
		parts = append(parts, daysText(r.Days))
	}
	if r.ActiveFrom != "" {
		parts = append(parts, r.ActiveFrom+"–"+r.ActiveTo)
	}
	if r.Next != 0 {
		parts = append(parts, i18n.T("bots.routine.next", i18n.Args{"when": scheduleTipWhen(time.Unix(r.Next, 0), now)}))
	}
	return strings.Join(parts, " · ")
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

// layout draws the dialog over everything; lay it out before the content.
func (d *botDialog) layout(ctx context.Context, gtx C, th *ui.Theme, client *backend.Client, bots *botsStore, notify func(ui.Toast), invalidate func()) {
	if !d.open && !d.dialog.Animating(gtx) {
		return
	}
	bot, isBot := bots.of(d.id)
	c := client.For(d.id)
	do := func(what func() error) {
		go func() {
			if err := what(); err != nil {
				notify(ui.Toast{Variant: ui.ToastError, Title: i18n.T("bots.failed"), Description: err.Error()})
			}
		}()
	}
	if isBot && d.seen != bot.Running+bot.RunState {
		d.seen = bot.Running + bot.RunState
		id := d.id
		go func() {
			if runs, err := c.BotRuns(ctx, id, botHistory); err == nil {
				d.mu.Lock()
				d.history = runs
				d.mu.Unlock()
				invalidate()
			}
		}()
	}
	d.handle(gtx, c, bot, isBot, do)
	on := th.On(th.Popover)
	title, desc := i18n.T("bots.dialog.makeTitle"), i18n.T("bots.dialog.makeDescription", i18n.Args{"label": d.label})
	if isBot {
		title, desc = i18n.T("bots.dialog.title", i18n.Args{"label": d.label}), i18n.T("bots.dialog.description")
	}
	dialog := th.Dialog(&d.dialog, d.open, title, desc)
	if isBot {
		dialog.MaxWidth = ui.DialogWidthXL
	}
	dialog.Body = func(gtx C) D { return d.bodyOf(gtx, on, bot, isBot) }
	dialog.Actions, dialog.Lead = d.actions(on, isBot)
	if dialog.Layout(gtx) {
		d.open = false
	}
}

func (d *botDialog) handle(gtx C, c *backend.Client, bot api.Bot, isBot bool, do func(func() error)) {
	ctx, id := context.Background(), d.id
	if d.cancel.Clicked(gtx) {
		d.open = false
	}
	if d.saveRole.Clicked(gtx) && strings.TrimSpace(d.role.Text()) != "" {
		role := strings.TrimSpace(d.role.Text())
		do(func() error { return c.SetBotRole(ctx, id, role) })
		if !isBot {
			d.limit.SetText("")
		}
	}
	if d.removeRole.Clicked(gtx) {
		d.open = false
		do(func() error { return c.SetBotRole(ctx, id, "") })
	}
	if d.resume.Clicked(gtx) {
		do(func() error { return c.ResumeBot(ctx, id) })
	}
	if d.saveLimit.Clicked(gtx) {
		if n, err := strconv.Atoi(strings.TrimSpace(d.limit.Text())); err == nil {
			do(func() error { return c.SetBotLimit(ctx, id, n) })
		}
	}
	if r, ok := d.formRoutine(); ok && d.addRoutine.Clicked(gtx) {
		d.clearForm()
		do(func() error { _, err := c.SaveRoutine(ctx, r); return err })
	}
	for _, r := range bot.Routines {
		rid := r.ID
		if clickable(d.runs, rid).Clicked(gtx) {
			do(func() error { return c.RunRoutineNow(ctx, rid) })
		}
		if clickable(d.dels, rid).Clicked(gtx) {
			do(func() error { return c.DeleteRoutine(ctx, rid) })
		}
		if clickable(d.edits, rid).Clicked(gtx) {
			d.fill(r)
		}
	}
}

func (d *botDialog) formRoutine() (api.Routine, bool) {
	return routineFromForm(d.id, d.editing, d.name.Text(), d.when.Text(), d.days.Text(), d.hours.Text(), d.prompt.Text(), d.check.Text())
}

func (d *botDialog) actions(th *ui.Theme, isBot bool) ([]layout.Widget, layout.Widget) {
	cancel := th.Button(&d.cancel, i18n.T("bots.dialog.close"))
	cancel.Variant, cancel.Size = ui.VariantGhost, ui.SizeSM
	label := i18n.T("bots.dialog.make")
	if isBot {
		label = i18n.T("bots.dialog.saveRole")
	}
	save := th.Button(&d.saveRole, label)
	save.Size, save.Disabled = ui.SizeSM, strings.TrimSpace(d.role.Text()) == ""
	if !isBot {
		return []layout.Widget{cancel.Layout, save.Layout}, nil
	}
	remove := th.Button(&d.removeRole, i18n.T("bots.dialog.removeRole"))
	remove.Variant, remove.Size = ui.VariantDestructive, ui.SizeSM
	return []layout.Widget{cancel.Layout, save.Layout}, remove.Layout
}

func (d *botDialog) bodyOf(gtx C, th *ui.Theme, bot api.Bot, isBot bool) D {
	rows := []layout.Widget{func(gtx C) D { return d.roleField(gtx, th) }}
	if isBot {
		rows = append(rows, d.botRows(th, bot)...)
	}
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(botBodyMax))
	return th.ScrollArea(&d.body).Layout(gtx, len(rows), func(gtx C, i int) D {
		return layout.Inset{Bottom: ui.Space(4)}.Layout(gtx, rows[i])
	})
}

func (d *botDialog) roleField(gtx C, th *ui.Theme) D {
	input := th.Input(&d.role, i18n.T("bots.dialog.rolePlaceholder"))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(th.Label(i18n.T("bots.dialog.role")).Layout),
		ui.VGap(1.5),
		layout.Rigid(input.Layout),
	)
}

func (d *botDialog) botRows(th *ui.Theme, bot api.Bot) []layout.Widget {
	var rows []layout.Widget
	if bot.PausedUntil > time.Now().Unix() {
		rows = append(rows, func(gtx C) D { return d.pausedLine(gtx, th, bot) })
	}
	rows = append(rows, groupLabel(th, i18n.T("bots.dialog.routines")))
	if len(bot.Routines) == 0 {
		rows = append(rows, para(th.Text(ui.TextXS, i18n.T("bots.dialog.noRoutines")).Muted()).Layout)
	}
	for _, r := range bot.Routines {
		rows = append(rows, func(gtx C) D { return d.routineRow(gtx, th, r) })
	}
	rows = append(rows, func(gtx C) D { return d.form(gtx, th) })
	rows = append(rows, groupLabel(th, i18n.T("bots.dialog.history")))
	d.mu.Lock()
	history := d.history
	d.mu.Unlock()
	if len(history) == 0 {
		rows = append(rows, para(th.Text(ui.TextXS, i18n.T("bots.dialog.noRuns")).Muted()).Layout)
	}
	for _, run := range history {
		rows = append(rows, func(gtx C) D { return runRow(gtx, th, run) })
	}
	rows = append(rows, func(gtx C) D { return d.limitLine(gtx, th) })
	return rows
}

func groupLabel(th *ui.Theme, text string) layout.Widget {
	return th.Text(ui.Text2XS, strings.ToUpper(text)).Weight(font.SemiBold).Muted().Layout
}

func (d *botDialog) pausedLine(gtx C, th *ui.Theme, bot api.Bot) D {
	text := i18n.T("bots.dialog.pausedFailures")
	if bot.PausedReason == api.PausedLimit {
		text = i18n.T("bots.dialog.pausedLimit")
	}
	resume := th.Button(&d.resume, i18n.T("bots.dialog.resume"))
	resume.Variant, resume.Size = ui.VariantSecondary, ui.SizeXS
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return icBotPaused.Layout(gtx, ui.Space(3.5), th.ToneWait) }),
		ui.Gap(2),
		layout.Flexed(1, para(th.Text(ui.TextXS, text)).Layout),
		ui.Gap(2),
		layout.Rigid(resume.Layout),
	)
}

func (d *botDialog) routineRow(gtx C, th *ui.Theme, r api.Routine) D {
	glyph := icRoutine
	if r.Clock != "" {
		glyph = icRoutineAt
	}
	run := th.Button(clickable(d.runs, r.ID), i18n.T("bots.dialog.runNow"))
	run.Variant, run.Size = ui.VariantGhost, ui.SizeXS
	del := th.Button(clickable(d.dels, r.ID), "")
	del.Icon, del.Variant, del.Size = icRoutineDel, ui.VariantGhost, ui.SizeIconXS
	return th.NavRow(gtx, clickable(d.edits, r.ID), r.ID == d.editing, navRowHeight, navRowPadX, func(gtx C, th *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return glyph.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextSM, r.Name).Truncated().Layout),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, routineSummary(r, time.Now())).Muted().Mono().Truncated().Layout),
			layout.Rigid(run.Layout),
			layout.Rigid(del.Layout),
		)
	})
}

func (d *botDialog) form(gtx C, th *ui.Theme) D {
	field := func(e *widget.Editor, hint string, mono bool) layout.Widget {
		in := th.Input(e, hint)
		in.Mono = mono
		return in.Layout
	}
	_, ok := d.formRoutine()
	label := i18n.T("bots.dialog.addRoutine")
	if d.editing != "" {
		label = i18n.T("bots.dialog.saveRoutine")
	}
	add := th.Button(&d.addRoutine, label)
	add.Variant, add.Size, add.Disabled = ui.VariantSecondary, ui.SizeSM, !ok
	area := th.Textarea(&d.prompt, i18n.T("bots.dialog.promptPlaceholder"))
	area.MaxHeight = schedulePromptH
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(0.9, field(&d.name, i18n.T("bots.dialog.namePlaceholder"), false)), ui.Gap(2),
				layout.Flexed(1.4, field(&d.when, i18n.T("bots.dialog.whenPlaceholder"), true)), ui.Gap(2),
				layout.Flexed(1, field(&d.days, i18n.T("bots.dialog.daysPlaceholder"), true)), ui.Gap(2),
				layout.Flexed(1.1, field(&d.hours, i18n.T("bots.dialog.hoursPlaceholder"), true)),
			)
		}),
		ui.VGap(2),
		layout.Rigid(area.Layout),
		ui.VGap(2),
		layout.Rigid(field(&d.check, i18n.T("bots.dialog.checkPlaceholder"), true)),
		ui.VGap(2),
		layout.Rigid(func(gtx C) D {
			return layout.Flex{}.Layout(gtx, layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }), layout.Rigid(add.Layout))
		}),
	)
}

func runRow(gtx C, th *ui.Theme, run api.RoutineRun) D {
	tone := th.MutedForeground
	switch run.Outcome {
	case api.RunReported:
		tone = th.TonePass
	case api.RunFailed:
		tone = th.Destructive
	case api.RunWaiting:
		tone = th.ToneWait
	}
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextXS, time.Unix(run.Started, 0).Format("15:04")).Muted().Mono().Layout),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextXS, run.RoutineName).Layout),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextXS, runOutcomeText(run.Outcome)).In(tone).Layout),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextXS, run.Summary).Muted().Truncated().Layout),
	)
}

func (d *botDialog) limitLine(gtx C, th *ui.Theme) D {
	d.limit.SingleLine = true
	in := th.Input(&d.limit, "48")
	in.Mono = true
	save := th.Button(&d.saveLimit, i18n.T("bots.dialog.saveLimit"))
	save.Variant, save.Size = ui.VariantGhost, ui.SizeXS
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextXS, i18n.T("bots.dialog.dailyLimit")).Muted().Layout),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Max.X = gtx.Dp(ui.Space(16))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return in.Layout(gtx)
		}),
		ui.Gap(1),
		layout.Rigid(save.Layout),
	)
}

// botItem is the card menu's way to the bot dialog.
func botItem(sv *sessionView, act *sidebarAction) ui.MenuEntry {
	id := sv.ID
	label := i18n.T("bots.menu.make")
	if sv.role != "" {
		label = i18n.T("bots.menu.bot")
	}
	return ui.MenuEntry{Label: label, Icon: icBot, OnClick: func() { act.bot = id }}
}
