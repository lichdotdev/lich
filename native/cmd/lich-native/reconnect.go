package main

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/lichdotdev/lich/native/backend"
)

// A dropped /events or /ws is tried again, on the same backend only, waiting
// reconnectFirstWait and doubling up to reconnectMaxWait between tries. After
// reconnectGiveUp without one that held, the window gives lich up: a backend
// killed outright never comes back, and the window says how to reopen it.
const (
	reconnectFirstWait = 250 * time.Millisecond
	reconnectMaxWait   = 5 * time.Second
	reconnectGiveUp    = 2 * time.Minute
)

var reconnectBackoff = backoff{first: reconnectFirstWait, most: reconnectMaxWait, giveUp: reconnectGiveUp}

type backoff struct{ first, most, giveUp time.Duration }

// retry calls try until it succeeds, refuses for good (backend.ErrOtherBackend),
// ctx ends, or the next wait would end past giveUp; it returns try's last error.
func (b backoff) retry(ctx context.Context, try func() error) error {
	wait, deadline := b.first, time.Now().Add(b.giveUp)
	for {
		err := try()
		if err == nil || errors.Is(err, backend.ErrOtherBackend) || time.Now().Add(wait).After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		wait = min(wait*2, b.most)
	}
}

// sockets is one attachment to a backend: /events and /ws under one
// context, so either one ending ends both.
type sockets struct {
	events   <-chan backend.Event
	replaced func() bool
	wsDone   <-chan struct{}
	cancel   context.CancelFunc
}

// attachment is the window's hold on one backend: its sockets, what its
// events feed, and what a drop and a loss of them change. The local backend's
// feed the model and cover the window (local); a server's are its own
// (servers.go), and no other backend's drop touches them.
type attachment struct {
	ctx             context.Context
	client          *backend.Client
	terms           *terminals
	retry           backoff
	follow          func(ctx context.Context, events <-chan backend.Event)
	catchUp         func() error
	setReconnecting func(on bool)
	markLost        func()
}

// local is the attachment to the backend the window started on.
func (u *window) local() attachment {
	return attachment{ctx: u.ctx, client: u.client, terms: u.terms, retry: u.reconnect, follow: u.model.follow,
		catchUp: u.catchUp, setReconnecting: u.model.setReconnecting, markLost: u.model.markLost}
}

// dial opens the local backend's sockets.
func (u *window) dial() (sockets, error) { return u.local().dial() }

// stayAttached keeps the window on the local backend until it closes.
func (u *window) stayAttached(s sockets) { u.local().stayAttached(s) }

// dial opens /events and then /ws, and types through the new /ws from then on.
func (a attachment) dial() (sockets, error) {
	ctx, cancel := context.WithCancel(a.ctx)
	events, replaced, err := a.client.Events(ctx)
	if err != nil {
		cancel()
		return sockets{}, err
	}
	stream, done, err := a.client.Terminal(ctx, a.terms.onOutput, a.terms.onReplay)
	if err != nil {
		cancel()
		return sockets{}, err
	}
	a.terms.setStream(a.client.Server(), stream)
	return sockets{events: events, replaced: replaced, wsDone: done, cancel: cancel}, nil
}

// stayAttached applies /events until a.ctx ends, attaching again after a
// drop. The token is what tells a drop from another lich: each backend draws
// its own, so a lich restarted on the same port refuses this window's (a
// restart closes the window anyway, with window-close). A socket another
// window took is never taken back.
func (a attachment) stayAttached(s sockets) {
	for {
		replaced := a.followUntilDrop(s)
		if a.ctx.Err() != nil {
			return
		}
		if replaced {
			log.Printf("%s: another window took lich's sockets", a.name())
			a.markLost()
			return
		}
		next, err := a.reattach()
		if err != nil {
			if a.ctx.Err() == nil {
				log.Printf("reconnect to %s: %v", a.name(), err)
				a.markLost()
			}
			return
		}
		s = next
	}
}

// name is the backend in a log line.
func (a attachment) name() string {
	if server := a.client.Server(); server != "" {
		return "lich server " + server
	}
	return "lich"
}

// followUntilDrop applies s's events until either socket ends, and reports
// whether another window took them.
func (a attachment) followUntilDrop(s sockets) bool {
	go func() {
		<-s.wsDone
		s.cancel()
	}()
	a.follow(a.ctx, s.events)
	s.cancel()
	return s.replaced()
}

// reattach dials again until it holds, showing the backend as reconnecting
// meanwhile, and reads what the drop may have hidden.
func (a attachment) reattach() (sockets, error) {
	a.setReconnecting(true)
	defer a.setReconnecting(false)
	var s sockets
	err := a.retry.retry(a.ctx, func() error {
		next, err := a.dial()
		if err != nil {
			return err
		}
		if err := a.catchUp(); err != nil {
			next.cancel()
			return err
		}
		s = next
		return nil
	})
	return s, err
}

// catchUp reads again what a fresh window reads on connect: /events replays
// nothing, so whatever it carried during the drop is lost.
func (u *window) catchUp() error {
	u.model.forgetHeard()
	if err := u.readLive(); err != nil {
		return err
	}
	if err := u.model.hydrateBrowsers(u.ctx, u.client); err != nil {
		u.logErr("read the session browsers", err)
	}
	u.terms.reseed(u.ctx, "")
	return nil
}
