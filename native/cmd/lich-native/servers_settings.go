package main

import (
	"context"
	"image"
	"log"
	"time"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

const sectionServers = "servers"

// serversKey names the Servers row for the search; the servers live in their
// own table.
const serversKey = "servers.list"

var (
	icServerMore       = icons.Lucide("ellipsis")
	icServerConnect    = icons.Lucide("plug")
	icServerEdit       = icons.Lucide("pencil")
	icServerDisconnect = icons.Lucide("unplug")
	icServerStop       = icons.Lucide("power")
	icServerRemove     = icons.Lucide("trash-2")
	serverRowPadY      = ui.Space(2)
)

// serverSettings is Settings › Servers: each saved server as a row, its
// actions in the row's menu, and the Stop confirm.
type serverSettings struct {
	add    ui.Clickable
	addTip ui.Tooltip
	rows   map[string]*serverRowState
	stop   serverStop
}

type serverRowState struct {
	hover   gesture.Hover
	tip     ui.Tooltip
	state   ui.Tooltip
	moreTip ui.Tooltip
	more    ui.Clickable
	menu    ui.MenuState
}

func (p *serverSettings) row(id string) *serverRowState {
	if p.rows == nil {
		p.rows = map[string]*serverRowState{}
	}
	if p.rows[id] == nil {
		p.rows[id] = &serverRowState{}
	}
	return p.rows[id]
}

// serverSettingsRows is the Servers pane: its title with Add server, then a
// row per saved server.
func (u *window) serverSettingsRows(th *ui.Theme) []layout.Widget {
	rows := []layout.Widget{func(gtx C) D { return u.serverSettingsTitle(gtx, th) }}
	for _, s := range u.model.remotes.all() {
		rows = append(rows, func(gtx C) D { return u.serverSettingsRow(gtx, th, s) })
	}
	return rows
}

func (u *window) serverSettingsTitle(gtx C, th *ui.Theme) D {
	p := &u.servers.settings
	if p.add.Clicked(gtx) {
		u.startServerAdd()
	}
	return layout.Inset{Bottom: ui.Space(4)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, th.Text(settingsTitle, i18n.T("settings.settings.section.servers")).Weight(font.SemiBold).Leading(32).Layout),
			layout.Rigid(func(gtx C) D { return addServerButton(gtx, th, &u.root, p, serversOff) }),
		)
	})
}

// addServerButton is Add server, disabled with off's reason in its tooltip on
// a system that cannot connect to one.
func addServerButton(gtx C, th *ui.Theme, root *ui.Root, p *serverSettings, off string) D {
	b := th.Button(&p.add, i18n.T("servers.add.title"))
	b.Variant, b.Size, b.Icon, b.Disabled = ui.VariantOutline, ui.SizeSM, icPlus, off != ""
	if off == "" {
		return b.Layout(gtx)
	}
	return th.Tooltip(root, &p.addTip, i18n.T(off)).Layout(gtx, b.Layout)
}

// serverSettingsRow is one server: its glyph, name and ssh destination, where
// its connection stands at the end, and its menu's ⋯ under the pointer.
func (u *window) serverSettingsRow(gtx C, th *ui.Theme, s backend.Server) D {
	st := u.servers.settings.row(s.ID)
	hovered := st.hover.Update(gtx.Source)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	d := layout.Inset{Top: serverRowPadY, Bottom: serverRowPadY}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { return u.serverSettingsName(gtx, th, st, s, gtx.Now) }),
			ui.Gap(2),
			layout.Rigid(func(gtx C) D { return u.serverSettingsState(gtx, th, st, s) }),
			ui.Gap(1),
			layout.Rigid(func(gtx C) D {
				if !hovered && !st.menu.Opened() {
					side := gtx.Dp(ui.Space(8))
					return D{Size: image.Pt(side, side)}
				}
				return u.serverSettingsMenu(gtx, th, st, s)
			}),
		)
	})
	// Over the row, passing the pointer on, as a profile's row does.
	area := clip.Rect{Max: d.Size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	st.hover.Add(gtx.Ops)
	pass.Pop()
	area.Pop()
	return d
}

// serverSettingsName is the glyph, the name and the destination in mono,
// with the lich version there and the last connection in its tooltip.
func (u *window) serverSettingsName(gtx C, th *ui.Theme, st *serverRowState, s backend.Server, now time.Time) D {
	line := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return icServer.Layout(gtx, ui.Space(4), th.MutedForeground) }),
			ui.Gap(2.5),
			layout.Rigid(th.Text(ui.TextSM, s.Name).Weight(font.Medium).Layout),
			ui.Gap(2.5),
			layout.Rigid(th.Text(ui.TextXS, s.Destination).Muted().Mono().Layout),
		)
	}
	seen := serverSeenLine(s.Seen, now)
	return layout.W.Layout(gtx, func(gtx C) D {
		if seen == "" {
			return line(gtx)
		}
		return th.Tooltip(&u.root, &st.tip, seen).Layout(gtx, line)
	})
}

// serverSeenLine is the lich version a server ran and when it was last
// reached, "" for one never reached.
func serverSeenLine(seen api.ServerSeen, now time.Time) string {
	if seen.At.IsZero() {
		return ""
	}
	return i18n.T("servers.settings.seen", i18n.Args{"version": seen.Version, "ago": agoLabel(seen.At.Unix(), now)})
}

// serverSettingsState is where s's connection stands: a dot once connected,
// a spinner on its way, Failed with ssh's error or Outdated with what Update
// would end in their tooltips, nothing while disconnected.
func (u *window) serverSettingsState(gtx C, th *ui.Theme, st *serverRowState, s backend.Server) D {
	switch {
	case s.State == api.ServerReady:
		return ui.StatusDot(gtx, th.TonePass)
	case serverConnecting(s.State):
		return th.Spinner(gtx, ui.Space(3.5), th.MutedForeground)
	case s.State == api.ServerFailed:
		return th.Tooltip(&u.root, &st.state, s.Error).Layout(gtx,
			th.Text(ui.TextXS, i18n.T("servers.settings.failed")).In(th.Destructive).Layout)
	case s.State == api.ServerOutdated:
		return th.Tooltip(&u.root, &st.state, outdatedBody(s)).Layout(gtx,
			th.Text(ui.TextXS, i18n.T("servers.settings.outdated")).In(th.ToneWait).Layout)
	}
	return D{}
}

// serverSettingsMenu is a row's ⋯: Connect or Disconnect as the connection
// stands, Edit…, then the two that end something: Stop lich there, and
// Remove from this computer's list.
func (u *window) serverSettingsMenu(gtx C, th *ui.Theme, st *serverRowState, s backend.Server) D {
	var entries []ui.MenuEntry
	if serverDown(s.State) {
		entries = append(entries, ui.MenuEntry{Label: i18n.T("servers.menu.connect"), Icon: icServerConnect, Disabled: serversOff != "",
			OnClick: func() { u.openServerFolder(s.ID) }})
	}
	entries = append(entries, ui.MenuEntry{Label: i18n.T("servers.menu.edit"), Icon: icServerEdit, OnClick: func() { u.startServerEdit(s) }})
	if !serverDown(s.State) {
		entries = append(entries, ui.MenuEntry{Label: i18n.T("servers.menu.disconnect"), Icon: icServerDisconnect,
			OnClick: func() { u.changeServer(s, u.client.DisconnectServer) }})
	}
	entries = append(entries, ui.MenuEntry{Kind: ui.MenuSeparator},
		ui.MenuEntry{Label: i18n.T("servers.menu.stop", i18n.Args{"name": s.Name}), Icon: icServerStop, Variant: ui.VariantDestructive,
			Disabled: serversOff != "", OnClick: func() { u.servers.settings.stop.begin(s.ID) }},
		ui.MenuEntry{Label: i18n.T("servers.menu.remove"), Icon: icServerRemove, Variant: ui.VariantDestructive,
			OnClick: func() { u.changeServer(s, u.client.DeleteServer) }})
	hint := i18n.T("servers.settings.options", i18n.Args{"name": s.Name})
	return th.DropdownMenu(&u.root, &st.menu, entries).Layout(gtx, func(gtx C) D {
		return th.Tooltip(&u.root, &st.moreTip, hint).Layout(gtx, func(gtx C) D {
			btn := th.Button(&st.more, "")
			btn.Icon, btn.Variant, btn.Size = icServerMore, ui.VariantGhost, ui.SizeIconSM
			return btn.Layout(gtx)
		})
	})
}

// serverDown is a connection nothing holds: never made, ended, or given up.
func serverDown(state string) bool {
	return state == api.ServerDisconnected || state == api.ServerFailed || state == api.ServerOutdated
}

// changeServer runs change (Disconnect, Remove) on s off the frame. The
// servers event says what changed; a refusal is a toast.
func (u *window) changeServer(s backend.Server, change func(context.Context, string) error) {
	go func() {
		if err := change(u.ctx, s.ID); err != nil {
			log.Printf("server %s: %v", s.Name, err)
			u.showToast(ui.Toast{Variant: ui.ToastError, Title: i18n.T("servers.listFailed", i18n.Args{"error": backend.ErrorText(err)})})
		}
	}()
}

// settingsServers are the servers whose lich Settings can edit: those the
// window holds and reaches now.
func (u *window) settingsServers() []settingsServer {
	var out []settingsServer
	for _, srv := range u.model.remotes.all() {
		if !u.model.serverDetached(srv.ID) {
			out = append(out, settingsServer{id: srv.ID, name: srv.Name, destination: srv.Destination})
		}
	}
	return out
}
