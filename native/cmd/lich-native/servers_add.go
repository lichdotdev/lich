package main

import (
	"strings"
	"sync"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// hostRows is how many ~/.ssh/config hosts the Host field suggests at once:
// typing narrows them, and more would push the Name field off the dialog.
const hostRows = 5

// serverAdd is the Add server dialog: an ssh destination, the Host of
// ~/.ssh/config it is most likely to be suggested under it, and a name.
type serverAdd struct {
	dialog ui.DialogState
	open   bool
	focus  bool
	host   widget.Editor
	name   widget.Editor
	picks  [hostRows]ui.Clickable
	cancel ui.Clickable
	add    ui.Clickable

	// mu guards what the backend answers off the frame.
	mu      sync.Mutex
	hosts   []backend.SSHHost
	saving  bool
	failure string
	// saved is the server just saved, for the frame to connect to.
	saved string
	// editing is the server Edit… changes, "" while it adds one.
	editing backend.Server
}

// startServerAdd opens Add server emptied, and reads the hosts it suggests.
func (u *window) startServerAdd() { u.startServerDialog(backend.Server{}) }

// startServerEdit opens the same dialog on s, saving in place of connecting.
func (u *window) startServerEdit(s backend.Server) { u.startServerDialog(s) }

func (u *window) startServerDialog(s backend.Server) {
	if serversOff != "" && s.ID == "" {
		return
	}
	a := &u.servers.add
	a.open, a.focus, a.editing = true, true, s
	a.host.SetText(s.Destination)
	a.name.SetText(s.Name)
	a.mu.Lock()
	a.failure, a.saving = "", false
	a.mu.Unlock()
	go func() {
		hosts, err := u.client.SSHHosts(u.ctx)
		u.logErr("read ~/.ssh/config", err)
		a.mu.Lock()
		a.hosts = hosts
		a.mu.Unlock()
		u.model.invalidate()
	}()
}

// hostMatches is the hosts whose name holds typed, case aside, up to
// hostRows; the one typed in full is no suggestion.
func hostMatches(hosts []backend.SSHHost, typed string) []backend.SSHHost {
	typed = strings.ToLower(strings.TrimSpace(typed))
	var out []backend.SSHHost
	for _, h := range hosts {
		name := strings.ToLower(h.Name)
		if name != typed && strings.Contains(name, typed) && len(out) < hostRows {
			out = append(out, h)
		}
	}
	return out
}

// hostDetail is where a Host entry goes, user@hostname as far as it says.
func hostDetail(h backend.SSHHost) string {
	if h.User == "" || h.HostName == "" {
		return h.User + h.HostName
	}
	return h.User + "@" + h.HostName
}

func (u *window) layoutServerAdd(gtx C, th *ui.Theme) {
	a := &u.servers.add
	if !a.open && !a.dialog.Animating(gtx) {
		return
	}
	a.mu.Lock()
	matches, saving, failure, saved := hostMatches(a.hosts, a.host.Text()), a.saving, a.failure, a.saved
	a.saved = ""
	a.mu.Unlock()
	if saved != "" && a.open {
		a.open = false
		if a.editing.ID == "" {
			u.openServerFolder(saved)
		}
	}
	for i := range matches {
		if a.picks[i].Clicked(gtx) {
			a.host.SetText(matches[i].Name)
			a.host.SetCaret(a.host.Len(), a.host.Len())
		}
	}
	host := strings.TrimSpace(a.host.Text())
	if (submitted(gtx, &a.host) || submitted(gtx, &a.name) || a.add.Clicked(gtx)) && host != "" && !saving && a.open {
		u.saveServer(a.editing.ID, host, strings.TrimSpace(a.name.Text()))
	}
	if a.cancel.Clicked(gtx) {
		a.open = false
	}
	on := th.On(th.Popover)
	cancel := on.Button(&a.cancel, i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantGhost
	title, desc, submit := i18n.T("servers.add.title"), i18n.T("servers.add.description"), i18n.T("servers.add.submit")
	if a.editing.ID != "" {
		title, desc, submit = i18n.T("servers.edit.title", i18n.Args{"name": a.editing.Name}), "", i18n.T("servers.edit.save")
	}
	add := on.Button(&a.add, submit)
	add.Disabled, add.Busy, add.Keys = host == "", saving, "↵"
	d := th.Dialog(&a.dialog, a.open, title, desc)
	d.Body = func(gtx C) D { return a.fields(gtx, on, matches, host, failure) }
	d.Actions = []layout.Widget{cancel.Layout, add.Layout}
	if d.Layout(gtx) {
		a.open = false
	}
	if a.focus && a.open {
		gtx.Execute(key.FocusCmd{Tag: &a.host})
		a.focus = false
	}
}

// submitted drains e's events and reports whether Enter was pressed in it.
func submitted(gtx C, e *widget.Editor) bool {
	e.Submit = true
	pressed := false
	for {
		ev, ok := e.Update(gtx)
		if !ok {
			return pressed
		}
		if _, is := ev.(widget.SubmitEvent); is {
			pressed = true
		}
	}
}

// fields is Host with its suggestions and hint, then Name, which starts as
// the host, and what saving refused.
func (a *serverAdd) fields(gtx C, th *ui.Theme, matches []backend.SSHHost, host, failure string) D {
	children := []layout.FlexChild{
		layout.Rigid(th.Label(i18n.T("servers.add.host")).Layout),
		ui.VGap(1.5),
		layout.Rigid(th.Input(&a.host, "").Layout),
	}
	if len(matches) > 0 {
		children = append(children, ui.VGap(1))
	}
	for i, h := range matches {
		children = append(children, layout.Rigid(func(gtx C) D {
			return th.PopoverRow(&a.picks[i], func(gtx C, th *ui.Theme) D {
				gtx.Constraints.Min.Y = 0
				// the address gives way to the name, which is what a click takes
				detail := th.Text(ui.TextXS, hostDetail(h)).Muted().Mono().Truncated()
				detail.Align = text.End
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(th.Text(ui.TextSM, h.Name).Truncated().Layout),
					ui.Gap(2),
					layout.Flexed(1, detail.Layout),
				)
			}).Layout(gtx)
		}))
	}
	children = append(children,
		ui.VGap(1.5),
		layout.Rigid(th.Text(ui.TextXS, i18n.T("servers.add.hostHint")).Muted().Layout),
		ui.VGap(3),
		layout.Rigid(th.Label(i18n.T("servers.add.name")).Layout),
		ui.VGap(1.5),
		layout.Rigid(th.Input(&a.name, host).Layout),
	)
	if failure != "" {
		children = append(children, ui.VGap(3), layout.Rigid(th.Text(ui.TextXS, failure).In(th.Destructive).Wrapped().Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// saveServer saves the server the dialog describes, a new one when id is "";
// the frame then opens the dialog that connects to a new one.
func (u *window) saveServer(id, destination, name string) {
	a := &u.servers.add
	a.mu.Lock()
	a.saving, a.failure = true, ""
	a.mu.Unlock()
	go func() {
		s, err := u.client.SaveServer(u.ctx, api.SaveServerOptions{ID: id, Name: name, Destination: destination})
		a.mu.Lock()
		a.saving = false
		if err != nil {
			a.failure = backend.ErrorText(err)
		} else {
			a.saved = s.ID
		}
		a.mu.Unlock()
		u.model.invalidate()
	}()
}
