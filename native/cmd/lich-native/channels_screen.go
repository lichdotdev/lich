package main

import (
	"context"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icChannels    = icons.Lucide("messages-square")
	icChannel     = icons.Lucide("hash")
	icHandoff     = icons.Lucide("arrow-right-left")
	icPaused      = icons.Lucide("octagon-pause")
	icChannelSend = icons.Lucide("arrow-up")
)

// channelsListWidth is the Channels screen's list column, the Services
// screen's own: the two screens share the stage's slot and its geometry.
const channelsListWidth = servicesListWidth

// channelsScreen is the Channels screen's own state.
type channelsScreen struct {
	add            ui.Clickable
	list, thread   widget.List
	rows           map[string]*ui.Clickable
	menus          map[string]*ui.MenuState
	composer       widget.Editor
	send           ui.Clickable
	newChannel     channelDialog
	loaded, marked map[string]string
}

func newChannelsScreen() channelsScreen {
	s := channelsScreen{rows: map[string]*ui.Clickable{}, menus: map[string]*ui.MenuState{},
		loaded: map[string]string{}, marked: map[string]string{}}
	s.list.Axis = layout.Vertical
	s.thread.Axis = layout.Vertical
	s.thread.ScrollToEnd = true
	s.composer.SingleLine, s.composer.Submit = true, true
	return s
}

// toggleChannels is the top bar's Channels button, as toggleServices is
// Services'.
func (u *window) toggleChannels() {
	p, ok := u.model.project()
	if !ok {
		return
	}
	if u.model.channelsShown() && !u.pulls.open && !u.settings.open && !u.extension.open {
		u.model.closeServices()
	} else {
		u.settings.hide()
		u.pulls.hide()
		u.extension.hide()
		u.model.openChannels(p.ID)
	}
	u.model.invalidate()
}

// channelsIsland is the Channels screen on the stage: its header, then the
// project's channels beside the thread of the one picked.
func (u *window) channelsIsland(gtx C) error {
	p, ok := u.model.project()
	if !ok {
		return nil
	}
	th := u.theme.On(u.theme.Background)
	list := u.model.channels.of(p.ID)
	shown := u.model.channelShown()
	if !slices.ContainsFunc(list, func(c api.Channel) bool { return c.ID == shown }) && len(list) > 0 {
		shown = list[0].ID
		u.model.showChannel(shown)
	}
	s := &u.channels
	if s.add.Clicked(gtx) {
		s.newChannel.show(p.ID, p.Sessions)
	}
	s.newChannel.layout(u.ctx, gtx, th, u.client, u.showToast)
	layout.UniformInset(ui.Space(2)).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return s.header(gtx, th) }),
			ui.VGap(2),
			layout.Flexed(1, func(gtx C) D {
				if len(list) == 0 {
					return s.empty(gtx, th)
				}
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(channelsListWidth), gtx.Constraints.Max.Y))
						return u.channelRows(gtx, th, list, shown)
					}),
					ui.Gap(2),
					layout.Flexed(1, func(gtx C) D {
						if c, ok := u.model.channels.byID(shown); ok {
							return u.channelThread(gtx, th, c)
						}
						return D{Size: gtx.Constraints.Max}
					}),
				)
			}),
		)
	})
	return nil
}

func (s *channelsScreen) header(gtx C, th *ui.Theme) D {
	add := th.Button(&s.add, i18n.T("bots.channels.new"))
	add.Variant, add.Size = ui.VariantSecondary, ui.SizeSM
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		ui.Gap(1.5),
		layout.Rigid(th.Text(ui.TextSM, i18n.T("bots.channels.title")).Weight(font.SemiBold).Layout),
		layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, gtx.Dp(ui.Space(8)))} }),
		layout.Rigid(add.Layout),
	)
}

func (s *channelsScreen) empty(gtx C, th *ui.Theme) D {
	b := th.Button(&s.add, i18n.T("bots.channels.new"))
	b.Icon, b.Variant, b.Size = icPlus, ui.VariantSecondary, ui.SizeSM
	return th.EmptyState(icChannels, i18n.T("bots.channels.emptyTitle"), i18n.T("bots.channels.emptyBody"), b.Layout).Layout(gtx)
}

// channelRows is the project's channels, one row each: the hash, the name and
// what the person has not read there, in ToneWait. A channel's menu deletes it.
func (u *window) channelRows(gtx C, th *ui.Theme, list []api.Channel, shown string) D {
	s := &u.channels
	rows := th.ScrollArea(&s.list)
	rows.AnchorStrategy = material.Overlay
	return rows.Layout(gtx, len(list), func(gtx C, i int) D {
		c := list[i]
		click := clickable(s.rows, c.ID)
		if click.Clicked(gtx) {
			u.model.showChannel(c.ID)
		}
		entries := func() []ui.MenuEntry {
			id := c.ID
			return []ui.MenuEntry{{Label: i18n.T("bots.channels.delete"), Icon: icRoutineDel, Variant: ui.VariantDestructive, OnClick: func() {
				go func() { u.logErr("delete a channel", u.client.For(id).DeleteChannel(u.ctx, id)) }()
			}}}
		}
		return th.ContextMenuLazy(&u.root, menuOf(s.menus, c.ID), entries).Layout(gtx, func(gtx C) D {
			return th.NavRow(gtx, click, c.ID == shown, navRowHeight, navRowPadX, func(gtx C, th *ui.Theme) D {
				children := []layout.FlexChild{
					layout.Rigid(func(gtx C) D { return icChannel.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
					ui.Gap(2),
					layout.Flexed(1, th.Text(ui.TextSM, c.Name).Truncated().Layout),
				}
				if c.Unread > 0 {
					children = append(children, layout.Rigid(th.Text(ui.TextXS, strconv.Itoa(c.Unread)).In(th.ToneWait).Mono().Layout))
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
			})
		})
	})
}

// channelThread is a channel's head, its messages and the composer. Opening
// it reads the thread once and marks it read for the person.
func (u *window) channelThread(gtx C, th *ui.Theme, c api.Channel) D {
	s := &u.channels
	client := u.client.For(c.ID)
	if s.loaded[c.ID] == "" {
		s.loaded[c.ID] = "1"
		go func() {
			if msgs, err := client.ChannelMessages(u.ctx, c.ID); err == nil {
				u.model.channels.setThread(c.ID, msgs)
				u.model.invalidate()
			}
		}()
	}
	if mark := strconv.Itoa(c.Unread); c.Unread > 0 && s.marked[c.ID] != mark {
		s.marked[c.ID] = mark
		go func() { u.logErr("mark a channel read", client.MarkChannelRead(u.ctx, c.ID)) }()
	}
	s.submit(gtx, u.ctx, client, c.ID, u.showToast)
	msgs, _ := u.model.channels.thread(c.ID)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return channelHead(gtx, th, c) }),
		ui.VGap(3),
		layout.Flexed(1, func(gtx C) D {
			return th.ScrollArea(&s.thread).Layout(gtx, len(msgs), func(gtx C, i int) D {
				return layout.Inset{Bottom: ui.Space(3)}.Layout(gtx, func(gtx C) D { return channelLine(gtx, th, c, msgs[i]) })
			})
		}),
		ui.VGap(2),
		layout.Rigid(func(gtx C) D { return s.composerLine(gtx, th, c) }),
	)
}

func (s *channelsScreen) submit(gtx C, ctx context.Context, client *backend.Client, id string, notify func(ui.Toast)) {
	sent := s.send.Clicked(gtx)
	for {
		ev, ok := s.composer.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			sent = true
		}
	}
	text := strings.TrimSpace(s.composer.Text())
	if !sent || text == "" {
		return
	}
	s.composer.SetText("")
	go func() {
		if err := client.PostChannel(ctx, id, text); err != nil {
			notify(ui.Toast{Variant: ui.ToastError, Title: i18n.T("bots.failed"), Description: err.Error()})
		}
	}()
}

func channelHead(gtx C, th *ui.Theme, c api.Channel) D {
	var names []string
	for _, m := range c.Members {
		name := m.Label
		if m.SessionID == c.First {
			name = i18n.T("bots.channels.lead", i18n.Args{"name": name})
		}
		names = append(names, name)
	}
	detail := strings.Join(names, ", ")
	if c.Topic != "" {
		detail = c.Topic + " · " + detail
	}
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextSM, "#"+c.Name).Weight(font.SemiBold).Layout),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextXS, detail).Muted().Truncated().Layout),
	)
}

// channelLine is one message: who and when over what they wrote; a handoff
// and a stopped chain are one muted line with their glyph.
func channelLine(gtx C, th *ui.Theme, c api.Channel, m api.ChannelMessage) D {
	switch m.Kind {
	case api.MessageHandoff:
		text := i18n.T("bots.channels.handoff", i18n.Args{"from": m.AuthorLabel, "to": memberLabel(c, m.To), "task": m.Text})
		return noteLine(gtx, th, icHandoff, text)
	case api.MessagePaused:
		return noteLine(gtx, th, icPaused, i18n.T("bots.channels.paused"))
	}
	who := m.AuthorLabel
	if m.Author == "" {
		who = i18n.T("bots.channels.you")
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(th.Text(ui.TextSM, who).Weight(font.Medium).Layout),
				ui.Gap(1.5),
				layout.Rigid(th.Text(ui.TextXS, time.Unix(m.At, 0).Format("15:04")).Muted().Mono().Layout),
			)
		}),
		ui.VGap(0.5),
		layout.Rigid(para(th.Text(ui.TextSM, m.Text)).Layout),
	)
}

func noteLine(gtx C, th *ui.Theme, ic *icons.Icon, text string) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return ic.Layout(gtx, ui.Space(3), th.MutedForeground) }),
		ui.Gap(1.5),
		layout.Flexed(1, para(th.Text(ui.TextXS, text).Muted()).Layout),
	)
}

func memberLabel(c api.Channel, id string) string {
	for _, m := range c.Members {
		if m.SessionID == id {
			return m.Label
		}
	}
	return id
}

func (s *channelsScreen) composerLine(gtx C, th *ui.Theme, c api.Channel) D {
	in := th.Input(&s.composer, i18n.T("bots.channels.composer", i18n.Args{"name": c.Name}))
	send := th.Button(&s.send, "")
	send.Icon, send.Size, send.Disabled = icChannelSend, ui.SizeIconSM, strings.TrimSpace(s.composer.Text()) == ""
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, in.Layout),
		ui.Gap(2),
		layout.Rigid(send.Layout),
	)
}

// channelDialog is New channel…: its name, topic, members and lead.
type channelDialog struct {
	projectID    string
	open         bool
	dialog       ui.DialogState
	name, topic  widget.Editor
	sessions     []backend.Session
	member       map[string]*ui.Bool
	leads        map[string]*ui.Clickable
	lead         string
	cancel, save ui.Clickable
}

func (d *channelDialog) show(projectID string, sessions []backend.Session) {
	d.projectID, d.open, d.lead = projectID, true, ""
	d.name.SingleLine, d.topic.SingleLine = true, true
	d.name.SetText("")
	d.topic.SetText("")
	d.sessions = slices.DeleteFunc(slices.Clone(sessions), func(s backend.Session) bool { return s.Kind == "shell" })
	d.member, d.leads = map[string]*ui.Bool{}, map[string]*ui.Clickable{}
	for _, s := range d.sessions {
		d.member[s.ID], d.leads[s.ID] = new(ui.Bool), new(ui.Clickable)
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

func (d *channelDialog) layout(ctx context.Context, gtx C, th *ui.Theme, client *backend.Client, notify func(ui.Toast)) {
	if !d.open && !d.dialog.Animating(gtx) {
		return
	}
	if d.cancel.Clicked(gtx) {
		d.open = false
	}
	members := d.members()
	if !slices.Contains(members, d.lead) {
		d.lead = ""
	}
	ok := strings.TrimSpace(d.name.Text()) != "" && len(members) > 0
	if d.save.Clicked(gtx) && ok && d.open {
		d.open = false
		opts := api.SaveChannelOptions{ProjectID: d.projectID, Name: d.name.Text(), Topic: d.topic.Text(), First: d.lead, Members: members}
		go func() {
			if _, err := client.For(d.projectID).SaveChannel(ctx, opts); err != nil {
				notify(ui.Toast{Variant: ui.ToastError, Title: i18n.T("bots.failed"), Description: err.Error()})
			}
		}()
	}
	on := th.On(th.Popover)
	dialog := th.Dialog(&d.dialog, d.open, i18n.T("bots.channels.newTitle"), i18n.T("bots.channels.newDescription"))
	dialog.Body = func(gtx C) D { return d.body(gtx, on) }
	cancel := on.Button(&d.cancel, i18n.T("common.action.cancel"))
	cancel.Variant, cancel.Size = ui.VariantGhost, ui.SizeSM
	save := on.Button(&d.save, i18n.T("common.action.create"))
	save.Size, save.Disabled = ui.SizeSM, !ok
	dialog.Actions = []layout.Widget{cancel.Layout, save.Layout}
	if dialog.Layout(gtx) {
		d.open = false
	}
}

func (d *channelDialog) body(gtx C, th *ui.Theme) D {
	children := []layout.FlexChild{
		layout.Rigid(th.Label(i18n.T("bots.channels.name")).Layout), ui.VGap(1.5),
		layout.Rigid(th.Input(&d.name, i18n.T("bots.channels.namePlaceholder")).Layout), ui.VGap(4),
		layout.Rigid(th.Label(i18n.T("bots.channels.topic")).Layout), ui.VGap(1.5),
		layout.Rigid(th.Input(&d.topic, i18n.T("bots.channels.topicPlaceholder")).Layout), ui.VGap(4),
		layout.Rigid(th.Label(i18n.T("bots.channels.members")).Layout), ui.VGap(1.5),
	}
	for _, s := range d.sessions {
		children = append(children, layout.Rigid(func(gtx C) D { return d.memberRow(gtx, th, s) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// memberRow is a session to add, and, once added, Lead to make it the member
// the person's unaddressed messages wake.
func (d *channelDialog) memberRow(gtx C, th *ui.Theme, s backend.Session) D {
	lead := d.leads[s.ID]
	if lead.Clicked(gtx) && d.member[s.ID].Value {
		d.lead = s.ID
	}
	children := []layout.FlexChild{
		layout.Rigid(th.Checkbox(d.member[s.ID]).Layout),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextSM, s.Label).Truncated().Layout),
	}
	if d.member[s.ID].Value {
		b := th.Button(lead, i18n.T("bots.channels.makeLead"))
		b.Variant, b.Size = ui.VariantGhost, ui.SizeXS
		if d.lead == s.ID {
			b.Variant = ui.VariantSecondary
		}
		children = append(children, layout.Rigid(b.Layout))
	}
	return layout.Inset{Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
}
