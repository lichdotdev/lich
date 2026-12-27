package main

import (
	"errors"
	"log"
	"slices"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// A Settings write goes to the scope it was asked in, never to the one on
// screen when it lands: a picker, a question or a slow read outlives the scope
// it was opened in. A scope names its machine, so every write takes the scope
// it was given and finds the lich from it.

// lichOf is the lich scope belongs to, whatever machine the pages show.
func (s *settingsScreen) lichOf(scope string) machineBinding {
	b := machineBinding{client: s.client.For(scope), book: s.providers.book}
	if s.machines != nil {
		b.book, _ = s.machines(backend.ServerOf(scope))
	}
	return b
}

// machineScope is the Global of the machine the pages show.
func (s *settingsScreen) machineScope() string { return serverScope(s.shownServer) }

// gone is why nothing can be written in scope any more: its server left the
// window or is out of reach, or its project was closed. nil while it stands.
func (s *settingsScreen) gone(scope string) error {
	if server := backend.ServerOf(scope); !s.reachable(server) {
		if !slices.ContainsFunc(s.savedServers(), func(srv settingsServer) bool { return srv.id == server }) {
			return backend.ErrServerGone
		}
		return errors.New(i18n.T("servers.notConnected", i18n.Args{"name": s.serverName(server)}))
	}
	if !globalScope(scope) && s.vcs.pathOf != nil && s.vcs.pathOf(scope) == "" {
		return errors.New(i18n.T("settings.settingsScope.projectClosed"))
	}
	return nil
}

// store writes value at key in scope through client, and says so when it
// could not.
func (s *settingsScreen) store(client *backend.Client, key, scope, value string) bool {
	err := s.gone(scope)
	if err == nil {
		err = client.SetSetting(s.ctx, key, scope, value)
	}
	if err != nil {
		s.writeFailed(key, err)
	}
	return err == nil
}

func (s *settingsScreen) writeFailed(what string, err error) {
	log.Printf("settings: save %s: %v", what, err)
	if s.theme != nil {
		s.theme.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("settings.librarySettings.setFailed", failedWith(err))})
	}
}
