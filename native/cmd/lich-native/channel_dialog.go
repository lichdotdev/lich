package main

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// channelFirstWidth is the First select, the dialog's width.
var channelFirstWidth = ui.Space(100)

// channelDialog is New channel: its name, topic, members and First.
type channelDialog struct {
	projectID    string
	open         bool
	dialog       ui.DialogState
	name, topic  widget.Editor
	sessions     []backend.Session
	member       map[string]*ui.Bool
	first        string
	firstMenu    ui.MenuState
	cancel, save ui.Clickable
}

func (d *channelDialog) show(projectID string, sessions []backend.Session) {
	d.projectID, d.open, d.first = projectID, true, ""
	d.name.SingleLine, d.topic.SingleLine = true, true
	d.name.SetText("")
	d.topic.SetText("")
	d.sessions = sessions
	d.member = map[string]*ui.Bool{}
	for _, s := range d.sessions {
		d.member[s.ID] = new(ui.Bool)
	}
}

func (d *channelDialog) members() []string {
	var ids []string
	for _, s := range d.sessions {
		if d.member[s.ID].Value {
			ids = append(ids, s.ID)
		}
	}
	return ids
}

// channelName is a typed name as a channel keeps it: no #, no spaces around.
func channelName(raw string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
}

// nameTaken is whether projectID already has a channel called name.
func nameTaken(list []api.Channel, name string) bool {
	return slices.ContainsFunc(list, func(c api.Channel) bool { return strings.EqualFold(c.Name, name) })
}

// layoutChannelDialog draws New channel over everything.
func (u *window) layoutChannelDialog(gtx C, th *ui.Theme) {
	d := &u.channels.newChannel
	if !d.open && !d.dialog.Animating(gtx) {
		return
	}
	if d.cancel.Clicked(gtx) {
		d.open = false
	}
	members := d.members()
	if !slices.Contains(members, d.first) {
		d.first = ""
		if len(members) > 0 {
			d.first = members[0]
		}
	}
	name := channelName(d.name.Text())
	taken := nameTaken(u.model.channels.of(d.projectID), name)
	ok := name != "" && !taken && len(members) > 0
	if d.save.Clicked(gtx) && ok && d.open {
		d.open = false
		opts := api.SaveChannelOptions{ProjectID: d.projectID, Name: name, Topic: strings.TrimSpace(d.topic.Text()), First: d.first, Members: members}
		go func() {
			c, err := u.client.For(d.projectID).SaveChannel(u.ctx, opts)
			if err != nil {
				u.showToast(ui.Toast{Variant: ui.ToastError, Title: i18n.T("bots.failed"), Description: backend.ErrorText(err)})
				return
			}
			u.openChannel(c.ID)
		}()
	}
	on := th.On(th.Popover)
	dialog := th.Dialog(&d.dialog, d.open, i18n.T("bots.channels.newTitle"), i18n.T("bots.channels.newDescription"))
	dialog.Body = func(gtx C) D { return u.channelDialogBody(gtx, on, taken) }
	cancel := on.Button(&d.cancel, i18n.T("common.action.cancel"))
	cancel.Variant, cancel.Size = ui.VariantGhost, ui.SizeSM
	save := on.Button(&d.save, i18n.T("common.action.create"))
	save.Size, save.Disabled = ui.SizeSM, !ok
	dialog.Actions = []layout.Widget{cancel.Layout, save.Layout}
	if dialog.Layout(gtx) {
		d.open = false
	}
}

func (u *window) channelDialogBody(gtx C, th *ui.Theme, taken bool) D {
	d := &u.channels.newChannel
	name := th.InputGroup(&d.name, i18n.T("bots.channels.namePlaceholder"))
	name.Start = ui.InputGroupAddon{Items: []layout.Widget{th.InputGroupText("#")}}
	name.Invalid = taken
	children := []layout.FlexChild{
		layout.Rigid(th.Label(i18n.T("bots.channels.name")).Layout), ui.VGap(1.5),
		layout.Rigid(name.Layout),
	}
	if taken {
		text := i18n.T("bots.channels.nameTaken", i18n.Args{"name": channelName(d.name.Text())})
		children = append(children, ui.VGap(1.5), layout.Rigid(th.Text(ui.TextXS, text).In(th.Destructive).Layout))
	}
	members := d.members()
	count := i18n.T("bots.channels.picked", i18n.Args{"count": len(members), "total": len(d.sessions)})
	children = append(children, ui.VGap(4),
		layout.Rigid(th.Label(i18n.T("bots.channels.topic")).Layout), ui.VGap(1.5),
		layout.Rigid(th.Input(&d.topic, i18n.T("bots.channels.topicPlaceholder")).Layout), ui.VGap(4),
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, th.Label(i18n.T("bots.channels.members")).Layout),
				layout.Rigid(th.Text(ui.TextXS, count).Muted().Layout))
		}), ui.VGap(1.5),
		layout.Rigid(func(gtx C) D { return u.dialogPicks(gtx, th) }),
	)
	if len(members) > 0 {
		children = append(children, ui.VGap(4),
			layout.Rigid(th.Label(i18n.T("bots.channels.first")).Layout), ui.VGap(1.5),
			layout.Rigid(func(gtx C) D { return u.firstSelect(gtx, th, members) }), ui.VGap(1.5),
			layout.Rigid(th.Text(ui.TextXS, i18n.T("bots.channels.firstHint")).Muted().Layout),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// dialogPicks is the project's sessions in a bordered list, each with its box
// and First marked.
func (u *window) dialogPicks(gtx C, th *ui.Theme) D {
	d := &u.channels.newChannel
	rows := make([]layout.FlexChild, 0, len(d.sessions))
	for _, s := range d.sessions {
		note := ""
		if s.ID == d.first {
			note = i18n.T("bots.channels.first")
		}
		rows = append(rows, layout.Rigid(func(gtx C) D { return u.memberPick(gtx, th, d.member[s.ID], s, note) }))
	}
	dims := layout.UniformInset(ui.Space(1)).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
	ui.InsetBorder(gtx, dims.Size, gtx.Dp(ui.RadiusMD), th.Border)
	return dims
}

// firstSelect picks First among the members checked.
func (u *window) firstSelect(gtx C, th *ui.Theme, members []string) D {
	d := &u.channels.newChannel
	entries := make([]ui.MenuEntry, 0, len(members))
	label := ""
	for _, id := range members {
		i := slices.IndexFunc(d.sessions, func(s backend.Session) bool { return s.ID == id })
		s := d.sessions[i]
		if id == d.first {
			label = s.Label
		}
		entries = append(entries, ui.MenuEntry{Kind: ui.MenuRadioItem, Label: s.Label, Checked: id == d.first, OnClick: func() { d.first = id }})
	}
	return th.DropdownMenu(&u.root, &d.firstMenu, entries).Layout(gtx, th.SelectTrigger(label, channelFirstWidth).Layout)
}

// newChannelHere opens New channel on the shown project.
func (u *window) newChannelHere() {
	if p, ok := u.model.project(); ok {
		u.channels.newChannel.show(p.ID, channelCandidates(p.Sessions, u.model.channels.seats()))
	}
}
