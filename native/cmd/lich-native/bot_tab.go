package main

import (
	"context"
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

// botHistory is how many runs the tab reads: all the backend keeps of a bot
// (runKeep), so the day's count is whole at any daily limit.
const botHistory = 500

var (
	// botRowPad is where every line of the tab starts: a row's text, a
	// section's label and a field's.
	botRowPad    = ui.Space(2)
	botMakeWidth = ui.Space(75)
	// botMargin is between the tab's lines and the island's edge.
	botMargin = ui.Space(2)
	// botDotSize is the dot of the bot's state and of a run.
	botDotSize = ui.Space(1.5)
)

// botTab is the dock's Bot tab: who the active session's bot is and what it
// does now over today's runs, its routines and its channels, on one page. The
// gear opens its settings and a routine opens its form, each in the page's
// place; a session that is no bot gets the way to make it one. The window
// hands it what it calls.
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
	looks      func(api.Channel) []string
	thread     func(channelID string) ([]api.ChannelMessage, bool)
	readThread func(channelID string)
	// gitLab is whether session id's repository is on GitLab.
	gitLab func(id string) bool
	seatOf func(id string) (api.Channel, api.ChannelMember, bool)
	open   func(projectID, id string)
	// newBot opens New bot, and nextLook is the look a bot made now would take.
	newBot   func()
	nextLook func() string
	// openMCPSettings opens Settings on the library's MCP servers;
	// libraryReads counts the library's loads (libraryStore.generation).
	openMCPSettings func()
	libraryReads    func() int
	corner          func(gtx C, th *ui.Theme, sv *sessionView) D
	// rename gives a session another name, everywhere it is shown.
	rename func(id, name string)

	id                string
	list              widget.List
	name, role        widget.Editor
	nameFocused       bool
	nameShown         string
	roleFocused       bool
	roleShown         string
	limit             widget.Editor
	limitFocused      bool
	limitShown        int
	spend             spendField
	make, resume, add ui.Clickable
	create            ui.Clickable
	gear              ui.IconActionState
	settings          botSettings
	form              routineForm
	// switched is closed once the last click on a routine's switch was
	// answered, which the next one waits for.
	switched chan struct{}
	rows     map[string]*ui.Clickable
	look     lookState
	seats    map[string]*ui.Clickable
	runtime  runtimePick
	// runs are the Today rows, opened the one unfolded (0 for none), openRun
	// its way to its session; md draws its report and link opens a link in it.
	// moreRuns shows the rows past runsShown, which
	// allRuns says are out.
	runs        map[int64]*ui.Clickable
	opened      int64
	openRun     ui.Clickable
	md          markdown.Cache
	link        func(url string)
	moreRuns    ui.Clickable
	allRuns     bool
	formRuntime runtimePick
	// providers is what each provider is born on and what its last chat
	// offered, which the runtime pickers list.
	providers *providerBook
	// logins are the logged-in profiles of a provider, one agent row each.
	logins func(kind string) []backend.Profile

	mcp     botMCPState
	secrets botSecrets
	// git is the settings' switches, push, tag and merge.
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

func (t *botTab) row(id string) *ui.Clickable {
	if t.rows == nil {
		t.rows = map[string]*ui.Clickable{}
	}
	return clickable(t.rows, id)
}

// holdsKeys is whether a field or menu of the tab has the keys.
func (t *botTab) holdsKeys(gtx C) bool {
	if t == nil {
		return false
	}
	for _, e := range append(t.form.editors(), &t.name, &t.role, &t.limit, &t.spend.Editor) {
		if gtx.Focused(e) {
			return true
		}
	}
	if t.secrets.form.holdsKeys(gtx) {
		return true
	}
	return t.look.panel.Opened() || t.runtime.picker.panel.Opened() || t.formRuntime.picker.panel.Opened() || t.form.event.Opened()
}

// follow resets what the tab holds of the session it showed when another one
// comes on screen.
func (t *botTab) follow(id string, bot api.Bot) {
	if id == t.id {
		return
	}
	t.id = id
	t.list.Axis = layout.Vertical
	t.name.SingleLine, t.name.Submit = true, true
	t.name.SetText("")
	t.nameShown = ""
	t.role.SingleLine, t.role.Submit = true, true
	t.limit.SingleLine, t.limit.Submit = true, true
	t.role.SetText(bot.Role)
	t.roleShown = bot.Role
	t.limit.SetText(strconv.Itoa(bot.DailyLimit))
	t.limitShown = bot.DailyLimit
	t.spend.SingleLine, t.spend.Submit = true, true
	t.spend.fill(spendLimitText(bot.Spend, i18n.Current()))
	t.form.open, t.settings.open = false, false
	t.opened, t.allRuns = 0, false
	t.list.Position = layout.Position{}
	t.mcp = botMCPState{}
	t.mu.Lock()
	t.memory = botMemoryState{gen: t.bots.memoryGeneration(id)}
	t.history, t.home, t.seen, t.gitWant = nil, api.BotFiles{}, "\x00", nil
	t.secrets = botSecrets{}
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

// readHistory reads the bot's runs again when one starts, waits or ends.
func (t *botTab) readHistory(id string, bot api.Bot) {
	state := bot.Running + bot.RunState + strconv.Itoa(len(bot.Routines)) + " " + strconv.Itoa(t.bots.runGeneration(id))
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
	// A seat is the bot answering in a channel, or running a routine of its
	// own: its tab is the bot's.
	if _, m, ok := t.seatOf(id); ok {
		id = m.SessionID
	}
	if r, ok := t.bots.ofRoutineSeat(id); ok && id != "" {
		id = r.SessionID
	}
	id = t.kept(id)
	if id == "" {
		t.form.open = false
		return t.noSession(gtx, th)
	}
	bot, isBot := t.bots.of(id)
	t.follow(id, bot)
	if sv, _ := t.session(id); sv.Kind == "shell" {
		return dockEmpty(gtx, th, i18n.T("bots.tab.shell"))
	}
	if !isBot {
		t.form.open, t.settings.open = false, false
		return t.makeBot(gtx, th, id)
	}
	t.readHistory(id, bot)
	t.handle(gtx, id, bot)
	switch {
	case t.form.open:
		sv, _ := t.session(id)
		t.form.gitLab = t.gitLab(id)
		t.form.chip = func(gtx C) D { return t.routineChip(gtx, th, root, sv) }
		return t.inset(gtx, func(gtx C) D { return t.routinePage(gtx, th, root, id, bot) })
	case t.settings.open:
		return t.inset(gtx, func(gtx C) D { return t.settingsPage(gtx, th, root, id, bot) })
	}
	rows := t.rowsOf(th, id, bot)
	return t.inset(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return t.head(gtx, th, root, id, bot) }),
			layout.Flexed(1, func(gtx C) D { return scrolled(gtx, th, &t.list, rows) }),
		)
	})
}

func (t *botTab) inset(gtx C, w layout.Widget) D {
	return layout.Inset{Left: ui.Space(2), Right: botMargin, Top: ui.Space(1), Bottom: ui.Space(2)}.Layout(gtx, w)
}

// scrolled is a page's rows in a list that scrolls. The list reaches over the
// tab's margin, so the bar stands there instead of on what ends the rows.
func scrolled(gtx C, th *ui.Theme, state *widget.List, rows []layout.Widget) D {
	return scrolledList(gtx, th, state, len(rows), func(gtx C, i int) D { return rows[i](gtx) })
}

// scrolledList is scrolled for a list too long to build every row's widget.
func scrolledList(gtx C, th *ui.Theme, state *widget.List, count int, row layout.ListElement) D {
	margin := gtx.Dp(botMargin)
	gtx.Constraints.Min.X += margin
	gtx.Constraints.Max.X += margin
	state.Axis = layout.Vertical
	list := th.ScrollArea(state)
	list.AnchorStrategy = material.Overlay
	// Thumb and padding fill the margin, a dp clear on each side.
	list.Track.MinorPadding = (botMargin - list.Indicator.MinorWidth) / 2
	d := list.Layout(gtx, count, func(gtx C, i int) D {
		return layout.Inset{Right: botMargin}.Layout(gtx, func(gtx C) D { return row(gtx, i) })
	})
	d.Size.X -= margin
	return d
}

// rowsOf is the page under the header: today's runs, the routines and, while
// the bot is in any, its channels.
func (t *botTab) rowsOf(th *ui.Theme, id string, bot api.Bot) []layout.Widget {
	rows := t.todayRows(th, t.today(time.Now()))
	rows = append(rows, botSection(th, i18n.T("bots.tab.routines"), countMeta(len(bot.Routines))))
	for _, r := range bot.Routines {
		rows = append(rows, func(gtx C) D { return t.routineRow(gtx, th, id, bot, r) })
	}
	rows = append(rows, func(gtx C) D {
		b := th.Button(&t.add, i18n.T("bots.tab.addRoutine"))
		b.Icon, b.Variant, b.Size = icPlus, ui.VariantGhost, ui.SizeXS
		return layout.Inset{Top: ui.Space(1)}.Layout(gtx, func(gtx C) D { return layout.W.Layout(gtx, b.Layout) })
	})
	if seats := t.seatRows(th, id); len(seats) > 0 {
		rows = append(rows, botSection(th, i18n.T("bots.tab.channels"), countMeta(len(seats))))
		rows = append(rows, seats...)
	}
	return rows
}

func countMeta(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// botSection is a section's label over its rows, meta muted at its right.
func botSection(th *ui.Theme, title, meta string) layout.Widget {
	return func(gtx C) D {
		heading := th.SectionHeading(title)
		return layout.Inset{Left: botRowPad, Right: botRowPad, Top: ui.Space(4), Bottom: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, heading.Layout),
				layout.Rigid(th.Text(ui.Text2XS, meta).Leading(text2XSLeading).Muted().Layout),
			)
		})
	}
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
	if t.create.Clicked(gtx) {
		t.newBot()
	}
	sv, _ := t.session(id)
	in := th.Input(&t.role, i18n.T("bots.tab.rolePlaceholder"))
	in.Height, in.TextSize = ui.Space(8), ui.TextXS
	b := th.Button(&t.make, i18n.T("bots.tab.make"))
	b.Disabled = role == ""
	other := th.Button(&t.create, i18n.T("bots.tab.newBot"))
	other.Variant = ui.VariantGhost
	title := th.Text(ui.TextBase, i18n.T("bots.tab.makeTitle", i18n.Args{"label": sv.Label})).Weight(font.SemiBold)
	return layout.Center.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(botMakeWidth))
		full := func(w layout.Widget) layout.FlexChild {
			return layout.Rigid(func(gtx C) D { gtx.Constraints.Min.X = gtx.Constraints.Max.X; return w(gtx) })
		}
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(lookWidget(t.nextLook(), botPose{name: poseIdle, still: true}, lookLarge)),
			ui.VGap(3),
			layout.Rigid(title.Wrapped().Centered().Layout),
			ui.VGap(1),
			layout.Rigid(th.Text(ui.TextXS, i18n.T("bots.tab.makeDescription")).Muted().Wrapped().Centered().Layout),
			ui.VGap(3),
			full(in.Layout),
			ui.VGap(2),
			full(b.Layout),
			ui.VGap(2),
			layout.Rigid(other.Layout),
		)
	})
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
	t.handleSpend(gtx, id, bot.Spend)
	if t.resume.Clicked(gtx) {
		t.do(id, func(ctx context.Context, c *backend.Client) error { return c.ResumeBot(ctx, id) })
	}
	if t.add.Clicked(gtx) {
		t.openForm(api.Routine{})
	}
	if t.gear.Click.Clicked(gtx) {
		t.openSettings()
	}
	t.handleSettings(gtx, id)
	t.handleForm(gtx, id, bot)
	for _, r := range bot.Routines {
		if t.row(r.ID).Clicked(gtx) {
			t.openForm(r)
		}
	}
}

// openForm opens the page of r, or of a new routine.
func (t *botTab) openForm(r api.Routine) {
	t.opened = 0
	t.form.start(r)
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
	b.Variant, b.Size, b.Icon = ui.VariantSecondary, ui.SizeSM, icPlus
	return layout.Center.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return dockEmpty(gtx, th, i18n.T("bots.tab.noSession")) }),
			layout.Rigid(b.Layout))
	})
}
