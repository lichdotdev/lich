package main

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The bot's two files, as lich writes them in its artifacts
// (internal/bots/routines.go).
const (
	botInstructionsFile = "INSTRUCTIONS.md"
	botMemoryFile       = "MEMORY.md"
)

// botHistory is how many runs the tab reads: a day's at the default limit,
// and room past it.
const botHistory = 100

// Row heights from the mockup's RoutineRow and RunRow.
var (
	routineRowHeight = ui.Space(11)
	runRowHeight     = ui.Space(7)
	botRoleWidth     = ui.Space(55)
	botLimitWidth    = ui.Space(12)
)

// botTab is the dock's Bot tab: the active session's role, routines, files and
// today's runs, or the way to make it a bot. The window hands it what it calls.
type botTab struct {
	bots       *botsStore
	artifacts  *artifactsTab
	client     func(id string) *backend.Client
	ctx        context.Context
	fail       func(error)
	invalidate func()
	session    func(id string) (sessionView, bool)
	// channels are the channels member id is in, thread a channel's messages
	// as read, seatOf the member a seat session answers for, open puts a
	// session on the stage and corner draws a session's status.
	channels   func(id string) []api.Channel
	thread     func(channelID string) ([]api.ChannelMessage, bool)
	readThread func(channelID string)
	seatOf     func(id string) (api.Channel, api.ChannelMember, bool)
	open       func(projectID, id string)
	// newBot opens New bot, from the tab with no session open.
	newBot func()
	corner func(gtx C, th *ui.Theme, sv *sessionView) D

	id                        string
	list                      widget.List
	role                      widget.Editor
	roleFocused               bool
	limit                     widget.Editor
	limitFocused              bool
	make, remove, resume, add ui.Clickable
	create                    ui.Clickable
	form                      routineForm
	rows                      map[string]*routineRowState
	look                      lookState
	seats                     map[string]*ui.Clickable

	mu      sync.Mutex
	history []api.RoutineRun
	seen    string
}

type routineRowState struct {
	click, run, more ui.Clickable
	menu             ui.MenuState
}

func (t *botTab) row(id string) *routineRowState {
	if t.rows == nil {
		t.rows = map[string]*routineRowState{}
	}
	r, ok := t.rows[id]
	if !ok {
		r = new(routineRowState)
		t.rows[id] = r
	}
	return r
}

// holdsKeys is whether a field or menu of the tab has the keys.
func (t *botTab) holdsKeys(gtx C) bool {
	if t == nil {
		return false
	}
	for _, e := range []*widget.Editor{&t.role, &t.limit, &t.form.name, &t.form.value, &t.form.from, &t.form.to, &t.form.prompt, &t.form.check} {
		if gtx.Focused(e) {
			return true
		}
	}
	for _, r := range t.rows {
		if r.menu.Opened() {
			return true
		}
	}
	return false
}

// follow resets what the tab holds of the session it showed when another one
// comes on screen.
func (t *botTab) follow(id string, bot api.Bot) {
	if id == t.id {
		return
	}
	t.id = id
	t.list.Axis = layout.Vertical
	t.role.SingleLine, t.role.Submit = true, true
	t.limit.SingleLine, t.limit.Submit = true, true
	t.role.SetText(bot.Role)
	t.limit.SetText(strconv.Itoa(bot.DailyLimit))
	t.form.open = false
	t.mu.Lock()
	t.history, t.seen = nil, "\x00"
	t.mu.Unlock()
}

func (t *botTab) do(id string, what func(context.Context, *backend.Client) error) {
	c := t.client(id)
	go func() {
		if err := what(t.ctx, c); err != nil {
			t.fail(err)
		}
	}()
}

// readHistory reads the bot's runs again when a run starts or ends.
func (t *botTab) readHistory(id string, bot api.Bot) {
	state := bot.Running + bot.RunState + strconv.Itoa(len(bot.Routines))
	if t.seen == state {
		return
	}
	t.seen = state
	c := t.client(id)
	go func() {
		runs, err := c.BotRuns(t.ctx, id, botHistory)
		if err != nil {
			return
		}
		t.mu.Lock()
		if t.id == id {
			t.history = runs
		}
		t.mu.Unlock()
		t.invalidate()
	}()
}

func (t *botTab) layout(gtx C, th *ui.Theme, root *ui.Root, id string) D {
	if id == "" {
		return t.noSession(gtx, th)
	}
	// A seat is the bot answering in a channel: its tab is the bot's.
	if _, m, ok := t.seatOf(id); ok {
		id = m.SessionID
	}
	bot, isBot := t.bots.of(id)
	t.follow(id, bot)
	if sv, _ := t.session(id); sv.Kind == "shell" {
		return dockEmpty(gtx, th, icBot, i18n.T("bots.tab.shell"))
	}
	if !isBot {
		return t.makeBot(gtx, th, id)
	}
	t.readHistory(id, bot)
	t.handle(gtx, id, bot)
	if t.form.open {
		return layout.Inset{Left: ui.Space(3), Right: ui.Space(3), Top: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return t.form.layout(gtx, th, id)
		})
	}
	rows := t.rowsOf(th, root, id, bot)
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				list := th.ScrollArea(&t.list)
				list.AnchorStrategy = material.Overlay
				return list.Layout(gtx, len(rows), func(gtx C, i int) D { return rows[i](gtx) })
			}),
			layout.Rigid(func(gtx C) D { return t.footer(gtx, th) }),
		)
	})
}

// makeBot is the tab of a session that is no bot: the role it would take and
// the button that makes it one.
func (t *botTab) makeBot(gtx C, th *ui.Theme, id string) D {
	role := strings.TrimSpace(t.role.Text())
	submitted := false
	for {
		ev, ok := t.role.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			submitted = true
		}
	}
	if (t.make.Clicked(gtx) || submitted) && role != "" {
		t.do(id, func(ctx context.Context, c *backend.Client) error { return c.SetBotRole(ctx, id, role) })
	}
	in := th.Input(&t.role, i18n.T("bots.tab.rolePlaceholder"))
	in.Height, in.TextSize, in.Width = ui.Space(8), ui.TextXS, botRoleWidth
	b := th.Button(&t.make, i18n.T("bots.tab.make"))
	b.Size, b.Disabled = ui.SizeSM, role == ""
	actions := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(in.Layout), ui.Gap(2), layout.Rigid(b.Layout))
	}
	sv, _ := t.session(id)
	title := i18n.T("bots.tab.makeTitle", i18n.Args{"label": sv.Label})
	return th.EmptyState(icBot, title, i18n.T("bots.tab.makeDescription"), actions).Layout(gtx)
}

// handle runs the tab's clicks and commits its fields.
func (t *botTab) handle(gtx C, id string, bot api.Bot) {
	if role := strings.TrimSpace(t.role.Text()); t.committed(gtx, &t.role, &t.roleFocused) && role != "" && role != bot.Role {
		t.do(id, func(ctx context.Context, c *backend.Client) error { return c.SetBotRole(ctx, id, role) })
	}
	if t.committed(gtx, &t.limit, &t.limitFocused) {
		if n, err := strconv.Atoi(strings.TrimSpace(t.limit.Text())); err == nil && n > 0 && n != bot.DailyLimit {
			t.do(id, func(ctx context.Context, c *backend.Client) error { return c.SetBotLimit(ctx, id, n) })
		} else {
			t.limit.SetText(strconv.Itoa(bot.DailyLimit))
		}
	}
	if t.remove.Clicked(gtx) {
		t.do(id, func(ctx context.Context, c *backend.Client) error { return c.SetBotRole(ctx, id, "") })
	}
	if t.resume.Clicked(gtx) {
		t.do(id, func(ctx context.Context, c *backend.Client) error { return c.ResumeBot(ctx, id) })
	}
	if t.add.Clicked(gtx) {
		t.form.start(api.Routine{})
	}
	t.handleForm(gtx, id)
	for _, r := range bot.Routines {
		row, rid := t.row(r.ID), r.ID
		if row.run.Clicked(gtx) {
			t.do(id, func(ctx context.Context, c *backend.Client) error { return c.RunRoutineNow(ctx, rid) })
		}
		if row.click.Clicked(gtx) {
			t.form.start(r)
		}
	}
}

func (t *botTab) handleForm(gtx C, id string) {
	f := &t.form
	if f.cancel.Clicked(gtx) {
		f.open = false
	}
	if r, ok := f.routine(id); f.save.Clicked(gtx) && ok {
		f.open = false
		t.do(id, func(ctx context.Context, c *backend.Client) error { _, err := c.SaveRoutine(ctx, r); return err })
	}
}

// committed reports whether e was submitted or lost the focus this frame;
// focused carries whether it had the focus the frame before.
func (t *botTab) committed(gtx C, e *widget.Editor, focused *bool) bool {
	done := false
	for {
		ev, ok := e.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			done = true
		}
	}
	now := gtx.Focused(e)
	if *focused && !now {
		done = true
	}
	*focused = now
	return done
}

func (t *botTab) rowsOf(th *ui.Theme, root *ui.Root, id string, bot api.Bot) []layout.Widget {
	rows := []layout.Widget{func(gtx C) D { return t.roleRow(gtx, th, root, id, bot) }}
	if bot.PausedUntil > time.Now().Unix() {
		rows = append(rows, func(gtx C) D { return t.pausedBanner(gtx, th, bot) })
	}
	rows = append(rows, func(gtx C) D {
		return sectionHeader(gtx, th, i18n.T("bots.tab.routines"), countText(len(bot.Routines)))
	})
	for _, r := range bot.Routines {
		rows = append(rows, func(gtx C) D { return t.routineRow(gtx, th, root, id, r) })
	}
	rows = append(rows, func(gtx C) D {
		b := th.Button(&t.add, i18n.T("bots.tab.addRoutine"))
		b.Icon, b.Variant, b.Size = icPlus, ui.VariantGhost, ui.SizeSM
		return layout.Inset{Left: ui.Space(1), Top: ui.Space(0.5)}.Layout(gtx, func(gtx C) D { return layout.W.Layout(gtx, b.Layout) })
	})
	rows = append(rows, t.seatRows(th, id)...)
	if files := t.files(id); len(files) > 0 {
		rows = append(rows, func(gtx C) D { return sectionHeader(gtx, th, i18n.T("bots.tab.files"), "") })
		for _, f := range files {
			rows = append(rows, func(gtx C) D { return t.artifacts.fileRow(gtx, th, root, id, id, f) })
		}
	}
	today := t.today(time.Now())
	count := i18n.T("bots.tab.ofLimit", i18n.Args{"count": countedRuns(today), "limit": bot.DailyLimit})
	rows = append(rows, func(gtx C) D { return sectionHeader(gtx, th, i18n.T("bots.tab.today"), count) })
	if len(today) == 0 {
		rows = append(rows, func(gtx C) D {
			return layout.Inset{Left: ui.Space(3), Top: ui.Space(1)}.Layout(gtx, th.Text(ui.TextXS, i18n.T("bots.tab.noRuns")).Muted().Layout)
		})
	}
	for _, run := range today {
		rows = append(rows, func(gtx C) D { return runRow(gtx, th, run) })
	}
	return rows
}

func countText(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// files are the bot's instructions, memory and channel notes among its
// artifacts.
func (t *botTab) files(id string) []backend.Artifact {
	var out []backend.Artifact
	all := t.artifacts.store.of(id)
	for _, name := range []string{botInstructionsFile, botMemoryFile} {
		for _, f := range all {
			if f.Name == name {
				out = append(out, f)
			}
		}
	}
	return append(out, channelFiles(all)...)
}

// today is the runs that started since local midnight, newest first.
func (t *botTab) today(now time.Time) []api.RoutineRun {
	y, m, d := now.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, now.Location()).Unix()
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []api.RoutineRun
	for _, r := range t.history {
		if r.Started >= midnight {
			out = append(out, r)
		}
	}
	return out
}

// countedRuns is how many of runs count against the daily limit: a skipped
// run never woke the bot.
func countedRuns(runs []api.RoutineRun) int {
	n := 0
	for _, r := range runs {
		if r.Outcome != api.RunSkipped {
			n++
		}
	}
	return n
}

// pausedBanner says why the bot's routines stopped: its day's limit, in
// ToneWait, or failures in a row, destructive, with the last one's words.
func (t *botTab) pausedBanner(gtx C, th *ui.Theme, bot api.Bot) D {
	tone := th.Destructive
	text := i18n.T("bots.tab.pausedFailures", i18n.Args{"count": bot.Failures})
	if bot.PausedReason == api.PausedLimit {
		tone = th.ToneWait
		text = i18n.T("bots.tab.pausedLimit", i18n.Args{"count": bot.DailyLimit})
	} else if why := t.lastFailure(); why != "" {
		text += ": " + why
	}
	resume := th.Button(&t.resume, i18n.T("bots.tab.resume"))
	resume.Variant, resume.Size = ui.VariantOutline, ui.SizeXS
	return layout.Inset{Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, th.Muted, ui.RadiusMD) },
			func(gtx C) D {
				return layout.Inset{Left: ui.Space(3), Right: ui.Space(3), Top: ui.Space(2.5), Bottom: ui.Space(2.5)}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return icBotPaused.Layout(gtx, ui.Space(3.5), tone) }),
						ui.Gap(2),
						layout.Flexed(1, para(th.Text(ui.TextXS, text).In(tone)).Layout),
						ui.Gap(2),
						layout.Rigid(resume.Layout),
					)
				})
			})
	})
}

func (t *botTab) lastFailure() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.history {
		if r.Outcome == api.RunFailed {
			return firstLine(strings.TrimSpace(r.Summary))
		}
	}
	return ""
}

// routineRow is one routine: its glyph, name and when, when it runs next, ▶
// to run it now and ⋯ for Run now, Edit and Delete. A click edits it.
func (t *botTab) routineRow(gtx C, th *ui.Theme, root *ui.Root, id string, r api.Routine) D {
	s := t.row(r.ID)
	rid := r.ID
	glyph := icRoutine
	if r.Clock != "" {
		glyph = icRoutineAt
	}
	entries := []ui.MenuEntry{
		{Label: i18n.T("bots.tab.runNow"), Icon: icRoutineRun, OnClick: func() {
			t.do(id, func(ctx context.Context, c *backend.Client) error { return c.RunRoutineNow(ctx, rid) })
		}},
		{Label: i18n.T("bots.tab.edit"), Icon: icRoutineEdit, OnClick: func() { t.form.start(r) }},
		{Kind: ui.MenuSeparator},
		{Label: i18n.T("bots.tab.delete"), Icon: icRoutineDel, Variant: ui.VariantDestructive, OnClick: func() {
			t.do(id, func(ctx context.Context, c *backend.Client) error { return c.DeleteRoutine(ctx, rid) })
		}},
	}
	run := th.Button(&s.run, "")
	run.Icon, run.Variant, run.Size = icRoutineRun, ui.VariantGhost, ui.SizeIconXS
	sv, _ := t.session(id)
	when := routineWhen(r, sv.Label)
	return th.NavRow(gtx, &s.click, t.form.open && t.form.editing == r.ID, routineRowHeight, ui.Space(2), func(gtx C, th *ui.Theme) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return glyph.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(th.Text(ui.TextSM, r.Name).Weight(font.Medium).Truncated().Layout),
					layout.Rigid(th.Text(ui.TextXS, when).Muted().Truncated().Layout),
				)
			}),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextXS, routineNext(r, time.Now())).Mono().Muted().Layout),
			ui.Gap(1),
			layout.Rigid(run.Layout),
			layout.Rigid(func(gtx C) D {
				return th.DropdownMenu(root, &s.menu, entries).Layout(gtx, func(gtx C) D {
					return th.CornerButton(&s.more, icGroupMore, s.menu.Opened()).Layout(gtx)
				})
			}),
		)
	})
}

// runRow is one run of today: its time, its outcome, the routine and what it
// said.
func runRow(gtx C, th *ui.Theme, run api.RoutineRun) D {
	tone := th.MutedForeground
	switch run.Outcome {
	case api.RunReported:
		tone = th.Primary
	case api.RunFailed:
		tone = th.Destructive
	case api.RunWaiting:
		tone = th.ToneWait
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	h := gtx.Dp(runRowHeight)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(th.Text(ui.TextXS, time.Unix(run.Started, 0).Format("15:04")).Muted().Mono().Layout),
			ui.Gap(2),
			layout.Rigid(th.TinyChip(runOutcomeText(run.Outcome), tone).Layout),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextXS, run.RoutineName).Weight(font.Medium).Layout),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, firstLine(run.Summary)).Muted().Truncated().Layout),
		)
	})
}

// footer is the tab's foot: how many runs a day the bot starts at most, a
// field, and Remove bot role.
func (t *botTab) footer(gtx C, th *ui.Theme) D {
	in := th.Input(&t.limit, "")
	in.Height, in.TextSize, in.Mono, in.Width, in.Borderless = ui.Space(7), ui.TextXS, true, botLimitWidth, true
	remove := th.Button(&t.remove, i18n.T("bots.tab.removeRole"))
	remove.Variant, remove.Size = ui.VariantGhost, ui.SizeXS
	return layout.Inset{Top: ui.Space(1), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(in.Layout),
			ui.Gap(1),
			layout.Flexed(1, th.Text(ui.TextXS, i18n.T("bots.tab.runsADay")).Muted().Layout),
			layout.Rigid(remove.Layout),
		)
	})
}

// botItem is the card menu's way to the Bot tab.
func botItem(sv *sessionView, act *sidebarAction) ui.MenuEntry {
	id := sv.ID
	label := i18n.T("bots.menu.make")
	if sv.role != "" {
		label = i18n.T("bots.menu.bot")
	}
	return ui.MenuEntry{Label: label, Icon: icBot, OnClick: func() { act.bot = id }}
}

// noSession is the tab with no session open: what it shows, and New bot.
func (t *botTab) noSession(gtx C, th *ui.Theme) D {
	if t.create.Clicked(gtx) {
		t.newBot()
	}
	b := th.Button(&t.create, i18n.T("bots.tab.newBot"))
	b.Variant, b.Size, b.Icon = ui.VariantOutline, ui.SizeSM, icPlus
	return layout.Center.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return dockEmpty(gtx, th, icBot, i18n.T("bots.tab.noSession")) }),
			layout.Rigid(b.Layout))
	})
}
