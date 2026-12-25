package main

import (
	"cmp"
	"strings"
	"sync"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// folderRows is how many of a directory's folders the path field lists:
// typing narrows them.
const folderRows = 6

// startPath is where the path field starts, the server's home.
const startPath = "~/"

// serverOpen is "Open folder on <server>": the connect's steps while it comes
// up, then a path field over the folders of the directory it names there.
type serverOpen struct {
	dialog ui.DialogState
	open   bool
	id     string
	// relocating is the project whose folder is gone that Open repoints, no
	// project to open a new one.
	relocating relocateAsk
	focus      bool
	// installed is whether this connect went through an install, which keeps
	// its step listed once done; at is the last state seen in progress, the
	// step a failure lands on.
	installed bool
	at        string
	path      widget.Editor
	rows      [folderRows]ui.Clickable
	cursor    int
	failTip   ui.Tooltip
	cancel    ui.Clickable
	primary   ui.Clickable

	// mu guards what the server answers off the frame.
	mu      sync.Mutex
	listing folderListing
	// gen counts the dialog's openings, so a listing asked for an earlier
	// one never lands in this one.
	gen int
	// asked is a relocate asked for off the frame, which opens the dialog.
	asked   relocateAsk
	opening bool
	failure string
	opened  string
}

// folderListing is the folders of dir, or why it could not be read; asked is
// the directory last asked for, and read whether any read has landed, since
// dir is "" both before one and for a name typed with no slash.
type folderListing struct {
	asked   string
	read    bool
	dir     string
	folders []string
	err     string
}

// relocateAsk is project, on server, whose folder path is gone.
type relocateAsk struct{ server, project, name, path string }

func (o *serverOpen) start(id string) {
	o.open, o.focus, o.id, o.relocating = true, true, id, relocateAsk{}
	o.installed, o.at, o.cursor = false, "", 0
	o.path.SetText(startPath)
	o.path.SetCaret(o.path.Len(), o.path.Len())
	o.mu.Lock()
	o.listing, o.opening, o.failure, o.opened = folderListing{}, false, "", ""
	o.gen++
	o.mu.Unlock()
}

// typedFolder is typed as the directory to list, through its last "/", and the
// start of a folder name to narrow it with.
func typedFolder(typed string) (dir, prefix string) {
	i := strings.LastIndex(typed, "/")
	return typed[:i+1], typed[i+1:]
}

// folderMatches is the folders that start with prefix, case aside, up to
// folderRows. Hidden ones only once prefix starts with a dot.
func folderMatches(folders []string, prefix string) []string {
	lower := strings.ToLower(prefix)
	var out []string
	for _, f := range folders {
		if strings.HasPrefix(f, ".") && !strings.HasPrefix(prefix, ".") {
			continue
		}
		if strings.HasPrefix(strings.ToLower(f), lower) && len(out) < folderRows {
			out = append(out, f)
		}
	}
	return out
}

// track follows the connect: the step it is in, and whether it installed.
func (o *serverOpen) track(s backend.Server) {
	switch s.State {
	case api.ServerConnecting, api.ServerReconnecting, api.ServerSignedIn, api.ServerInstalling, api.ServerStarting:
		o.at = s.State
	}
	if s.State == api.ServerInstalling {
		o.installed = true
	}
}

func (u *window) layoutServerOpen(gtx C, th *ui.Theme) {
	o := &u.servers.open
	if !o.open && !o.dialog.Animating(gtx) {
		return
	}
	s := u.serverOf(o.id)
	o.track(s)
	o.mu.Lock()
	listing, opening, failure, opened := o.listing, o.opening, o.failure, o.opened
	o.opened = ""
	o.mu.Unlock()
	if opened != "" {
		o.open = false
		u.showProject(opened)
	}
	ready := s.State == api.ServerReady
	on := th.On(th.Popover)
	var folders folderView
	if ready {
		folders = u.serverFolders(gtx, on, listing, failure)
	}
	matches := folders.matches
	o.cursor = min(o.cursor, max(len(matches)-1, 0))
	u.serverOpenActions(gtx, s, matches, opening)
	// A question about this server, ssh's or Update's, stands in for the
	// dialog until it is answered.
	_, asking := pendingQuestion([]backend.Server{s}, u.servers.ask.answered)
	shown := o.open && !asking && s.State != api.ServerOutdated
	d := th.Dialog(&o.dialog, shown, i18n.T("servers.open.title", i18n.Args{"name": s.Name}), "")
	d.Description = o.description(s)
	d.Root = &u.root
	d.Body = func(gtx C) D {
		if !ready {
			return o.steps(gtx, on, &u.root, s)
		}
		return o.folders(gtx, on, folders)
	}
	d.Actions = o.buttons(on, s, opening)
	if d.Layout(gtx) && shown {
		o.open = false
	}
	if o.focus && shown && ready {
		gtx.Execute(key.FocusCmd{Tag: &o.path})
		o.focus = false
	}
}

// serverOpenActions carries out the dialog's buttons and the field's Enter:
// Enter goes into the folder under the cursor, Open opens what the field
// names, Retry connects again.
func (u *window) serverOpenActions(gtx C, s backend.Server, matches []string, opening bool) {
	o := &u.servers.open
	dir, _ := typedFolder(o.path.Text())
	into := func(name string) {
		o.path.SetText(dir + name + "/")
		o.path.SetCaret(o.path.Len(), o.path.Len())
		o.cursor = 0
	}
	for i, name := range matches {
		if o.rows[i].Clicked(gtx) {
			into(name)
		}
	}
	entered, pressed := submitted(gtx, &o.path), o.primary.Clicked(gtx)
	switch {
	case entered && len(matches) > 0:
		into(matches[o.cursor])
	case (entered || pressed) && s.State == api.ServerReady && !opening:
		u.openRemoteFolder(o.id, o.path.Text())
	case pressed && s.State == api.ServerFailed:
		o.installed, o.at = false, ""
		u.connectServer(o.id, u.client.ConnectServer)
	}
	if o.cancel.Clicked(gtx) {
		o.open = false
	}
}

// pathKeys walks the folders with the arrows while the field has focus.
func (o *serverOpen) pathKeys(gtx C, shown int) {
	filters := []event.Filter{key.Filter{Focus: &o.path, Name: key.NameUpArrow}, key.Filter{Focus: &o.path, Name: key.NameDownArrow}}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		e, isKey := ev.(key.Event)
		if !isKey || e.State != key.Press {
			continue
		}
		if e.Name == key.NameDownArrow {
			o.cursor = min(o.cursor+1, max(shown-1, 0))
		} else {
			o.cursor = max(o.cursor-1, 0)
		}
	}
}

func (o *serverOpen) buttons(th *ui.Theme, s backend.Server, opening bool) []layout.Widget {
	cancel := th.Button(&o.cancel, i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantGhost
	primary := th.Button(&o.primary, i18n.T("servers.open.open"))
	primary.Disabled, primary.Busy = s.State != api.ServerReady, opening
	if s.State == api.ServerFailed {
		primary = th.Button(&o.primary, i18n.T("servers.open.retry"))
	}
	return []layout.Widget{cancel.Layout, primary.Layout}
}

func (o *serverOpen) steps(gtx C, th *ui.Theme, root *ui.Root, s backend.Server) D {
	var children []layout.FlexChild
	for _, c := range connectSteps(s, o.installed, o.at) {
		children = append(children, layout.Rigid(func(gtx C) D { return o.stepRow(gtx, th, root, s, c) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// description is where the server is while it connects, or the project whose
// folder moved.
func (o *serverOpen) description(s backend.Server) string {
	switch {
	case s.State != api.ServerReady:
		return s.Destination
	case o.relocating.project != "":
		return i18n.T("servers.open.relocate", i18n.Args{"name": o.relocating.name, "path": backend.IDOf(o.relocating.path)})
	}
	return ""
}

// folderView is what stands under the path field: the folders to pick, or the
// skeleton or the line that stands for them, and why something failed.
type folderView struct {
	matches []string
	state   layout.Widget
	failure string
}

// serverFolders reads the directory the path field names and says what stands
// under it, failure being why Open refused.
func (u *window) serverFolders(gtx C, th *ui.Theme, listing folderListing, failure string) folderView {
	o := &u.servers.open
	dir, prefix := typedFolder(o.path.Text())
	u.listFolders(dir)
	v := folderView{failure: failure}
	if !listing.read || listing.dir != dir {
		v.state = func(gtx C) D { return rowsSkeleton(gtx, th, ui.RowHeight) }
	} else {
		v.matches = folderMatches(listing.folders, prefix)
		v.failure = cmp.Or(failure, listing.err)
		if note := emptyFolders(listing, prefix, len(v.matches)); note != "" {
			v.state = func(gtx C) D { return toolsNote(gtx, th, note) }
		}
	}
	o.pathKeys(gtx, len(v.matches))
	return v
}

// emptyFolders is the line for a directory read with no folder to list, "" when
// there are some, when it could not be read, and when the only ones there are
// hidden, which a dot lists.
func emptyFolders(l folderListing, prefix string, shown int) string {
	switch {
	case shown > 0 || l.err != "":
		return ""
	case prefix != "":
		return i18n.T("servers.open.noMatch")
	case len(l.folders) > 0:
		return ""
	}
	return i18n.T("servers.open.noFolders")
}

// folders is the path field over v's state, or over the folders it narrows to,
// the one under the cursor carrying the Enter that goes into it.
func (o *serverOpen) folders(gtx C, th *ui.Theme, v folderView) D {
	field := th.Input(&o.path, "")
	field.Mono = true
	children := []layout.FlexChild{layout.Rigid(field.Layout), ui.VGap(1)}
	if v.state != nil {
		children = append(children, layout.Rigid(v.state))
	}
	for i, name := range v.matches {
		children = append(children, layout.Rigid(func(gtx C) D { return o.folderRow(gtx, th, i, name) }))
	}
	if v.failure != "" {
		children = append(children, ui.VGap(2), layout.Rigid(th.Text(ui.TextXS, v.failure).In(th.Destructive).Wrapped().Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (o *serverOpen) folderRow(gtx C, th *ui.Theme, i int, name string) D {
	row := th.PopoverRow(&o.rows[i], func(gtx C, th *ui.Theme) D {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx C) D { return icFolderPlain.Layout(gtx, ui.Space(4), th.MutedForeground) }),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextSM, name).Layout),
		}
		if i == o.cursor {
			children = append(children, layout.Rigid(th.KeyCap("↵").Layout))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
	row.Lit = i == o.cursor
	return row.Layout(gtx)
}
