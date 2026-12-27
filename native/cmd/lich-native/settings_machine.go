package main

import (
	"slices"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// settingsServer is a server the window holds, as the scope selector lists
// it.
type settingsServer struct {
	id, name, destination string
	offline, down         bool
}

// serverScope is the Global of server's own lich.
func serverScope(server string) string { return backend.Key(server, "") }

// globalScope reports whether scope is a Global, this computer's ("") or a
// server's, rather than a project.
func globalScope(scope string) bool { return backend.IDOf(scope) == "" }

// inProject reports whether the open scope is a project's.
func (s *settingsScreen) inProject() bool { return !globalScope(s.scope) }

// machineBinding is the lich the pages read and write, as the frame last
// bound it: the writes and reads the pages start off the frame load it
// rather than the scope the frame may be changing.
type machineBinding struct {
	client *backend.Client
	book   *providerBook
}

// machine is the client of the lich the open scope belongs to, whose
// settings, providers and sign-ins the machine-level pages read and write.
func (s *settingsScreen) machine() *backend.Client {
	if b := s.bound.Load(); b != nil {
		return b.client
	}
	return s.client
}

// windowSections are about this window, not a lich: they exist only in this
// computer's Global. Services is per project, and a server's Global has no
// Home whose services it could show.
var windowSections = []string{
	sectionGeneral, sectionHotkeys, sectionAppearance, sectionEditor, sectionChat,
	sectionServices, sectionExtensions, sectionThemes, sectionBots, sectionServers, sectionUpdates, sectionHelp,
}

// shownIn reports whether section id has a page in scope: a project has the
// ones it can change.
func shownIn(id, scope string) bool {
	if !globalScope(scope) {
		return sectionByID(id).projectScoped()
	}
	return backend.ServerOf(scope) == "" || !slices.Contains(windowSections, id)
}

// globalFor is the Global that has section's page: the scope's own machine's,
// else this computer's.
func (s *settingsScreen) globalFor(section string) string {
	if global := serverScope(backend.ServerOf(s.scope)); s.shows(section, global) {
		return global
	}
	return ""
}

// reachable reports whether server's lich can be edited now: this computer's
// always, a server's only while connected.
func (s *settingsScreen) reachable(server string) bool {
	return server == "" || slices.ContainsFunc(s.savedServers(), func(srv settingsServer) bool { return srv.id == server && !srv.offline })
}

// showMachine follows a scope that moved to another lich: its books in place
// of the last one's, its providers and the verdicts asked again, and a page it
// has none of left for Providers. The providers are read again even when the
// book holds them: an agent installed by hand on a server since shows.
func (s *settingsScreen) showMachine(server string) {
	if s.shownServer != server {
		s.providers.open = ""
	}
	s.bindMachine(server)
	if !s.shows(s.section, s.scope) {
		s.section, s.page = defaultSection, ""
	}
	s.sandbox.mu.Lock()
	s.sandbox.machine = sandboxMachine{}
	s.sandbox.mu.Unlock()
	s.vcs.revalidate()
	s.providers.revalidate()
	s.providersChanged()
	s.refresh()
}

// bindMachine points the provider pages at server's books, the window's own
// for "".
func (s *settingsScreen) bindMachine(server string) {
	moved := s.shownServer != server
	if moved {
		s.providers.leave(s)
	}
	s.shownServer = server
	if s.machines != nil {
		book, profiles := s.machines(server)
		s.providers.book = book
		s.providers.bindProfiles(server, profiles, s.openTerminal)
	}
	s.bound.Store(&machineBinding{client: s.client.For(serverScope(server)), book: s.providers.book})
	if moved {
		// After the store: an answer of the last machine's that lands from here
		// on is dropped, and one that landed before goes with this.
		s.vcs.forget()
	}
}

// scopeServers are the servers the scope selector lists.
func (s *settingsScreen) scopeServers() []settingsServer {
	return slices.DeleteFunc(s.savedServers(), func(srv settingsServer) bool { return srv.offline && serverScope(srv.id) != s.scope })
}

func (s *settingsScreen) savedServers() []settingsServer {
	if s.servers == nil {
		return nil
	}
	return s.servers()
}

// noTerminal is why a command could not open its shell card on server ("" for
// this computer): no project of that machine is open to hold it.
func (s *settingsScreen) noTerminal(server string) string {
	if server == "" {
		return i18n.T("settings.settingsProfiles.noTerminal")
	}
	return i18n.T("settings.settingsProfiles.noTerminalOn", i18n.Args{"server": s.serverName(server)})
}

// serverName is what the scope selector calls server, its id when the window
// no longer holds it.
func (s *settingsScreen) serverName(server string) string {
	for _, srv := range s.savedServers() {
		if srv.id == server {
			return srv.name
		}
	}
	return server
}

// bindSettingsMachines gives Settings the servers whose lich it edits and the
// books of each.
func (u *window) bindSettingsMachines() {
	u.settings.servers = u.settingsServers
	u.settings.machines = func(server string) (*providerBook, machineProfiles) {
		return u.model.providersOn(server), u.model.profilesOn(server)
	}
	u.settings.openTerminal = u.openLoginTerminal
	u.settings.installs = &u.model.installs
	u.settings.install = func(c *backend.Client, id string) { u.model.installProvider(u.ctx, c, id) }
	u.settings.bindMachine("")
}
