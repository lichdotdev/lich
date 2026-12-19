package main

import (
	"cmp"
	"context"
	"image"
	"strconv"
	"strings"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// botHistory is how many runs the tab reads: a day's at the default limit,
// and room past it.
const botHistory = 100

// Row heights from the mockup's RoutineRow and RunRow.
var (
	routineRowHeight = ui.Space(11)
	runRowHeight     = ui.Space(7)
	botRoleWidth     = ui.Space(55)
	botLimitWidth    = ui.Space(10)
)

// botPage is one of the tab's sub-tabs.
type botPage uint8

const (
	pageRoutines botPage = iota
	pageToday
	pageChannels
	pageFiles
	pageAccess
)

// botPageView is a sub-tab as this frame shows it: its name, its count and
// its rows.
type botPageView struct {
	page  botPage
	label string
	count int
	rows  []layout.Widget
}

// botTab is the dock's Bot tab: the active session's look, role and what it
// does next over its routines, today's runs, channels and files, one sub-tab
// at a time, or the way to make it a bot. The window hands it what it calls.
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
	// openMCPSettings opens Settings on the library's MCP servers;
	// libraryReads counts the library's loads (libraryStore.generation).
	openMCPSettings func()
	libraryReads    func() int
	corner          func(gtx C, th *ui.Theme, sv *sessionView) D

	id                string
	list              widget.List
	role              widget.Editor
	roleFocused       bool
	roleShown         string
	limit             widget.Editor
	limitFocused      bool
	limitShown        int
	make, resume, add ui.Clickable
	create, more      ui.Clickable
	menu              ui.MenuState
	tabs              ui.TabsState
	page              botPage
	form              routineForm
	rows              map[string]*routineRowState
	look              lookState
	seats             map[string]*ui.Clickable
	runtime           runtimePick
	// runs are the Today rows, opened the one unfolded (0 for none), openRun
	// its way to its session; md draws its report and link opens a link in it.
	runs        map[int64]*ui.Clickable
	opened      int64
	openRun     ui.Clickable
	md          markdown.Cache
	link        func(url string)
	formRuntime runtimePick
	// providers is what each provider is born on and what its last chat
	// offered, which the runtime pickers list.
	providers *providerBook
	// logins are the logged-in profiles of a provider, one agent row each.
	logins func(kind string) []backend.Profile

	mcp botMCPState
	// git is the Access sub-tab's switches, push, tag and merge.
	git [3]ui.SwitchState
	// gitWant is the switches as last clicked, until the bots event says so
	// or the call fails: two quick clicks build on each other. Under mu.
	gitWant *api.BotGit
	// gitQueue is the switch changes not sent yet, in click order, and
	// gitSending whether a goroutine is sending them: one at a time, so the
	// last click is the last the backend applies. Under mu.
	gitQueue   []gitCall
	gitSending bool
	// memory is what the bot's notes changed; codeFont the editors' font its
	// diffs are drawn in.
	memory   botMemoryState
	codeFont func() (string, unit.Sp)

	mu      sync.Mutex
	history []api.RoutineRun
	home    api.BotFiles
	seen    string
}

type routineRowState struct {
	click, run, more ui.Clickable
	menu             ui.MenuState
}

// edits is a click on the row itself: the row's click is under its ▶ and ⋯
// too, and a press on either is theirs.
func (s *routineRowState) edits(gtx C) bool {
	return s.click.Clicked(gtx) && !s.run.Hovered() && !s.more.Hovered()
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
	for _, e := range []*widget.Editor{&t.role, &t.limit, &t.form.name, &t.form.value, &t.form.from, &t.form.to, &t.form.prompt, &t.form.check, &t.form.base, &t.form.label} {
		if gtx.Focused(e) {
			return true
		}
	}
	if t.menu.Opened() {
		return true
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
	t.roleShown = bot.Role
	t.limit.SetText(strconv.Itoa(bot.DailyLimit))
	t.limitShown = bot.DailyLimit
	t.form.open = false
	t.page = pageRoutines
	t.mcp = botMCPState{}
	t.mu.Lock()
	t.memory = botMemoryState{gen: t.bots.memoryGeneration(id)}
	t.history, t.home, t.seen, t.gitWant = nil, api.BotFiles{}, "\x00", nil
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
		t.readHome(c, id)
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
	// A seat is the bot answering in a channel, or running a routine of its
	// own: its tab is the bot's.
	if _, m, ok := t.seatOf(id); ok {
		id = m.SessionID
	}
	if r, ok := t.bots.ofRoutineSeat(id); ok {
		id = r.SessionID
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
		sv, _ := t.session(id)
		t.form.chip = func(gtx C) D { return t.routineChip(gtx, th, root, sv) }
		return layout.Inset{Left: ui.Space(3), Right: ui.Space(3), Top: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return t.form.layout(gtx, th, id)
		})
	}
	pages := t.pages(th, root, id, bot)
	var rows []layout.Widget
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return t.roleRow(gtx, th, root, id, bot) }),
			layout.Rigid(func(gtx C) D { return t.pausedBanner(gtx, th, bot) }),
			layout.Rigid(func(gtx C) D {
				dims := t.tabStrip(gtx, th, pages)
				rows = pages[t.tabs.Selected].rows
				return dims
			}),
			ui.VGap(2),
			layout.Flexed(1, func(gtx C) D {
				list := th.ScrollArea(&t.list)
				list.AnchorStrategy = material.Overlay
				return list.Layout(gtx, len(rows), func(gtx C, i int) D { return rows[i](gtx) })
			}),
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
	// A field left as it was filled sends nothing: what an agent set while it
	// had the keys stays, and the sync below shows it.
	if role := strings.TrimSpace(t.role.Text()); t.committed(gtx, &t.role, &t.roleFocused) && role != "" && role != t.roleShown && role != bot.Role {
		t.roleShown = role
		t.do(id, func(ctx context.Context, c *backend.Client) error { return c.SetBotRole(ctx, id, role) })
	}
	t.syncRole(gtx, bot.Role)
	if t.committed(gtx, &t.limit, &t.limitFocused) {
		if n, err := strconv.Atoi(strings.TrimSpace(t.limit.Text())); err == nil && n > 0 && n != t.limitShown && n != bot.DailyLimit {
			t.limitShown = n
			t.do(id, func(ctx context.Context, c *backend.Client) error { return c.SetBotLimit(ctx, id, n) })
		} else {
			t.limit.SetText(strconv.Itoa(bot.DailyLimit))
			t.limitShown = bot.DailyLimit
		}
	}
	t.syncLimit(gtx, bot.DailyLimit)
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
		if row.edits(gtx) {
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

// syncRole fills the role field with a role the store changed, unless the
// person is typing in it.
func (t *botTab) syncRole(gtx C, role string) {
	if role != t.roleShown && !gtx.Focused(&t.role) {
		t.role.SetText(role)
		t.roleShown = role
	}
}

// syncLimit is syncRole for the daily limit field.
func (t *botTab) syncLimit(gtx C, limit int) {
	if limit != t.limitShown && !gtx.Focused(&t.limit) {
		t.limit.SetText(strconv.Itoa(limit))
		t.limitShown = limit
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

// pages are the sub-tabs this frame: Routines, Today and Access always,
// Channels and Files while the bot has any.
func (t *botTab) pages(th *ui.Theme, root *ui.Root, id string, bot api.Bot) []botPageView {
	routines := make([]layout.Widget, 0, len(bot.Routines)+1)
	for _, r := range bot.Routines {
		routines = append(routines, func(gtx C) D { return t.routineRow(gtx, th, root, id, bot, r) })
	}
	routines = append(routines, func(gtx C) D {
		b := th.Button(&t.add, i18n.T("bots.tab.addRoutine"))
		b.Icon, b.Variant, b.Size = icPlus, ui.VariantGhost, ui.SizeSM
		return layout.Inset{Left: ui.Space(1), Top: ui.Space(0.5)}.Layout(gtx, func(gtx C) D { return layout.W.Layout(gtx, b.Layout) })
	})
	today := t.today(time.Now())
	used := countedRuns(today)
	pages := []botPageView{
		{page: pageRoutines, label: i18n.T("bots.tab.routines"), count: len(bot.Routines), rows: routines},
		{page: pageToday, label: i18n.T("bots.tab.today"), count: used, rows: t.todayRows(th, today, used, bot.DailyLimit)},
	}
	if seats := t.seatRows(th, id); len(seats) > 0 {
		pages = append(pages, botPageView{page: pageChannels, label: i18n.T("bots.tab.channels"), count: len(seats), rows: seats})
	}
	if rows := t.homeRows(th, root, id); len(rows) > 0 {
		pages = append(pages, botPageView{page: pageFiles, label: i18n.T("bots.tab.files"), rows: rows})
	}
	return append(pages, botPageView{page: pageAccess, label: i18n.T("bots.tab.access"), rows: t.accessRows(th, id, bot)})
}

// todayRows are the day's usage against the limit over the day's runs.
func (t *botTab) todayRows(th *ui.Theme, today []api.RoutineRun, used, limit int) []layout.Widget {
	rows := []layout.Widget{func(gtx C) D { return t.usageRow(gtx, th, used, limit) }}
	if len(today) == 0 {
		rows = append(rows, func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Top: ui.Space(1)}.Layout(gtx, th.Text(ui.TextXS, i18n.T("bots.tab.noRuns")).Muted().Layout)
		})
	}
	for _, run := range today {
		rows = append(rows, func(gtx C) D { return t.runRow(gtx, th, run) })
	}
	return rows
}

// tabStrip draws the sub-tabs, each with its count, and keeps the one on
// screen when a sub-tab comes or goes.
func (t *botTab) tabStrip(gtx C, th *ui.Theme, pages []botPageView) D {
	t.tabs.Selected = 0
	for i, p := range pages {
		if p.page == t.page {
			t.tabs.Selected = i
		}
	}
	triggers := make([]ui.TabsTrigger, len(pages))
	for i, p := range pages {
		triggers[i] = ui.TabsTrigger{Text: p.label}
		if p.count > 0 {
			triggers[i].Trailing = th.Text(ui.TextXS, strconv.Itoa(p.count)).Muted().Layout
		}
	}
	gtx.Constraints.Min = image.Point{}
	tabs := th.Tabs(&t.tabs, triggers...)
	tabs.Variant = ui.TabsVariantGhost
	dims := tabs.Layout(gtx)
	changed := t.tabs.Changed()
	t.page = pages[t.tabs.Selected].page
	if changed && (t.page == pageFiles || t.page == pageAccess) {
		t.seen = "\x00"
		t.invalidate()
	}
	return dims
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
	if !botPaused(bot, time.Now()) {
		return D{}
	}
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

func botPaused(bot api.Bot, now time.Time) bool { return bot.PausedUntil > now.Unix() }

// routineRow is one routine: its glyph, name and when, when it runs next
// (paused while the bot is), ▶
// to run it now and ⋯ for Run now, Edit and Delete. A click edits it.
func (t *botTab) routineRow(gtx C, th *ui.Theme, root *ui.Root, id string, bot api.Bot, r api.Routine) D {
	s := t.row(r.ID)
	rid := r.ID
	glyph := routineGlyph(r)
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
	next := routineNext(r, time.Now())
	running := bot.Running != "" && bot.Running == r.Name
	switch {
	case running:
		next = i18n.T("bots.outcome.running")
	case botPaused(bot, time.Now()):
		next = i18n.T("bots.tab.paused")
	}
	run.Disabled = running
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
			layout.Rigid(th.Text(ui.TextXS, next).Mono().Muted().Layout),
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

// runRow is one run of today: its time, its outcome, the routine and the
// first line of what it said; a click opens the whole of it under the row.
func (t *botTab) runRow(gtx C, th *ui.Theme, run api.RoutineRun) D {
	if t.runs == nil {
		t.runs = map[int64]*ui.Clickable{}
	}
	click := t.runs[run.ID]
	if click == nil {
		click = &ui.Clickable{}
		t.runs[run.ID] = click
	}
	if click.Clicked(gtx) {
		if t.opened == run.ID {
			t.opened = 0
		} else {
			t.opened = run.ID
		}
	}
	open := t.opened == run.ID
	head := func(gtx C) D {
		return th.NavRow(gtx, click, open, runRowHeight, ui.Space(2), func(gtx C, th *ui.Theme) D { return runLine(gtx, th, run, open) })
	}
	if !open {
		return head(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(head),
		layout.Rigid(func(gtx C) D { return t.runReport(gtx, th, run) }),
	)
}

// runReport is a run's whole final message, then what it ran on and for how
// long, and the way to the session it ran in.
func (t *botTab) runReport(gtx C, th *ui.Theme, run api.RoutineRun) D {
	if t.openRun.Clicked(gtx) {
		chat := cmp.Or(run.Chat, run.SessionID)
		if sv, ok := t.session(chat); ok {
			t.open(sv.projectID, chat)
		}
	}
	var foot []string
	if run.Model != "" {
		foot = append(foot, run.Model)
	}
	if run.Effort != "" {
		foot = append(foot, run.Effort)
	}
	if run.Ended > run.Started {
		foot = append(foot, chatElapsed(time.Duration(run.Ended-run.Started)*time.Second))
	}
	body := strings.TrimSpace(run.Summary)
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(1.5), Bottom: ui.Space(2.5)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				if body == "" {
					return th.Text(ui.TextXS, i18n.T("bots.tab.noReport")).Muted().Layout(gtx)
				}
				return t.md.Layout(gtx, th, strconv.FormatInt(run.ID, 10), body, t.link)
			}),
			ui.VGap(2),
			layout.Rigid(func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, th.Text(ui.TextXS, strings.Join(foot, " · ")).Muted().Truncated().Layout),
					layout.Rigid(func(gtx C) D {
						return th.GhostTextButton(gtx, &t.openRun, i18n.T("bots.tab.openInChat"), th.MutedForeground)
					}),
				)
			}),
		)
	})
}

// runLine is a run's row: its time, its outcome, the routine and, folded, the
// first line of what it said.
func runLine(gtx C, th *ui.Theme, run api.RoutineRun, open bool) D {
	tone := th.MutedForeground
	switch run.Outcome {
	case api.RunReported:
		tone = th.Primary
	case api.RunFailed:
		tone = th.Destructive
	case api.RunWaiting:
		tone = th.ToneWait
	}
	said := firstLine(run.Summary)
	if open {
		said = ""
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextXS, time.Unix(run.Started, 0).Format("15:04")).Muted().Mono().Layout),
		ui.Gap(2),
		layout.Rigid(th.TinyChip(runOutcomeText(run.Outcome), tone).Layout),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextXS, run.RoutineName).Weight(font.Medium).Layout),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextXS, said).Muted().Truncated().Layout),
		layout.Rigid(func(gtx C) D {
			chevron := icChevronRight
			if open {
				chevron = icChevronDown
			}
			return chevron.Layout(gtx, ui.Space(3.5), th.MutedForeground)
		}),
	)
}

// usageRow is how many runs the day started against the daily limit, whose
// number is the field that sets it. The sentence comes whole from the
// catalog, so each language keeps its own order around the field.
func (t *botTab) usageRow(gtx C, th *ui.Theme, used, limit int) D {
	before, after, _ := strings.Cut(i18n.T("bots.tab.usage", i18n.Args{"count": used, "limit": "{limit}"}), "{limit}")
	in := th.Input(&t.limit, "")
	in.Height, in.TextSize, in.Mono, in.Width, in.Borderless = ui.Space(6), ui.TextXS, true, botLimitWidth, true
	words := func(text string) layout.FlexChild {
		return layout.Rigid(th.Text(ui.TextXS, strings.TrimSpace(text)).Muted().Layout)
	}
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			words(before),
			layout.Rigid(in.Layout),
			words(after),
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
