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

// newServerMachine reads nothing yet: the providers are read with the server,
// for the empty stage of its projects, and Settings has the profiles read when
// it shows the server. A server's profiles quote no plan, since a plan
// reading's key names no machine and would land on this computer's.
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

// agentlessServer is the server of the shown project when its lich has read
// its providers and found none installed: "" for a project on this computer,
// and until the read lands.
func (m *model) agentlessServer() string {
	m.mu.Lock()
	server := ""
	if p := m.shownProject(); p != nil {
		server = backend.ServerOf(p.ID)
	}
	m.mu.Unlock()
	if server == "" || !m.providersOn(server).noneInstalled() {
		return ""
	}
	return server
}

// showServerProviders opens Settings › Providers in server's scope.
func (u *window) showServerProviders(server string) {
	tabs, _ := u.model.projectTabs()
	u.settings.openSection(sectionProviders)
	u.settings.providers.open = ""
	u.settings.show(serverScope(server), settingsProjectsOf(tabs))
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
