package main

import (
	"time"
	"unicode/utf8"

	"image"
	"strings"
	"sync"

	"gioui.org/layout"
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

	// Fields under mu are written by the creation it starts: busy while it
	// runs, created the session it opened (a retry after a failed role does
	// not open a second one), done the bot to show once it all went through.
	mu      sync.Mutex
	busy    bool
	created string
	done    string
}

func (d *botDialog) show(projectID string, kinds []launchProvider, look string) {
	d.projectID, d.open, d.kinds, d.look = projectID, true, kinds, look
	d.opened, d.picked = time.Now(), time.Time{}
	if d.tiles == nil {
		d.tiles = map[string]*ui.Clickable{}
	}
	d.name.SingleLine, d.role.SingleLine = true, true
	d.name.SetText("")
	d.role.SetText("")
	d.kind = ""
	if len(kinds) > 0 {
		d.kind = kinds[0].id
	}
	d.mu.Lock()
	d.busy, d.created, d.done = false, "", ""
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
	dialog.Root = &u.root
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
			if err := c.SetBotRole(u.ctx, id, role); err != nil {
				return err
			}
			return c.SetBotLook(u.ctx, id, look)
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
	return th.DropdownMenu(&u.root, &d.kindMenu, entries).Layout(gtx, th.SelectTrigger(label, channelFirstWidth).Layout)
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
