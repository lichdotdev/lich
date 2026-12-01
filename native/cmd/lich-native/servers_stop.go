package main

import (
	"log"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// serverStop asks before Stop lich on <server> ends lich there and every
// session it runs.
type serverStop struct {
	dialog ui.DialogState
	open   bool
	id     string
	cancel ui.Clickable
	stop   ui.Clickable
}

func (c *serverStop) begin(id string) { c.open, c.id = true, id }

// stopBody says what Stop ends on s: the sessions the window holds there
// while it is connected, any it runs while it is not, which only it knows.
func stopBody(s backend.Server, sessions int) string {
	switch {
	case s.State != api.ServerReady:
		return i18n.T("servers.stop.bodyUnknown")
	case sessions == 0:
		return i18n.T("servers.stop.bodyNone")
	}
	return i18n.T("servers.stop.body", i18n.Args{"count": sessions})
}

func (u *window) layoutServerStop(gtx C, th *ui.Theme) {
	c := &u.servers.settings.stop
	if !c.open && !c.dialog.Animating(gtx) {
		return
	}
	s := u.serverOf(c.id)
	if c.stop.Clicked(gtx) && c.open {
		c.open = false
		u.stopServer(s)
	}
	if c.cancel.Clicked(gtx) {
		c.open = false
	}
	on := th.On(th.Popover)
	cancel := on.Button(&c.cancel, i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantGhost
	stop := on.Button(&c.stop, i18n.T("servers.stop.action"))
	stop.Variant = ui.VariantDestructive
	d := th.Dialog(&c.dialog, c.open, i18n.T("servers.stop.title", i18n.Args{"name": s.Name}), stopBody(s, u.model.serverSessions(s.ID)))
	d.Actions = []layout.Widget{cancel.Layout, stop.Layout}
	if d.Layout(gtx) {
		c.open = false
	}
}

// stopServer quits lich on s off the frame; the servers event says where it
// ends, and a refusal is a toast.
func (u *window) stopServer(s backend.Server) {
	go func() {
		if err := u.client.StopServer(u.ctx, s.ID); err != nil {
			log.Printf("stop lich on server %s: %v", s.Name, err)
			u.showToast(ui.Toast{Variant: ui.ToastError, Title: i18n.T("servers.stop.failed", i18n.Args{"name": s.Name, "error": backend.ErrorText(err)})})
		}
	}()
}

// serverSessions is how many sessions the window holds in server's projects.
func (m *model) serverSessions(server string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, p := range m.projects {
		if backend.ServerOf(p.ID) == server {
			n += len(p.Sessions)
		}
	}
	return n
}
