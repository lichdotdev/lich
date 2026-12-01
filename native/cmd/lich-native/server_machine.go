package main

import (
	"github.com/lichdotdev/lich/native/backend"
)

// machineProfiles are one lich's profile books, by provider.
type machineProfiles struct {
	claude, codex, omp *profileBook
	xdg                map[string]*profileBook
}

func (p machineProfiles) book(kind string) *profileBook {
	switch kind {
	case claudeKind:
		return p.claude
	case codexKind:
		return p.codex
	case ompKind:
		return p.omp
	}
	return p.xdg[kind]
}

// serverMachine is what the window keeps of a server's own lich beside its
// projects: its providers and who is signed in to them there, which Settings
// shows in that server's scope.
type serverMachine struct {
	providers *providerBook
	profiles  machineProfiles
}

// newServerMachine reads nothing yet: Settings has the books read when it
// shows the server. A server's profiles quote no plan, since a plan reading's
// key names no machine and would land on this computer's.
func newServerMachine(c *backend.Client, invalidate func()) *serverMachine {
	book := func(p profileProvider) *profileBook {
		p.quotaPrefix = ""
		return newProfileBook(p, c, invalidate, nil)
	}
	xdg := map[string]*profileBook{}
	for _, p := range xdgProfileProviders {
		xdg[p.kind] = book(p)
	}
	return &serverMachine{
		providers: newProviderBook(c, invalidate),
		profiles:  machineProfiles{claude: book(claudeProfileProvider), codex: book(codexProfileProvider), omp: book(ompProfileProvider), xdg: xdg},
	}
}

// providersOn is the providers of server's lich, the window's own for "".
func (m *model) providersOn(server string) *providerBook {
	if server == "" {
		return m.providers
	}
	return m.machineOf(server).providers
}

// profilesOn is the profile books of server's lich, the window's own for "".
func (m *model) profilesOn(server string) machineProfiles {
	if server == "" {
		return machineProfiles{claude: m.profiles, codex: m.codexProfiles, omp: m.ompProfiles, xdg: m.xdgProfiles}
	}
	return m.machineOf(server).profiles
}

func (m *model) machineOf(server string) *serverMachine {
	m.mu.Lock()
	defer m.mu.Unlock()
	if mc := m.machines[server]; mc != nil {
		return mc
	}
	if m.machines == nil {
		m.machines = map[string]*serverMachine{}
	}
	mc := newServerMachine(m.client.For(backend.Key(server, "")), m.invalidate)
	mc.providers.noteProjects(projectsOf(m.projects, server))
	m.machines[server] = mc
	return mc
}

// noteServerProjects hands server's book its projects again; the caller
// holds m.mu.
func (m *model) noteServerProjects(server string) {
	if mc := m.machines[server]; mc != nil {
		mc.providers.noteProjects(projectsOf(m.projects, server))
	}
}
