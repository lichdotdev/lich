package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// loggedInBy reports whether b was sent call for the profile slug.
func loggedInBy(b *profileBackend, call, slug string) bool {
	return slices.ContainsFunc(b.log(), func(c string) bool {
		return strings.HasPrefix(c, call) && strings.Contains(c, `"`+slug+`"`)
	})
}

// TestAProjectsProfileOffersTheLoginItLacks: a project's Profile row on a
// profile with no login offers Log in, which logs that profile in; on one that
// is logged in it offers none.
func TestAProjectsProfileOffersTheLoginItLacks(t *testing.T) {
	s, r := settingsFrames(t, sectionProviders)
	b := &profileBackend{}
	c := b.client(t)
	s.providers.claude.bind(newProfileBook(claudeProfileProvider, c, r.invalidate, newPlanQuota(quotaReader(c), r.invalidate)), nil)
	if err := s.providers.claude.book.reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	logIn := i18n.T("settings.settingsProfilesView.logIn")
	s.providers.open, s.scope = claudeKind, "pg"
	s.providers.book.setProjectProfile("pg", claudeProfileKey, personalProfile)
	r.settle(t)
	if r.shows(logIn) {
		t.Fatalf("a project on Personal, logged in, offers Log in:\n%s", r.drawn())
	}
	s.providers.book.setProjectProfile("pg", claudeProfileKey, "work")
	r.settle(t)
	r.clickLabel(t, logIn)
	eventually(t, "the login of Work", func() bool { return loggedInBy(b, "claudeprofile.Login", "work") })
}

// TestALoginNoticeLogsTheSessionsProfileIn: a turn refused for want of a login
// offers Log in under its notice, which opens Settings on the session's
// project and provider and logs in the profile the session runs in, whichever
// provider it is. Another notice offers nothing.
func TestALoginNoticeLogsTheSessionsProfileIn(t *testing.T) {
	cases := []struct {
		kind, call string
		bind       func(s *settingsScreen, c *backend.Client)
	}{
		{claudeKind, "claudeprofile.Login", func(s *settingsScreen, c *backend.Client) {
			s.providers.claude.bind(newProfileBook(claudeProfileProvider, c, func() {}, newPlanQuota(quotaReader(c), func() {})), nil)
		}},
		{codexKind, "codexprofile.Login", func(s *settingsScreen, c *backend.Client) {
			s.providers.codex.bind(newProfileBook(codexProfileProvider, c, func() {}, newPlanQuota(quotaReader(c), func() {})), nil)
		}},
		{ompKind, "ompprofile.LoginCommand", func(s *settingsScreen, c *backend.Client) {
			s.providers.omp.bind(newProfileBook(ompProfileProvider, c, func() {}, newPlanQuota(quotaReader(c), func() {})), nil)
		}},
	}
	logIn := i18n.T("settings.settingsProfilesView.logIn")
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			u, r, _ := chatFrames(t, api.ViewChat)
			b := &profileBackend{}
			c := b.client(t)
			u.settings = newSettingsScreen(t.Context(), c, &u.root, r.invalidate)
			tc.bind(u.settings, c)
			if err := u.settings.providers.profiles(tc.kind).book.reload(t.Context()); err != nil {
				t.Fatal(err)
			}
			u.model.chat.kinds = []string{tc.kind}
			s1 := &u.model.projects[0].Sessions[0]
			s1.Kind, s1.Profile = tc.kind, "work"
			u.model.chat.history("s1", []backend.ChatItem{
				{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "hi"},
				{ID: "notice-1", Kind: api.ItemNotice, Turn: 1, Text: "The model is not supported"},
			})
			r.settle(t)
			if r.shows(logIn) {
				t.Fatalf("a notice that is no login's offers Log in:\n%s", r.drawn())
			}
			u.model.chat.history("s1", []backend.ChatItem{
				{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "hi"},
				{ID: "notice-1", Kind: api.ItemNotice, Turn: 1, Text: "Not logged in · Please run /login", Login: true},
			})
			r.settle(t)
			r.clickLabel(t, logIn)
			eventually(t, "the login of Work", func() bool { return loggedInBy(b, tc.call, "work") })
			if s := u.settings; !s.open || s.scope != "p" || s.section != sectionProviders || s.providers.open != tc.kind {
				t.Errorf("Settings open %v on scope %q, section %q, provider %q", s.open, s.scope, s.section, s.providers.open)
			}
		})
	}
}

// TestATurnRefusedForALoginEndsFailed: the turn a login notice closes ends on
// the failure mark, live and read back with the history once the window
// reopened, which heard no end.
func TestATurnRefusedForALoginEndsFailed(t *testing.T) {
	refused := []backend.ChatItem{
		{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "hi"},
		{ID: "notice-1", Kind: api.ItemNotice, Turn: 1, Text: "Not logged in · Please run /login", Login: true},
	}
	for _, live := range []bool{true, false} {
		u, r, _ := chatFrames(t, api.ViewChat)
		u.settings = newSettingsScreen(t.Context(), u.client, &u.root, r.invalidate)
		u.model.chat.history("s1", refused)
		if live {
			u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
			u.model.chat.turn(api.ChatTurn{SessionID: "s1", StopReason: stopError})
		}
		r.settle(t)
		if !r.shows(i18n.T("chat.done.failed")) || r.shows(i18n.T("chat.done.done")) {
			t.Errorf("live %v: the refused turn does not end failed:\n%s", live, r.drawn())
		}
	}
}
