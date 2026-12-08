package main

import (
	"slices"
	"testing"

	"github.com/lichdotdev/lich/native/backend"
)

func idsOf(sessions []backend.Session) []string {
	var ids []string
	for _, s := range sessions {
		ids = append(ids, s.ID)
	}
	return ids
}

func TestSplitBotsTakesEachBotWithItsTree(t *testing.T) {
	sessions := []backend.Session{
		{ID: "fix"},
		{ID: "atlas", Folder: "Team"},
		{ID: "child", OriginSessionID: "atlas"},
		{ID: "filed", OriginSessionID: "atlas", Folder: "Release"},
		{ID: "forge", Pinned: true},
		{ID: "bump", Folder: "Release"},
	}
	isBot := func(id string) bool { return id == "atlas" || id == "forge" }
	bots, rest := splitBots(sessions, isBot)
	if got, want := idsOf(bots), []string{"atlas", "child", "forge"}; !slices.Equal(got, want) {
		t.Errorf("bots = %v, want %v: a bot leaves its folder and pin, its unfiled child goes with it", got, want)
	}
	if got, want := idsOf(rest), []string{"fix", "filed", "bump"}; !slices.Equal(got, want) {
		t.Errorf("rest = %v, want %v: a child filed on its own stays in its folder", got, want)
	}
}

func TestSplitBotsWithoutBotsKeepsEverySession(t *testing.T) {
	sessions := []backend.Session{{ID: "a"}, {ID: "b", Folder: "F"}}
	bots, rest := splitBots(sessions, func(string) bool { return false })
	if bots != nil || !slices.Equal(idsOf(rest), []string{"a", "b"}) {
		t.Errorf("bots = %v, rest = %v", idsOf(bots), idsOf(rest))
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
	bots := blockView{key: botsBlockKey, kind: blockBots}
	if takesCard(bots, sessionView{ID: "a", Folder: "Release"}) {
		t.Error("the bots' section took a carried session: no drop files a session as a bot")
	}
}

func TestSessionCountCountsRootsOfEveryBlock(t *testing.T) {
	pinned := &blockView{sessions: []sessionView{{ID: "p"}}}
	movable := []blockView{{sessions: []sessionView{
		{ID: "a"},
		{ID: "a1", OriginSessionID: "a"},
	}}, {sessions: []sessionView{{ID: "b"}}}}
	if got := sessionCount(pinned, movable); got != 3 {
		t.Errorf("sessionCount = %d, want 3", got)
	}
	if got := sessionCount(nil, nil); got != 0 {
		t.Errorf("sessionCount of nothing = %d, want 0", got)
	}
}

func TestBotsBlockRowsHaveNoCheckoutLabel(t *testing.T) {
	sessions := []sessionView{
		treeSession("atlas", "", "/repo"),
		treeSession("forge", "", "/repo/wt/banner"),
		treeSession("scout", "", "/repo"),
	}
	rows := blockRows(blockView{kind: blockBots}, sessions)
	if got, want := rowShape(rows), []string{"0:atlas", "0:forge", "0:scout."}; !slices.Equal(got, want) {
		t.Fatalf("rows = %v, want %v: the bots keep their stored order, no checkout brings two together", got, want)
	}
	for _, r := range rows {
		if r.kind == rowCheckout || r.branchSaid {
			t.Errorf("row %q: a bot's branch is said on its own row, never by a label over it", r.key)
		}
	}
	loose := blockRows(blockView{kind: blockLoose}, sessions)
	if !slices.ContainsFunc(loose, func(r sessionRow) bool { return r.kind == rowCheckout }) {
		t.Error("the loose sessions lost their checkout label: only the bots' section drops it")
	}
}
