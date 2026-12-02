package main

import (
	"context"
	"fmt"

	"github.com/lichdotdev/lich/native/backend"
)

// serverLink is how the window holds a server: the context its sockets live
// under, closed once nothing applies its events any more (done), and whether
// they are attaching again after a drop or were given up.
type serverLink struct {
	rt           backend.Runtime
	cancel       context.CancelFunc
	done         chan struct{}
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
	if err == nil {
		if err = u.model.readServer(ctx, client); err != nil {
			s.cancel()
		} else {
			u.deliverClosedCards(client)
		}
	}
	if err != nil {
		cancel()
		u.client.RemoveServer(server)
		u.terms.setStream(server, nil)
		return fmt.Errorf("attach to lich server %s: %w", server, err)
	}
	done := make(chan struct{})
	u.model.holdServer(server, rt, cancel, done)
	go func() {
		defer close(done)
		a.stayAttached(s)
	}()
	return nil
}

// removeServer lets server go: its sockets close, what it said leaves the
// stores, and a call on one of its keys fails from then on. The stores are
// emptied once the server's events stopped being applied, so one that was
// in flight cannot put back what they lost.
func (u *window) removeServer(server string) {
	u.client.RemoveServer(server)
	if done := u.model.dropServer(server); done != nil {
		<-done
	}
	u.terms.setStream(server, nil)
	u.model.forgetServerFacts(server)
}

func (u *window) serverAttachment(ctx context.Context, client *backend.Client) attachment {
	server := client.Server()
	follow := func(ctx context.Context, events <-chan backend.Event) { u.model.followFrom(ctx, server, events) }
	return attachment{ctx: ctx, client: client, terms: u.terms, retry: u.reconnect, follow: follow,
		catchUp: func() error {
			if err := u.model.readServer(ctx, client); err != nil {
				return err
			}
			u.terms.reseed(ctx, server)
			u.deliverClosedCards(client)
			return nil
		},
		setReconnecting: func(on bool) { u.model.setServerReconnecting(server, on) },
		markLost:        func() { u.model.markServerLost(server) }}
}

func (m *model) holdServer(server string, rt backend.Runtime, cancel context.CancelFunc, done chan struct{}) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.servers == nil {
		m.servers = map[string]*serverLink{}
	}
	m.servers[server] = &serverLink{rt: rt, cancel: cancel, done: done}
}

// dropServer closes server's sockets and returns what closes once its events
// stopped being applied, nil for a server the window does not hold.
func (m *model) dropServer(server string) <-chan struct{} {
	m.mu.Lock()
	l := m.servers[server]
	delete(m.servers, server)
	m.mu.Unlock()
	m.invalidate()
	if l == nil {
		return nil
	}
	l.cancel()
	return l.done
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
