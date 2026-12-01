package main

import (
	"log"
	"slices"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// serverStore is the saved servers and where each connection stands, as the
// window's own backend last said: read on attach, then from the servers event.
type serverStore struct {
	mu   sync.Mutex
	list []backend.Server
}

func (s *serverStore) set(list []backend.Server) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = list
}

func (s *serverStore) all() []backend.Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.list)
}

// byID is server id as last said, false for one the backend never named.
func (s *serverStore) byID(id string) (backend.Server, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, srv := range s.list {
		if srv.ID == id {
			return srv, true
		}
	}
	return backend.Server{}, false
}

// setRemotes takes the backend's new word on the servers.
func (m *model) setRemotes(list []backend.Server) {
	m.remotes.set(list)
	if m.remotesChanged != nil {
		m.remotesChanged()
	}
	m.invalidate()
}

// readServers asks the window's own backend for the servers: on attach and
// after a drop, when events about them may have gone unheard.
func (u *window) readServers() {
	list, err := u.client.Servers(u.ctx)
	if err != nil {
		u.logErr("read the servers", err)
		return
	}
	u.model.setRemotes(list)
}

// serverWants is what the window should hold of each server: the runtime of
// every one that is ready, and of one reconnecting that it holds already,
// whose own sockets attach again.
func serverWants(list []backend.Server, held func(id string) (backend.Runtime, bool)) map[string]backend.Runtime {
	want := map[string]backend.Runtime{}
	for _, s := range list {
		switch s.State {
		case api.ServerReady:
			want[s.ID] = backend.Runtime{Port: s.Port, Token: s.Token}
		case api.ServerReconnecting:
			if rt, ok := held(s.ID); ok {
				want[s.ID] = rt
			}
		}
	}
	return want
}

// syncServers attaches the window to every server that came up and lets go
// of every one that went down, was deleted or moved port. It reads the store
// when it runs, so of two syncs racing the later one still ends on the latest
// word; serverSync keeps them from overlapping.
func (u *window) syncServers() {
	u.serverSync.Lock()
	defer u.serverSync.Unlock()
	want := serverWants(u.model.remotes.all(), u.model.serverRuntime)
	changed := false
	for _, id := range u.model.heldServers() {
		rt, _ := u.model.serverRuntime(id)
		if w, ok := want[id]; !ok || w != rt {
			u.removeServer(id)
			changed = true
		}
	}
	for id, rt := range want {
		if _, held := u.model.serverRuntime(id); held {
			continue
		}
		if err := u.addServer(id, rt); err != nil {
			log.Print(err)
			continue
		}
		changed = true
	}
	if changed {
		// The open-project menu lists the closed projects of the servers held.
		u.model.closed.stale()
		u.model.invalidate()
	}
}

// serverTab is what a tab of server's project shows of it: its name, where
// ssh reaches it, and whether the window has no way to it right now. The
// caller holds m.mu.
func (m *model) serverTab(server string) (name, destination string, detached bool) {
	s, known := m.remotes.byID(server)
	name, destination = server, ""
	if known {
		name, destination = s.Name, s.Destination
	}
	l := m.servers[server]
	return name, destination, l == nil || l.lost || l.reconnecting || s.State == api.ServerReconnecting
}

func (m *model) serverRuntime(id string) (backend.Runtime, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.servers[id]
	if l == nil {
		return backend.Runtime{}, false
	}
	return l.rt, true
}

func (m *model) heldServers() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.servers))
	for id := range m.servers {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// serverName is server id's name as saved, the id itself while unknown.
func (m *model) serverName(id string) string { return serverNameIn(&m.remotes, id) }

// hostOf is the name of the server key lives on, "" on this computer.
func (m *model) hostOf(key string) string {
	if server := backend.ServerOf(key); server != "" {
		return m.serverName(server)
	}
	return ""
}

func serverNameIn(store *serverStore, id string) string {
	if s, ok := store.byID(id); ok {
		return s.Name
	}
	return id
}
