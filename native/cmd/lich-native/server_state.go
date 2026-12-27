package main

import (
	"context"
	"encoding/json"
	"log"
	"slices"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// fromServer is list with server's entries ("" for the window's own
// backend's) replaced by fresh: the window's own lead, and each server's
// follow in the order they came.
func fromServer[T any](list []T, server string, fresh []T, key func(T) string) []T {
	kept := slices.DeleteFunc(slices.Clone(list), func(t T) bool { return backend.ServerOf(key(t)) == server })
	if server == "" {
		return append(slices.Clone(fresh), kept...)
	}
	return append(kept, fresh...)
}

func projectKey(p backend.Project) string { return p.ID }

// projectsOf is server's projects of ps.
func projectsOf(ps []backend.Project, server string) []backend.Project {
	return slices.DeleteFunc(slices.Clone(ps), func(p backend.Project) bool { return backend.ServerOf(p.ID) != server })
}

// forgetServer drops every entry of m keyed by one of server's keys.
func forgetServer[V any](m map[string]V, server string) {
	for key := range m {
		if backend.ServerOf(key) == server {
			delete(m, key)
		}
	}
}

// applyWhole takes the messages that carry a whole fact of server's backend
// ("" for the window's own), or have the window read its projects again: what
// they bring replaces only what that backend said before. It reports whether
// ev was one of them.
func (m *model) applyWhole(ctx context.Context, server string, ev backend.Event) bool {
	switch ev.Name {
	case api.ServicesEvent.Name:
		if list, err := backend.Decode(ev, api.ServicesEvent); err == nil {
			m.services.set(server, list)
		}
	case api.BotsEvent.Name:
		if list, err := backend.Decode(ev, api.BotsEvent); err == nil {
			m.bots.set(server, list)
		}
	case api.ChannelsEvent.Name:
		if list, err := backend.Decode(ev, api.ChannelsEvent); err == nil {
			m.channels.set(server, list)
		}
	case api.ThreadFixesEvent.Name:
		if list, err := backend.Decode(ev, api.ThreadFixesEvent); err == nil {
			m.threadFixes.set(server, list)
		}
	case api.SessionPullRequestsEvent.Name:
		if list, err := backend.Decode(ev, api.SessionPullRequestsEvent); err == nil {
			m.setSessionPRs(server, list)
		}
	case api.ChannelDeliveriesEvent.Name:
		if list, err := backend.Decode(ev, api.ChannelDeliveriesEvent); err == nil {
			m.deliveries.set(server, list)
			m.invalidate()
		}
	case api.ProjectsReorderedEvent.Name:
		if order, err := backend.Decode(ev, api.ProjectsReorderedEvent); err == nil {
			m.applyOrder(server, order.IDs)
		}
	case api.ProjectAddedEvent.Name, api.ProjectOpenedEvent.Name:
		m.closed.stale()
		m.reloadAfter(ctx, server, ev.Name)
	case api.SessionOpenedEvent.Name, api.SessionClosedEvent.Name, api.SessionsFiledEvent.Name, api.SessionsColoredEvent.Name:
		m.reloadAfter(ctx, server, ev.Name)
	case api.LibraryChangedEvent.Name:
		go func() {
			if err := m.library.load(ctx, m.clientOf(server)); err != nil {
				log.Printf("%s: %v", ev.Name, err)
			}
			m.reloadSubagentCards(ctx, m.clientOf(server), ev.Name)
		}()
	case api.SubagentCardsChangedEvent.Name:
		go m.reloadSubagentCards(ctx, m.clientOf(server), ev.Name)
	case api.ProfileChangedEvent.Name:
		if c, err := backend.Decode(ev, api.ProfileChangedEvent); err == nil {
			m.profileChanged(server, c)
		}
	case api.ProviderInstallEvent.Name:
		if step, err := backend.Decode(ev, api.ProviderInstallEvent); err == nil {
			m.installEvent(ctx, server, step)
		}
	case api.ClaudeProfileLoginEvent.Name, api.CodexProfileLoginEvent.Name:
		var step backend.ProfileLogin
		if json.Unmarshal(ev.Data, &step) == nil {
			m.loginStep(ctx, server, loginEventKind(ev.Name), step)
		}
	default:
		return false
	}
	return true
}

// clientOf is the client of server, the window's own backend's for "".
func (m *model) clientOf(server string) *backend.Client {
	if server == "" {
		return m.client
	}
	return m.client.For(backend.Key(server, ""))
}

// reloadBackend reads the projects of server's backend again, "" the
// window's own.
func (m *model) reloadBackend(ctx context.Context, server string) error {
	if server == "" {
		return m.reload(ctx)
	}
	return m.reloadServer(ctx, m.clientOf(server))
}

func (m *model) reloadAfter(ctx context.Context, server string, event string) {
	if err := m.reloadBackend(ctx, server); err != nil {
		log.Printf("reload after %s: %v", event, err)
	} else if err := m.loadFolds(ctx); err != nil {
		log.Printf("load folds after %s: %v", event, err)
	}
}

// reloadServer reads the projects of client's server in place of those it
// had; the window's own and other servers' stay as they are.
func (m *model) reloadServer(ctx context.Context, client *backend.Client) error {
	ps, err := client.LoadState(ctx)
	if err != nil {
		return err
	}
	normalizeCheckouts(ps)
	m.mu.Lock()
	ps, pruned := m.withoutClosedHere(client.Server(), ps)
	if pruned {
		go func() {
			if err := m.persistClosedHere(ctx); err != nil {
				log.Printf("save the projects closed here: %v", err)
			}
		}()
	}
	m.projects = fromServer(m.projects, client.Server(), ps, projectKey)
	m.providers.noteProjects(m.projects)
	m.noteServerProjects(client.Server())
	m.settleProjects()
	m.invalidate()
	return nil
}

// readServer reads what the window shows of client's server, as connect
// reads the window's own backend: on attach, and again after a drop, in
// place of what /events said before it.
func (m *model) readServer(ctx context.Context, client *backend.Client) error {
	server := client.Server()
	m.mu.Lock()
	m.status.forget(server)
	m.mu.Unlock()
	m.usage.forgetHeardFrom(server)
	if err := m.reloadServer(ctx, client); err != nil {
		return err
	}
	m.mu.Lock()
	m.status.restoreUnread(unreadSessions(projectsOf(m.projects, server)))
	m.mu.Unlock()
	if err := m.hydrateTurnStatesOf(ctx, client); err != nil {
		return err
	}
	if err := m.services.load(ctx, client); err != nil {
		return err
	}
	if err := m.threadFixes.load(ctx, client); err != nil {
		return err
	}
	m.readServerExtras(ctx, client)
	return nil
}

// readServerExtras reads the facts whose absence only leaves a badge or a
// list empty: a failure is logged, as connect does.
func (m *model) readServerExtras(ctx context.Context, client *backend.Client) {
	if err := m.loadBackgroundWork(ctx, client); err != nil {
		log.Printf("lich server %s: read the sessions working in the background: %v", client.Server(), err)
	}
	if err := m.loadSessionPRs(ctx, client); err != nil {
		log.Printf("lich server %s: read the linked pull requests: %v", client.Server(), err)
	}
	if err := m.bots.load(ctx, client); err != nil {
		log.Printf("lich server %s: read the bots: %v", client.Server(), err)
	}
	if err := m.bots.reloadEnv(ctx, client); err != nil {
		log.Printf("lich server %s: read the bots' secrets: %v", client.Server(), err)
	}
	// A server older than the record has no method for it: no group, no error.
	if err := m.deliveries.load(ctx, client); err != nil {
		log.Printf("lich server %s: read the channels' deliveries: %v", client.Server(), err)
	}
	if err := m.channels.load(ctx, client); err != nil {
		log.Printf("lich server %s: read the channels: %v", client.Server(), err)
	}
	if err := m.artifacts.load(ctx, client); err != nil {
		log.Printf("lich server %s: read the session artifacts: %v", client.Server(), err)
	}
	if err := m.hydrateBrowsers(ctx, client); err != nil {
		log.Printf("lich server %s: read the session browsers: %v", client.Server(), err)
	}
	if err := m.library.load(ctx, client); err != nil {
		log.Printf("lich server %s: read the library: %v", client.Server(), err)
	}
	if err := m.vetoes.load(ctx, client); err != nil {
		log.Printf("lich server %s: read subagent vetoes: %v", client.Server(), err)
	}
	if err := m.subagentCards.load(ctx, client); err != nil {
		log.Printf("lich server %s: read subagent cards: %v", client.Server(), err)
	}
	if err := m.chat.loadKinds(ctx, client); err != nil {
		log.Printf("lich server %s: read the chat providers: %v", client.Server(), err)
	}
	if err := m.machineOf(client.Server()).providers.reload(ctx); err != nil {
		log.Printf("lich server %s: read the providers: %v", client.Server(), err)
	}
}

// forgetServerFacts drops everything server said: its projects leave the
// window as a closed project does, and every store lets its entries go.
func (m *model) forgetServerFacts(server string) {
	m.mu.Lock()
	ids := projectsOf(m.projects, server)
	m.mu.Unlock()
	for _, p := range ids {
		if out, ok := m.closeProject(p.ID); ok && m.projectClosed != nil {
			m.projectClosed(out)
		}
	}
	m.services.set(server, nil)
	m.threadFixes.set(server, nil)
	m.setSessionPRs(server, nil)
	m.artifacts.forget(server)
	m.usage.forget(server)
	m.library.forget(server)
	m.vetoes.forget(server)
	m.subagentCards.forget(server)
	m.chat.forgetKinds(server)
	m.mu.Lock()
	m.status.forget(server)
	forgetServer(m.cwd, server)
	forgetServer(m.agent, server)
	forgetServer(m.sandbox, server)
	forgetServer(m.relay, server)
	forgetServer(m.git, server)
	forgetServer(m.base, server)
	forgetServer(m.prs, server)
	forgetServer(m.browsers.states, server)
	delete(m.machines, server)
	m.mu.Unlock()
	m.invalidate()
}
