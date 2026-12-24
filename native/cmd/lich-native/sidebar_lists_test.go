package main

import (
	"maps"
	"slices"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

func openedBy(sessions []backend.Session, id, by string) []backend.Session {
	return with(sessions, id, func(s *backend.Session) { s.OriginSessionID = by })
}

// listIDs is each block of a list as the sessions it holds.
func listIDs(v sidebarView) map[string][]string {
	out := map[string][]string{}
	for _, b := range v.blocks {
		out[b.key] = blockIDs(b)
	}
	return out
}

// A session a bot opened, at any depth, stands under it in Bots and nowhere in
// Sessions: filed in a folder, under a bot a plain session made, or past an
// opener that closed (GitBot).
func TestABotsSessionsStandUnderItInBotsAlone(t *testing.T) {
	sessions := ss("plain", "bot", "child", "grand", "orphan", "other")
	sessions = openedBy(sessions, "bot", "plain")
	sessions = openedBy(sessions, "child", "bot")
	sessions = openedBy(sessions, "grand", "child")
	sessions = with(sessions, "orphan", func(s *backend.Session) { s.OriginSessionID, s.GitBot = "gone", "bot" })
	sessions = filed(sessions, "F", "child", "other")
	m, _ := sidebarModel(t, sessions)
	m.bots.set("", []api.Bot{{SessionID: "bot", Role: "Fix"}})

	m.active = "bot"
	want := []string{"bot", "child", "grand", "orphan"}
	if got := listIDs(m.sidebarBlocks(sidebarFilter{})); len(got) != 1 || !slices.Equal(got[botBlockPrefix+"bot"], want) {
		t.Fatalf("Bots = %v, want %v under the bot", got, want)
	}
	m.active = "plain"
	got := m.sidebarBlocks(sidebarFilter{})
	if got.bots {
		t.Fatal("a plain session on the stage left Bots up")
	}
	var ids []string
	for _, b := range got.blocks {
		ids = append(ids, blockIDs(b)...)
	}
	if !slices.Equal(ids, []string{"plain", "other"}) {
		t.Fatalf("Sessions = %v, want plain and other", ids)
	}
}

// Bots is one list, the latest active first, channels among the bots, and it
// does not move while it is held: what is new waits at the foot until then.
func TestTheBotsListOrdersByActivityAndHolds(t *testing.T) {
	m, _ := sidebarModel(t, ss("old", "new"))
	m.bots.set("", []api.Bot{
		{SessionID: "old", Label: "old", Role: "r", ProjectID: "p", LastAt: 1},
		{SessionID: "new", Label: "new", Role: "r", ProjectID: "p", LastAt: 3},
	})
	m.channels.set("", []api.Channel{{ID: "c", ProjectID: "p", Name: "launch", LastAt: 2}})
	want := []string{botBlockPrefix + "new", channelRowPrefix + "c", botBlockPrefix + "old"}
	if got := m.sidebarBlocks(sidebarFilter{}).order; !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	moved := []string{"d", "c", "a"}
	if got := heldOrder([]string{"a", "b", "c"}, moved); !slices.Equal(got, []string{"a", "c", "d"}) {
		t.Errorf("held = %v, want the order as it was and the new one at the foot", got)
	}
}

// The rail's Bots puts that list's row on the stage, and Sessions goes back to
// the session that was there; a list with nothing leaves the stage empty.
func TestTheRailSwitchesListAndStage(t *testing.T) {
	m, _ := sidebarModel(t, ss("a", "b"))
	m.active = "a"
	if m.botsListShown() {
		t.Fatal("a session on the stage shows Bots")
	}
	if channel, session := m.switchList(true); channel != "" || session != "" || !m.botsEmptyShown() {
		t.Fatalf("an empty Bots gave %q, %q, empty %v", channel, session, m.botsEmptyShown())
	}
	m.channels.set("", []api.Channel{{ID: "c", ProjectID: "p", Name: "launch"}})
	if _, session := m.switchList(false); session != "a" {
		t.Fatalf("back to Sessions picked %q, want a", session)
	}
	m.active = "a"
	if channel, _ := m.switchList(true); channel != "c" {
		t.Fatalf("Bots picked %q, want the channel", channel)
	}
}

func TestChannelsShownUnderAFilter(t *testing.T) {
	channels := []channelView{{ID: "1", Name: "launch"}, {ID: "2", Name: "triage"}}
	names := func(cs []channelView) []string {
		var out []string
		for _, c := range cs {
			out = append(out, c.Name)
		}
		return out
	}
	cases := []struct {
		name   string
		filter sidebarFilter
		want   []string
	}{
		{"no filter", sidebarFilter{}, []string{"launch", "triage"}},
		{"query by name, any case", sidebarFilter{query: " LAUN "}, []string{"launch"}},
		{"query matching none", sidebarFilter{query: "deploy"}, nil},
		{"a phase hides every channel", sidebarFilter{phases: map[sessionPhase]bool{phaseWaiting: true}}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := names(channelsShown(slices.Clone(channels), c.filter)); !slices.Equal(got, c.want) {
				t.Errorf("channelsShown = %v, want %v", got, c.want)
			}
		})
	}
}

func TestBotsBlockTakesNoCarriedCard(t *testing.T) {
	bots := blockView{key: botBlockPrefix + "bot", kind: blockBots}
	if takesCard(bots, sessionView{ID: "a", Folder: "Release"}) {
		t.Error("a bot's block took a carried session: no drop files a session under a bot")
	}
}

// The chat a bot left on a runtime change stays a plain session, and what it
// opened is still the bot's.
func TestTheChatABotLeftIsNotTheBots(t *testing.T) {
	m, _ := sidebarModel(t, openedBy(ss("new", "old", "worker"), "worker", "old"))
	m.bots.set("", []api.Bot{{SessionID: "new", Role: "r", Former: "old"}})
	m.mu.Lock()
	defer m.mu.Unlock()
	want := map[string]string{"new": "new", "worker": "new"}
	if got := m.botOwners(m.projects[0].Sessions); !maps.Equal(got, want) {
		t.Errorf("owners = %v, want %v", got, want)
	}
}
