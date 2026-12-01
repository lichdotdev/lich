package main

import (
	"context"
	"fmt"

	"github.com/lichdotdev/lich/native/backend"
)

// serverLink is how the window holds a server: the context its sockets live
// under, and whether they are attaching again after a drop or were given up.
type serverLink struct {
	cancel       context.CancelFunc
	reconnecting bool
	lost         bool
}

// addServer attaches the window to the lich on server, reached at rt, the
// loopback port and token the local backend's ssh tunnel answers on: its own
// client, sockets and reconnect. Keys of server reach it from then on
// (backend.Client.For).
func (u *window) addServer(server string, rt backend.Runtime) error {
	client, err := u.client.AddServer(server, rt)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(u.ctx)
	a := u.serverAttachment(ctx, client)
	s, err := a.dial()
	if err != nil {
		cancel()
		u.client.RemoveServer(server)
		return fmt.Errorf("attach to lich server %s: %w", server, err)
	}
	u.model.holdServer(server, cancel)
	go a.stayAttached(s)
	return nil
}

// removeServer lets server go: its sockets close, and a call on one of its
// keys fails from then on.
func (u *window) removeServer(server string) {
	u.client.RemoveServer(server)
	u.model.dropServer(server)
	u.terms.setStream(server, nil)
}

func (u *window) serverAttachment(ctx context.Context, client *backend.Client) attachment {
	server := client.Server()
	return attachment{ctx: ctx, client: client, terms: u.terms, retry: u.reconnect, follow: skipEvents,
		catchUp:         func() error { u.terms.reseed(ctx, server); return nil },
		setReconnecting: func(on bool) { u.model.setServerReconnecting(server, on) },
		markLost:        func() { u.model.markServerLost(server) }}
}

// skipEvents reads a server's /events and applies none of them.
// shortcut: no store holds a server's projects yet, so nothing reads what
// its events say; apply them once the stores take a server's state.
func skipEvents(_ context.Context, events <-chan backend.Event) {
	for range events {
	}
}

func (m *model) holdServer(server string, cancel context.CancelFunc) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.servers == nil {
		m.servers = map[string]*serverLink{}
	}
	m.servers[server] = &serverLink{cancel: cancel}
}

func (m *model) dropServer(server string) {
	m.mu.Lock()
	l := m.servers[server]
	delete(m.servers, server)
	m.mu.Unlock()
	if l != nil {
		l.cancel()
	}
	m.invalidate()
}

func (m *model) setServerReconnecting(server string, on bool) {
	m.editServer(server, func(l *serverLink) { l.reconnecting = on })
}

func (m *model) markServerLost(server string) {
	m.editServer(server, func(l *serverLink) { l.lost = true })
}

func (m *model) editServer(server string, edit func(*serverLink)) {
	m.mu.Lock()
	l := m.servers[server]
	if l != nil {
		edit(l)
	}
	m.mu.Unlock()
	if l != nil {
		m.invalidate()
	}
}

// serverDetached reports whether the window has no way to server right now:
// it is reconnecting, or gave the server up. A server the window does not
// hold is detached.
func (m *model) serverDetached(server string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.servers[server]
	return l == nil || l.lost || l.reconnecting
}
