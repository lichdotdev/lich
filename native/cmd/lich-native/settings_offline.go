package main

import (
	"slices"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// resolveMachine returns true when the pane is blocked or the switch
// already started the reads that opening Settings would start.
func (s *settingsScreen) resolveMachine(projects []settingsProject) bool {
	server := backend.ServerOf(s.scope)
	servers := s.savedServers()
	previous := s.offline
	s.offline = settingsServer{}
	if server != "" {
		i := slices.IndexFunc(servers, func(srv settingsServer) bool { return srv.id == server })
		if i < 0 {
			s.openServersPage()
			server = ""
		} else if servers[i].offline {
			s.offline = servers[i]
			s.projects = s.keepProject(projects)
			if previous.id != server {
				s.providers.bin = binInput{}
				if s.shownServer != server {
					s.bindMachine(server)
				}
			}
			return true
		}
	}
	s.projects = projects
	s.scope = resolveScope(s.scope, projects, servers)
	if s.scope == "" && server != "" {
		s.openServersPage()
		server = ""
	}
	if server == s.shownServer && previous.id == "" {
		return false
	}
	s.showMachine(server)
	return true
}

// A disconnect can take the project's tab with it. Keep its name and key
// until the server answers again or is removed from the saved list.
func (s *settingsScreen) keepProject(projects []settingsProject) []settingsProject {
	if !s.inProject() || slices.ContainsFunc(projects, func(p settingsProject) bool { return p.id == s.scope }) {
		return projects
	}
	for _, p := range s.projects {
		if p.id == s.scope {
			return append(slices.Clip(projects), p)
		}
	}
	return projects
}

func (s *settingsScreen) openServersPage() {
	s.scope, s.section, s.page = "", sectionServers, ""
}

func (s *settingsScreen) offlinePane(gtx C, th *ui.Theme) D {
	srv := s.offline
	if srv.down && s.openServers.Clicked(gtx) {
		s.openServersPage()
		s.nav.closeSearch(gtx)
		s.invalidate()
		return D{Size: gtx.Constraints.Max}
	}
	layout.NW.Layout(gtx, func(gtx C) D {
		return th.ScreenHeader(gtx, s.shown().label(), layout.Rigid(func(gtx C) D { return s.scopePill(gtx, th) }))
	})
	if !srv.down {
		return serverCover(gtx, th, srv.name)
	}
	button := th.Button(&s.openServers, i18n.T("servers.openServers"))
	button.Size, button.Variant = ui.SizeSM, ui.VariantSecondary
	title := i18n.T("servers.notConnected", i18n.Args{"name": srv.name})
	return th.EmptyState(icScopeServer, title, "", button.Layout).Layout(gtx)
}
