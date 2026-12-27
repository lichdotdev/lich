package main

import (
	"time"
	"unicode/utf8"

	"image"
	"slices"
	"strings"
	"sync"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// botLookTile is a look's tile in New bot: the 32dp still and room around it.
var botLookTile = ui.Space(11)

// botDialog is New bot: a session born with a name, a role, an agent and a
// look.
type botDialog struct {
	projectID  string
	open       bool
	dialog     ui.DialogState
	name, role widget.Editor
	kind       string
	kinds      []launchProvider
	kindMenu   ui.MenuState
	look       string
	tiles      map[string]*ui.Clickable
	// opened starts the preview's idle loop, picked the hop of the look
	// last clicked.
	opened, picked time.Time
	cancel, save   ui.Clickable
	// template is the catalog's bot New bot was filled from, nil for an empty
	// one, and switches its routines, those left on saved with the bot.
	template *api.BotTemplate
	switches []ui.SwitchState
	// folds unfold the routines' prompts, unfolded by the same index.
	folds    []ui.Clickable
	unfolded []bool
	// body scrolls the dialog's content where the window is too low for it.
	body widget.List

	// Fields under mu are written by the creation it starts: busy while it
	// runs, created the session it opened (a retry after a failed role does
	// not open a second one), done the bot to show once it all went through.
	mu      sync.Mutex
	busy    bool
	created string
	done    string
	// cannotRun is why the event routines of checking, the template shown,
	// would fail, "" when they would not.
	checking  *api.BotTemplate
	cannotRun string
}

func (d *botDialog) show(projectID string, kinds []launchProvider, look string) {
	d.projectID, d.open, d.kinds, d.look = projectID, true, kinds, look
	d.opened, d.picked = time.Now(), time.Time{}
	if d.tiles == nil {
		d.tiles = map[string]*ui.Clickable{}
	}
	d.name.SingleLine, d.role.SingleLine = true, true
	d.template, d.switches, d.folds, d.unfolded = nil, nil, nil, nil
	d.body = widget.List{Axis: layout.Vertical}
	d.name.SetText("")
	d.role.SetText("")
	d.kind = ""
	if len(kinds) > 0 {
		d.kind = kinds[0].id
	}
	d.mu.Lock()
	d.busy, d.created, d.done, d.checking, d.cannotRun = false, "", "", nil, ""
	d.mu.Unlock()
}

// botRoleLimit is the backend's roleLimit (internal/bots/schedule.go): a role
// is one line of at most this many characters.
const botRoleLimit = 40

// botReady is whether New bot can create: a name, a role the backend takes,
// and an agent.
func botReady(name, role, kind string) bool {
	return strings.TrimSpace(name) != "" && strings.TrimSpace(role) != "" && !roleTooLong(role) && kind != ""
}

// roleTooLong is a role the backend refuses: past botRoleLimit, or more than
// one line.
func roleTooLong(role string) bool {
	role = strings.TrimSpace(role)
	return utf8.RuneCountInString(role) > botRoleLimit || strings.ContainsAny(role, "\r\n")
}

// defaultLook is the look a new bot starts with: the one the project's bots
// use least, the earliest on a tie, as the backend picks (internal/bots).
func defaultLook(taken []string) string {
	best, fewest := api.Looks[0], len(taken)+1
	for _, look := range api.Looks {
		if n := countIn(taken, look); n < fewest {
			best, fewest = look, n
		}
	}
	return best
}

func countIn(list []string, v string) int {
	n := 0
	for _, x := range list {
		if x == v {
			n++
		}
	}
	return n
}

// newBotHere opens New bot on the shown project.
func (u *window) newBotHere() {
	p, ok := u.model.project()
	if !ok {
		return
	}
	u.newBot.show(p.ID, u.model.launchProviders(), u.nextLook())
}

// nextLook is the look a bot made now in the shown project would take.
func (u *window) nextLook() string {
	p, _ := u.model.project()
	var taken []string
	for _, s := range p.Sessions {
		if b, ok := u.model.bots.of(s.ID); ok {
			taken = append(taken, b.Look)
		}
	}
	return defaultLook(taken)
}

// newBotFrom opens New bot filled from a catalog template, on the person's
// default agent.
func (u *window) newBotFrom(t api.BotTemplate) {
	p, ok := u.model.project()
	if !ok {
		return
	}
	kinds := u.model.launchProviders()
	d := &u.newBot
	d.show(p.ID, kinds, t.Look)
	if kind := u.model.newSessionKind(); slices.ContainsFunc(kinds, func(k launchProvider) bool { return k.id == kind }) {
		d.kind = kind
	}
	d.name.SetText(t.Name)
	d.role.SetText(t.Role)
	d.template, d.switches = &t, make([]ui.SwitchState, len(t.Routines))
	d.folds, d.unfolded = make([]ui.Clickable, len(t.Routines)), make([]bool, len(t.Routines))
	d.mu.Lock()
	d.checking = &t
	d.mu.Unlock()
	var events []string
	for i, r := range t.Routines {
		d.switches[i].Value = true
		if r.Event != "" {
			events = append(events, r.Event)
		}
	}
	if len(events) > 0 {
		go u.checkBotEvents(d, &t, p, events)
	}
}

// checkBotEvents tells the open dialog why its event routines would fail.
func (u *window) checkBotEvents(d *botDialog, t *api.BotTemplate, p backend.Project, events []string) {
	err := u.client.For(p.ID).CheckBotEvents(u.ctx, p.Path, events)
	if err == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	// The dialog may have been opened on another template since.
	if d.checking == t {
		d.cannotRun = backend.ErrorText(err)
	}
	u.model.invalidate()
}

// layoutBotDialog draws New bot over everything.
func (u *window) layoutBotDialog(gtx C, th *ui.Theme) {
	d := &u.newBot
	if !d.open && !d.dialog.Animating(gtx) {
		return
	}
	d.mu.Lock()
	busy, done := d.busy, d.done
	d.done = ""
	d.mu.Unlock()
	if done != "" {
		d.open = false
		u.showBotTab(done)
	}
	if d.cancel.Clicked(gtx) {
		d.open = false
	}
	for _, look := range api.Looks {
		if clickable(d.tiles, look).Clicked(gtx) {
			d.look, d.picked = look, gtx.Now
		}
	}
	ok := botReady(d.name.Text(), d.role.Text(), d.kind) && !busy
	if d.save.Clicked(gtx) && ok && d.open {
		u.createBot(strings.TrimSpace(d.name.Text()), strings.TrimSpace(d.role.Text()), d.kind, d.look)
	}
	on := th.On(th.Popover)
	dialog := th.Dialog(&d.dialog, d.open, i18n.T("bots.newBot.title"), i18n.T("bots.newBot.description"))
	dialog.Root, dialog.Scroll = &u.root, &d.body
	dialog.Body = func(gtx C) D { return u.botDialogBody(gtx, on) }
	cancel := on.Button(&d.cancel, i18n.T("common.action.cancel"))
	cancel.Variant, cancel.Size = ui.VariantGhost, ui.SizeSM
	save := on.Button(&d.save, i18n.T("common.action.create"))
	save.Size, save.Disabled = ui.SizeSM, !ok
	dialog.Actions = []layout.Widget{cancel.Layout, save.Layout}
	if dialog.Layout(gtx) {
		d.open = false
	}
}

// createBot opens the session, named at birth, then gives it its role and
// look; a failure is a toast and leaves the dialog open to try again.
func (u *window) createBot(name, role, kind, look string) {
	d := &u.newBot
	d.mu.Lock()
	d.busy = true
	id := d.created
	d.mu.Unlock()
	instructions, routines := d.chosen()
	go func() {
		defer func() {
			d.mu.Lock()
			d.busy = false
			d.mu.Unlock()
			u.model.invalidate()
		}()
		c := u.client.For(d.projectID)
		makeBot := func(id string) error {
			d.mu.Lock()
			d.created = id
			d.mu.Unlock()
			if err := c.SetUpBot(u.ctx, api.SetUpBotOptions{SessionID: id, Role: role, Look: look, Instructions: instructions}); err != nil {
				return err
			}
			u.saveTemplateRoutines(c, name, id, routines)
			return nil
		}
		if id == "" {
			var ok bool
			if id, ok = u.addSession(launchRequest{kind: kind, label: name}, "", makeBot); !ok {
				return
			}
		} else if err := makeBot(id); err != nil {
			u.showToast(ui.Toast{ID: "bots.failed:" + backend.ErrorText(err), Variant: ui.ToastError, Title: i18n.T("bots.failed"), Description: backend.ErrorText(err)})
			return
		} else {
			u.model.setActive(u.ctx, id)
			u.uncover.Store(true)
			u.logErr("set active session", c.SetActiveSession(u.ctx, d.projectID, id))
		}
		d.mu.Lock()
		d.done = id
		d.mu.Unlock()
	}()
}

// chosen is the template's instructions and the routines left on, nothing for
// an empty New bot.
func (d *botDialog) chosen() (instructions string, routines []api.TemplateRoutine) {
	if d.template == nil {
		return "", nil
	}
	for i, r := range d.template.Routines {
		if d.switches[i].Value {
			routines = append(routines, r)
		}
	}
	return d.template.Instructions, routines
}

// saveTemplateRoutines saves each routine on the bot; one the backend refuses
// is named, and the rest and the bot stay.
func (u *window) saveTemplateRoutines(c *backend.Client, bot, id string, routines []api.TemplateRoutine) {
	for _, r := range routines {
		if _, err := c.SaveRoutine(u.ctx, r.Routine(id)); err != nil {
			title := i18n.T("settings.botsPage.routineFailed", i18n.Args{"routine": r.Name, "bot": bot})
			u.showToast(ui.Toast{ID: "bots.routine:" + id + r.Name, Variant: ui.ToastError, Title: title, Description: backend.ErrorText(err)})
		}
	}
}

func (u *window) botDialogBody(gtx C, th *ui.Theme) D {
	d := &u.newBot
	name := func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(th.Label(i18n.T("bots.newBot.name")).Layout), ui.VGap(1.5),
			layout.Rigid(th.Input(&d.name, i18n.T("bots.newBot.namePlaceholder")).Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(lookWidget(d.look, pickedPose(d.picked, gtx.Now, botPose{name: poseIdle, since: d.opened}), lookLarge)),
				ui.Gap(3),
				layout.Flexed(1, name))
		}), ui.VGap(3),
		layout.Rigid(th.Label(i18n.T("bots.tab.role")).Layout), ui.VGap(1.5),
		layout.Rigid(th.Input(&d.role, i18n.T("bots.tab.rolePlaceholder")).Layout),
		layout.Rigid(func(gtx C) D {
			if !roleTooLong(d.role.Text()) {
				return D{}
			}
			return layout.Inset{Top: ui.Space(1)}.Layout(gtx, th.Text(ui.TextXS, i18n.T("bots.newBot.roleTooLong", i18n.Args{"count": botRoleLimit})).In(th.Destructive).Layout)
		}), ui.VGap(3),
		layout.Rigid(th.Label(i18n.T("bots.newBot.agent")).Layout), ui.VGap(1.5),
		layout.Rigid(func(gtx C) D { return u.botKindSelect(gtx, th) }), ui.VGap(3),
		layout.Rigid(th.Label(i18n.T("bots.tab.look")).Layout), ui.VGap(1.5),
		layout.Rigid(func(gtx C) D { return d.lookRow(gtx, th) }),
		layout.Rigid(func(gtx C) D { return d.instructions(gtx, th) }),
		layout.Rigid(func(gtx C) D { return d.routineRows(gtx, th) }),
	)
}

// instructions is what Create saves as the bot's, whole and as plain text,
// one paragraph a line; nothing without a template.
func (d *botDialog) instructions(gtx C, th *ui.Theme) D {
	text, _ := d.chosen()
	if text == "" {
		return D{}
	}
	well := th.On(th.Background)
	var lines []layout.Widget
	for line := range strings.SplitSeq(text, "\n") {
		lines = append(lines, well.Text(ui.TextXS, line).In(well.Soft()).Wrapped().Layout)
	}
	return layout.Inset{Top: ui.Space(3)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(th.Label(i18n.T("settings.botsPage.instructions")).Layout), ui.VGap(1.5),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Background{}.Layout(gtx,
					func(gtx C) D { return ui.Fill(gtx, well.Surface, ui.RadiusLG) },
					// The field's padding, so the text starts where a field's does.
					func(gtx C) D { return layout.UniformInset(ui.Space(2.5)).Layout(gtx, ui.Stack(1.5, lines...)) })
			}))
	})
}

// routineRows is a template's routines, each with its switch, and why the
// event ones cannot run here; nothing without any.
func (d *botDialog) routineRows(gtx C, th *ui.Theme) D {
	if d.template == nil || len(d.template.Routines) == 0 {
		return D{}
	}
	d.mu.Lock()
	cannotRun := d.cannotRun
	d.mu.Unlock()
	rows := make([]layout.Widget, 0, len(d.template.Routines))
	eventOn := false
	for i, r := range d.template.Routines {
		eventOn = eventOn || r.Event != "" && d.switches[i].Value
		rows = append(rows, func(gtx C) D { return d.routineRow(gtx, th, i, r) })
	}
	return layout.Inset{Top: ui.Space(3)}.Layout(gtx, func(gtx C) D {
		children := []layout.FlexChild{
			layout.Rigid(th.Label(i18n.T("settings.botsPage.routines")).Layout), ui.VGap(1.5),
			layout.Rigid(ui.Stack(0, rows...)),
		}
		if eventOn && cannotRun != "" {
			why := i18n.T("settings.botsPage.cannotRun", i18n.Args{"reason": cannotRun})
			children = append(children, ui.VGap(2), layout.Rigid(th.Text(ui.TextXS, why).In(th.Destructive).Wrapped().Layout))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

// routineRow is one routine: the row unfolds its prompt under it, the switch
// apart from it says whether it is saved.
func (d *botDialog) routineRow(gtx C, th *ui.Theme, i int, r api.TemplateRoutine) D {
	click := &d.folds[i]
	if click.Clicked(gtx) {
		d.unfolded[i] = !d.unfolded[i]
		gtx.Execute(op.InvalidateCmd{})
	}
	sw := th.Switch(&d.switches[i])
	sw.Size = ui.SwitchSizeSM
	row := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				return click.Layout(gtx, func(gtx C) D { return d.routineFold(gtx, th, i, r) })
			}), ui.Gap(2),
			layout.Rigid(sw.Layout),
		)
	}
	if !d.unfolded[i] {
		return row(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(row),
		layout.Rigid(func(gtx C) D {
			// From under the name to where the schedule ends.
			inset := layout.Inset{Left: ui.Space(5.5), Right: ui.Space(8), Bottom: ui.Space(2)}
			return inset.Layout(gtx, th.Text(ui.TextXS, r.Prompt).In(th.Soft()).Wrapped().Layout)
		}),
	)
}

// routineFold is the part of a routine's row a click unfolds.
func (d *botDialog) routineFold(gtx C, th *ui.Theme, i int, r api.TemplateRoutine) D {
	pointer.CursorPointer.Add(gtx.Ops)
	chevron := icChevronRight
	if d.unfolded[i] {
		chevron = icChevronDown
	}
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
	name := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				// As wide as its words, so the chevron follows them.
				gtx.Constraints.Min.X = 0
				return th.Text(ui.TextSM, r.Name).Wrapped().Layout(gtx)
			}), ui.Gap(1.5),
			layout.Rigid(func(gtx C) D { return chevron.Layout(gtx, ui.Space(3), th.MutedForeground) }),
		)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(iconGlyph(routineGlyph(r.Routine("")), th.MutedForeground)), ui.Gap(2),
		layout.Flexed(1, name), ui.Gap(2),
		layout.Rigid(func(gtx C) D {
			// Half the row at most, so a long schedule wraps beside the name.
			gtx.Constraints.Min = image.Point{}
			gtx.Constraints.Max.X /= 2
			return th.Text(ui.TextXS, templateWhenFull(r)).Muted().Wrapped().Layout(gtx)
		}),
	)
}

// botKindSelect picks the agent among the ones New launches.
func (u *window) botKindSelect(gtx C, th *ui.Theme) D {
	d := &u.newBot
	entries := make([]ui.MenuEntry, 0, len(d.kinds))
	label := ""
	for _, p := range d.kinds {
		if p.id == d.kind {
			label = p.name
		}
		entries = append(entries, ui.MenuEntry{Kind: ui.MenuRadioItem, Label: p.name, Icon: providerIcon(p.id), Checked: p.id == d.kind, OnClick: func() { d.kind = p.id }})
	}
	trigger := th.SelectTrigger(label, channelFirstWidth)
	if label != "" {
		trigger.Lead = func(gtx C) D { return providerIcon(d.kind).Layout(gtx, ui.Space(3.5), th.Foreground) }
	}
	return th.DropdownMenu(&u.root, &d.kindMenu, entries).Layout(gtx, trigger.Layout)
}

// lookRow is every look as a 32dp tile, the chosen one lit.
func (d *botDialog) lookRow(gtx C, th *ui.Theme) D {
	tiles := make([]layout.FlexChild, 0, 2*len(api.Looks))
	for _, look := range api.Looks {
		tiles = append(tiles, layout.Rigid(func(gtx C) D {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(botLookTile), gtx.Dp(botLookTile)))
			return th.NavRow(gtx, clickable(d.tiles, look), look == d.look, botLookTile, 0, func(gtx C, th *ui.Theme) D {
				rest := botPose{name: poseIdle, still: true}
				if look == d.look {
					rest = pickedPose(d.picked, gtx.Now, rest)
				}
				// NavRow sets its content at the west edge; the look fills the tile to centre in it.
				gtx.Constraints.Min = gtx.Constraints.Max
				return layout.Center.Layout(gtx, lookWidget(look, rest, lookSize))
			})
		}), ui.Gap(1))
	}
	return layout.Flex{}.Layout(gtx, tiles...)
}
