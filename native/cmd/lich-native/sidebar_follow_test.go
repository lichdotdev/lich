package main

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// cardIn is session id's card in the list bots picks, false for one without.
func cardIn(m *model, id string, bots bool) (sessionView, bool) {
	for _, b := range m.sidebarBlocksOf(sidebarFilter{}, bots).blocks {
		for _, sv := range b.sessions {
			if sv.ID == id {
				return sv, true
			}
		}
	}
	return sessionView{}, false
}

// Every fact a card shows reaches a sidebar already derived once.
func TestASidebarAlreadyDerivedFollowsEveryChange(t *testing.T) {
	for name, c := range map[string]struct {
		change func(m *model)
		shows  func(m *model, sv sessionView) bool
	}{
		"status":     {func(m *model) { reportStatus(m, "a", statusBusy) }, func(_ *model, sv sessionView) bool { return sv.status == statusBusy }},
		"waiting":    {func(m *model) { reportStatus(m, "a", statusWaiting) }, func(_ *model, sv sessionView) bool { return sv.status == statusWaiting }},
		"unread":     {func(m *model) { reportStatus(m, "a", statusDone) }, func(_ *model, sv sessionView) bool { return sv.unread }},
		"name":       {func(m *model) { m.rename("a", "New name") }, func(_ *model, sv sessionView) bool { return sv.Label == "New name" }},
		"background": {func(m *model) { m.mu.Lock(); m.background["a"] = true; m.mu.Unlock() }, func(_ *model, sv sessionView) bool { return sv.background }},
		"pull request": {
			func(m *model) {
				m.setSessionPRs("", []backend.SessionPullRequest{{Session: "a", URL: "u", Linked: true, PR: &backend.PullRequest{URL: "u"}}})
			},
			func(_ *model, sv sessionView) bool { return sv.pr != nil && sv.pr.URL == "u" }},
		"browser": {func(m *model) { openPageOf(m, "a") }, func(_ *model, sv sessionView) bool { return sv.browser }},
		"channel": {
			func(m *model) { m.channels.set("", []api.Channel{{ID: "c", ProjectID: "p", Name: "launch"}}) },
			func(m *model, _ sessionView) bool {
				return len(m.sidebarBlocksOf(sidebarFilter{}, true).channels) == 1
			}},
	} {
		m, _ := sidebarModel(t, ss("a", "b"))
		if sv, ok := cardIn(m, "a", false); !ok || c.shows(m, sv) {
			t.Fatalf("%s: shown before it changed, card %v", name, ok)
		}
		c.change(m)
		if sv, ok := cardIn(m, "a", false); !ok || !c.shows(m, sv) {
			t.Errorf("%s: the card %v does not show the change: %+v", name, ok, sv)
		}
	}
}

// Whose bot a session works for is kept between frames: everything it is read
// from moves the session to the other list at once.
func TestASessionChangesListsWithWhatMakesItABots(t *testing.T) {
	edit := func(change func(s *backend.Session)) func(m *model) {
		return func(m *model) {
			m.mu.Lock()
			defer m.mu.Unlock()
			change(&m.projects[0].Sessions[0])
		}
	}
	bot := oneBot("bot")
	for name, c := range map[string]struct {
		change func(m *model)
		undo   func(m *model)
	}{
		"opened by the bot": {edit(func(s *backend.Session) { s.OriginSessionID = "bot" }), edit(func(s *backend.Session) { s.OriginSessionID = "" })},
		"kept its bot":      {edit(func(s *backend.Session) { s.GitBot = "bot" }), edit(func(s *backend.Session) { s.GitBot = "" })},
		"became a bot":      {func(m *model) { m.bots.set("", append(oneBot("a"), bot...)) }, func(m *model) { m.bots.set("", bot) }},
	} {
		m, _ := sidebarModel(t, ss("a", "bot"))
		m.bots.set("", bot)
		for step, move := range []func(m *model){func(*model) {}, c.change, c.undo} {
			move(m)
			_, inSessions := cardIn(m, "a", false)
			_, inBots := cardIn(m, "a", true)
			if want := step == 1; inBots != want || inSessions == want {
				t.Errorf("%s, step %d: in Bots %v, in Sessions %v", name, step, inBots, inSessions)
			}
		}
	}
}

func TestAWorkerFollowsItsSeatAndItsBotsMove(t *testing.T) {
	m, _ := sidebarModel(t, with(ss("w", "seat", "bot", "next"), "w", func(s *backend.Session) { s.OriginSessionID = "seat" }))
	owner := func() string {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.botOwners(m.projects[0].Sessions)["w"]
	}
	expect := func(when, want string) {
		t.Helper()
		if got := owner(); got != want {
			t.Errorf("%s: the worker is %q's, want %q", when, got, want)
		}
	}
	m.bots.set("", oneBot("bot"))
	expect("a plain opener", "")
	m.channels.set("", []api.Channel{{ID: "c", ProjectID: "p", Members: []api.ChannelMember{{SessionID: "bot", Seat: "seat"}}}})
	expect("the opener became a channel seat", "bot")
	m.channels.set("", nil)
	expect("the channel is gone", "")
	routine := oneBot("bot")
	routine[0].Routines = []api.Routine{{ID: "r", Seat: "seat"}}
	m.bots.set("", routine)
	expect("the opener became a routine's session", "bot")
	moved := oneBot("next")
	moved[0].Former = "seat"
	m.bots.set("", moved)
	expect("the opener is the chat a bot left", "next")
	m.closeSession("next")
	expect("the bot closed", "")
}

// The chord reaches the card it would reach with both lists walked.
func TestNextWaitingIsTheSameCardWithAListNobodyWaitsInLeftOut(t *testing.T) {
	for _, active := range []string{"s0", "s7", "s14", "b0", "b7", "b3w0", "seat1"} {
		for _, channel := range []string{"", "c0"} {
			for _, waiting := range [][]string{nil, {"s0"}, {"s4"}, {"s4", "s9"}, {"b2"}, {"b3w0", "b0"}, {"s4", "b2"}, {"s0", "s14", "b7w1"}, {"seat1"}, {"seat1", "s4"}} {
				m := crowdedModel(t, active)
				reportStatus(m, "s7", statusBusy)
				for _, id := range waiting {
					reportStatus(m, id, statusWaiting)
				}
				if channel != "" {
					m.openChannel(channel)
				}
				u := &window{model: m, sidebar: newSidebar(&ui.Root{})}
				all := append(u.hotkeyCards(), viewCards(m.otherList(sidebarFilter{}))...)
				want := nextShownCard(all, u.activeSessionID(), 1, m.isWaiting)
				if got := u.waitingTarget(); got != want {
					t.Errorf("on %s, channel %q, waiting %v: the chord goes to %q, want %q", active, channel, waiting, got, want)
				}
			}
		}
	}
}

func TestNextWaitingFollowsTheWaitAndTheFold(t *testing.T) {
	m, _ := sidebarModel(t, filed(ss("a", "b"), "Apps", "a"))
	u := &window{model: m, sidebar: newSidebar(&ui.Root{})}
	expect := func(when string, want bool) {
		t.Helper()
		if got := u.hasWaiting(); got != want {
			t.Errorf("%s: a session waits %v, want %v", when, got, want)
		}
	}
	expect("at rest", false)
	reportStatus(m, "a", statusWaiting)
	expect("a waits", true)
	if err := m.toggleFold(t.Context(), folderKey("Apps")); err != nil {
		t.Fatal(err)
	}
	expect("its folder is closed", false)
	if err := m.toggleFold(t.Context(), folderKey("Apps")); err != nil {
		t.Fatal(err)
	}
	expect("its folder is open again", true)
	reportStatus(m, "a", statusBusy)
	expect("it was answered", false)
}

// Events land while frames are drawn; what the last one left is what shows.
func TestTheListsHoldWhileTheModelChanges(t *testing.T) {
	m := crowdedModel(t, "s0")
	u := &window{model: m, sidebar: newSidebar(&ui.Root{})}
	const rounds = 60
	var wg sync.WaitGroup
	for _, change := range []func(i int){
		func(i int) { reportStatus(m, "s4", []string{statusBusy, statusWaiting}[i%2]) },
		func(i int) { m.rename("s3", fmt.Sprintf("name %d", i)) },
		func(i int) { m.bots.set("", oneBot([]string{"b0", "s3"}[i%2])) },
		func(i int) {
			m.channels.set("", []api.Channel{{ID: "c", ProjectID: "p", Members: []api.ChannelMember{{SessionID: "s3", Seat: fmt.Sprintf("seat%d", i%2)}}}})
		},
	} {
		wg.Go(func() {
			for i := range rounds {
				change(i)
			}
		})
	}
	wg.Go(func() {
		for range rounds {
			for _, b := range m.sidebarBlocks(sidebarFilter{}).blocks {
				blockRows(b, b.sessions)
			}
			u.hasWaiting()
			m.listMarks(nil)
		}
	})
	wg.Wait()
	sv, ok := cardIn(m, "s3", true)
	if !ok || sv.Label != fmt.Sprintf("name %d", rounds-1) {
		t.Errorf("the last bot has card %v named %q", ok, sv.Label)
	}
	if s4, _ := cardIn(m, "s4", false); s4.status != statusWaiting {
		t.Errorf("s4 is %q, want the last status", s4.status)
	}
	if got := m.sidebarBlocksOf(sidebarFilter{}, true).channels; len(got) != 1 || !slices.ContainsFunc(got[0].Members, func(c api.ChannelMember) bool { return c.Seat == "seat1" }) {
		t.Errorf("channels %+v, want the last one", got)
	}
}

// The menu reads the logins as it opens, so one made since the card was drawn
// is offered.
func TestAnOpenedMenuOffersTheLoginsOfTheMoment(t *testing.T) {
	b := newBotsRig(t)
	b.m.mu.Lock()
	b.m.projects[0].Sessions = append(b.m.projects[0].Sessions, backend.Session{ID: "plain", Label: "plain", Kind: claudeKind})
	b.m.active = "plain"
	b.m.mu.Unlock()
	b.settle(t)
	offered := i18n.T("sidebar.sidebarProfile.continueIn")
	b.rightClick(f32.Pt(100, 58))
	b.settle(t)
	if rename := i18n.T("sidebar.sessionCard.rename"); !b.shows(rename) || b.shows(offered) {
		t.Fatalf("no menu, or one offering a login nobody made:\n%s", b.drawn())
	}
	b.press(key.NameEscape)
	b.settle(t)
	b.m.profiles.mu.Lock()
	b.m.profiles.list = []backend.Profile{{Slug: personalProfile, Name: "Personal", LoggedIn: true}, {Slug: "work", Name: "Work", LoggedIn: true}}
	b.m.profiles.mu.Unlock()
	b.rightClick(f32.Pt(100, 58))
	b.settle(t)
	if !b.shows(offered) {
		t.Errorf("the menu leaves the new login out:\n%s", b.drawn())
	}
}
