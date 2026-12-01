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

// sockets is one attachment to the backend: /events and /ws under one
// context, so either one ending ends both.
type sockets struct {
	events   <-chan backend.Event
	replaced func() bool
	wsDone   <-chan struct{}
	cancel   context.CancelFunc
}

// dial opens /events and then /ws, and types through the new /ws from then on.
func (u *window) dial() (sockets, error) {
	ctx, cancel := context.WithCancel(u.ctx)
	events, replaced, err := u.client.Events(ctx)
	if err != nil {
		cancel()
		return sockets{}, err
	}
	stream, done, err := u.client.Terminal(ctx, u.terms.onOutput, u.terms.onReplay)
	if err != nil {
		cancel()
		return sockets{}, err
	}
	u.terms.setStream(stream)
	return sockets{events: events, replaced: replaced, wsDone: done, cancel: cancel}, nil
}

// stayAttached applies /events until the window closes, attaching again
// after a drop. The token is what tells a drop from another lich: each
// backend draws its own, so a lich restarted on the same port refuses this
// window's (a restart closes the window anyway, with window-close). A socket
// another window took is never taken back.
func (u *window) stayAttached(s sockets) {
	for {
		replaced := u.follow(s)
		if u.ctx.Err() != nil {
			return
		}
		if replaced {
			log.Print("another window took lich's sockets")
			u.model.markLost()
			return
		}
		next, err := u.reattach()
		if err != nil {
			if u.ctx.Err() == nil {
				log.Printf("reconnect to lich: %v", err)
				u.model.markLost()
			}
			return
		}
		s = next
	}
}

// follow applies s's events until either socket ends, and reports whether
// another window took them.
func (u *window) follow(s sockets) bool {
	go func() {
		<-s.wsDone
		s.cancel()
	}()
	u.model.follow(u.ctx, s.events)
	s.cancel()
	return s.replaced()
}

// reattach dials again until it holds, showing the window as reconnecting
// meanwhile, and reads what the drop may have hidden.
func (u *window) reattach() (sockets, error) {
	u.model.setReconnecting(true)
	defer u.model.setReconnecting(false)
	var s sockets
	err := u.reconnect.retry(u.ctx, func() error {
		next, err := u.dial()
		if err != nil {
			return err
		}
		if err := u.catchUp(); err != nil {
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
	if err := u.model.hydrateBrowsers(u.ctx); err != nil {
		u.logErr("read the session browsers", err)
	}
	u.terms.reseed(u.ctx)
	return nil
}
