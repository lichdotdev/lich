package main

import (
	"context"
	"log"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icServer    = icons.Lucide("server")
	icServerAdd = icons.Lucide("plus")
)

// serversUI is the remote servers' screens: Add server, the dialog that
// connects to one and picks a folder there, and what ssh and a server of
// another lich version ask on the way.
type serversUI struct {
	add      serverAdd
	open     serverOpen
	ask      serverAsk
	outdated serverOutdated
}

// layoutServers draws the servers' dialogs, the questions over the rest.
func (u *window) layoutServers(gtx C, th *ui.Theme) {
	u.layoutServerAdd(gtx, th)
	u.layoutServerOpen(gtx, th)
	u.layoutServerOutdated(gtx, th)
	u.layoutServerAsk(gtx, th)
}

// openServerFolder is a server's row in the Open project menu: the dialog
// that picks a folder there, connecting first when it is not ready.
func (u *window) openServerFolder(id string) {
	u.servers.open.start(id)
	u.servers.outdated.declined = ""
	if s, ok := u.model.remotes.byID(id); !ok || s.State != api.ServerReady {
		u.connectServer(id, u.client.ConnectServer)
	}
}

// connectServer runs connect (Connect, or Update) for server id off the
// frame. Where it stands comes back on the servers event; an error the event
// cannot carry, one from before the connect began, is a toast.
func (u *window) connectServer(id string, connect func(context.Context, string) error) {
	go func() {
		err := connect(u.ctx, id)
		if err == nil {
			return
		}
		log.Printf("connect to server %s: %v", id, err)
		if s, ok := u.model.remotes.byID(id); ok && (s.State == api.ServerFailed || s.State == api.ServerOutdated) {
			return
		}
		u.showToast(ui.Toast{Variant: ui.ToastError, Title: i18n.T("servers.open.connectFailed", i18n.Args{"name": u.model.serverName(id), "error": backend.ErrorText(err)})})
	}()
}

// serverOf is the saved server id with its connection, a disconnected one
// named by its id until the backend first names it.
func (u *window) serverOf(id string) backend.Server {
	if s, ok := u.model.remotes.byID(id); ok {
		return s
	}
	return backend.Server{ID: id, Name: id, State: api.ServerConnecting}
}

// listFolders asks the open dialog's server for the folders of dir once per
// directory typed, off the frame.
func (u *window) listFolders(dir string) {
	o := &u.servers.open
	o.mu.Lock()
	if o.listing.asked == dir {
		o.mu.Unlock()
		return
	}
	o.listing.asked = dir
	gen, id := o.gen, o.id
	o.mu.Unlock()
	go func() {
		f, err := u.client.For(backend.Key(id, "")).Folders(u.ctx, dir)
		o.mu.Lock()
		if o.listing.asked == dir && o.gen == gen {
			o.listing = folderListing{asked: dir, dir: dir, folders: f.Folders}
			if err != nil {
				o.listing.err = backend.ErrorText(err)
			}
		}
		o.mu.Unlock()
		u.model.invalidate()
	}()
}

// openRemoteFolder opens path on server id as a project, a tab like any
// other, and hands its key to the frame to show.
func (u *window) openRemoteFolder(id, path string) {
	o := &u.servers.open
	o.mu.Lock()
	o.opening, o.failure = true, ""
	o.mu.Unlock()
	go func() {
		key, err := u.adoptOn(id, path)
		o.mu.Lock()
		o.opening = false
		if err != nil {
			o.failure = backend.ErrorText(err)
		} else {
			o.opened = key
		}
		o.mu.Unlock()
		u.model.invalidate()
	}()
}

// adoptOn adds the folder at path on server id as a project and reads it
// into the window, answering its key.
func (u *window) adoptOn(id, path string) (string, error) {
	f, err := u.client.For(backend.Key(id, "")).Folders(u.ctx, path)
	if err != nil {
		return "", err
	}
	p := f.Project
	if err := u.client.For(p.ID).AddProject(u.ctx, p.ID, p.Name, p.Path); err != nil {
		return "", err
	}
	if err := u.model.reloadBackend(u.ctx, id); err != nil {
		return "", err
	}
	u.logErr("load folds", u.model.loadFolds(u.ctx))
	return p.ID, nil
}

// detachedTab is the tab of project when it lives on a server the window has
// no way to right now.
func detachedTab(tabs []projectTab, project string) (projectTab, bool) {
	for _, t := range tabs {
		if t.ID == project && t.server != "" && t.detached {
			return t, true
		}
	}
	return projectTab{}, false
}

// serverCover takes the stage of a project whose server dropped: what it
// would draw is stale, and a terminal there would type into nothing. Only
// that server's tabs get it; the rest of the window goes on.
func serverCover(gtx C, th *ui.Theme, name string) D {
	return layout.Center.Layout(gtx, func(gtx C) D {
		return th.SpinnerLine(gtx, i18n.T("servers.reconnecting", i18n.Args{"name": name}))
	})
}
