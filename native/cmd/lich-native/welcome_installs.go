package main

import (
	"context"
	"log"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// installStep is a provider's install as the backend last reported it.
type installStep struct {
	running  bool
	progress float64
	// failure is why the last install failed, in the backend's one line.
	failure string
}

// installKey is a provider on one machine: server "" is this computer.
type installKey struct{ server, id string }

// installBook is the window's one store of the provider installs, by
// machine, fed by ProviderInstallEvent; the Welcome and Settings › Providers
// read it. Every method is safe from any goroutine.
type installBook struct {
	mu    sync.Mutex
	steps map[installKey]installStep
}

func (b *installBook) of(server, id string) installStep {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.steps[installKey{server, id}]
}

// running reports an install under way on server.
func (b *installBook) running(server string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for k, step := range b.steps {
		if k.server == server && step.running {
			return true
		}
	}
	return false
}

func (b *installBook) set(server, id string, step installStep) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.steps == nil {
		b.steps = map[installKey]installStep{}
	}
	b.steps[installKey{server, id}] = step
}

// start shows an install running before the backend's first step arrives.
func (b *installBook) start(server, id string) { b.set(server, id, installStep{running: true}) }

// take is one step of an install on server.
func (b *installBook) take(server string, ev api.ProviderInstall) {
	b.set(server, ev.ID, installStep{running: !ev.Done, progress: ev.Progress, failure: ev.Error})
}

// installEvent takes a step of an install on server ("" for this computer).
// A finished one switches the provider on there, so the launch menus list it,
// and reaches the store only once that machine's provider book and the
// provider's profiles were read again: the screen that shows the install
// never sees it done with the provider still missing.
func (m *model) installEvent(ctx context.Context, server string, ev api.ProviderInstall) {
	if !ev.Done || ev.Error != "" {
		m.installs.take(server, ev)
		m.invalidate()
		return
	}
	go func() {
		if err := m.clientOf(server).SetSetting(ctx, providerEnabledKey(ev.ID), "", "1"); err != nil {
			log.Printf("switch %s on after its install: %v", ev.ID, err)
		}
		if err := m.providersOn(server).reload(ctx); err != nil {
			log.Printf("providers after an install: %v", err)
		}
		if book := m.profilesOn(server).book(ev.ID); book != nil {
			if err := book.reload(ctx); err != nil {
				log.Printf("%s profiles after an install: %v", ev.ID, err)
			}
		}
		m.installs.take(server, ev)
		m.invalidate()
	}()
}

// installProvider starts installing id on c's machine; a refusal ends the
// install on the backend's sentence at once.
func (m *model) installProvider(ctx context.Context, c *backend.Client, id string) {
	server := c.Server()
	m.installs.start(server, id)
	m.invalidate()
	go func() {
		if err := c.InstallProvider(ctx, id); err != nil {
			m.installs.take(server, api.ProviderInstall{ID: id, Done: true, Error: backend.ErrorText(err)})
			m.invalidate()
		}
	}()
}
