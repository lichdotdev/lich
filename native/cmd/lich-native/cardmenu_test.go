package main

import (
	"slices"
	"testing"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

func labels(entries []ui.MenuEntry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Label)
	}
	return out
}

func entry(t *testing.T, entries []ui.MenuEntry, label string) ui.MenuEntry {
	t.Helper()
	i := slices.IndexFunc(entries, func(e ui.MenuEntry) bool { return e.Label == label })
	if i < 0 {
		t.Fatalf("no %q in %v", label, labels(entries))
	}
	return entries[i]
}

func TestCardMenu(t *testing.T) {
	var act sidebarAction
	renamed := false
	sv := &sessionView{ID: "s1", Kind: "claude", Color: "teal", shown: "/repo"}
	menu := cardMenu(sv, nil, &act, func() { renamed = true }, func() {})

	if want := []string{"Rename", "Pin", "Color", "Move to folder", "", "Browser", "Open in", "Pull request", "Link pull request…", "Schedule prompt…", "Make it a bot…", "", "Close session"}; !slices.Equal(labels(menu), want) {
		t.Fatalf("menu %v, want %v", labels(menu), want)
	}
	entry(t, menu, "Rename").OnClick()
	entry(t, menu, "Pin").OnClick()
	entry(t, entry(t, menu, "Color").Sub, "Theme").OnClick()
	entry(t, entry(t, menu, "Open in").Sub, "Terminal").OnClick()
	entry(t, menu, "Make it a bot…").OnClick()
	entry(t, menu, "Close session").OnClick()
	if !renamed || act.pin != "s1" || !act.pinTo || act.color != "s1" || act.colorTo != "" || act.terminalAt != "/repo" || act.close != "s1" || act.bot != "s1" {
		t.Fatalf("after the clicks: renamed %v, act %+v", renamed, act)
	}
	if !entry(t, entry(t, menu, "Color").Sub, "Teal").Checked {
		t.Error("the card's own color is not checked")
	}
	if !entry(t, menu, "Pull request").Disabled {
		t.Error("Pull request enabled on a branch without one")
	}
	sv.role = "Scout"
	entry(t, cardMenu(sv, nil, &act, func() {}, func() {}), "Bot")

	sv.Kind, sv.Pinned = "shell", true
	menu = cardMenu(sv, nil, &act, func() {}, func() {})
	if slices.Contains(labels(menu), "Close session") || entry(t, menu, "Unpin").Label != "Unpin" {
		t.Errorf("pinned menu %v: want Unpin and no Close session", labels(menu))
	}
	if slices.Contains(labels(entry(t, menu, "Open in").Sub), "Terminal") {
		t.Error("a shell session offers a terminal at its own directory")
	}
}

func TestCardMenuFilesIntoAnotherFolderOrOutOfItsOwn(t *testing.T) {
	var act sidebarAction
	asked := false
	sv := &sessionView{ID: "s1", Folder: "Apps"}
	sub := entry(t, cardMenu(sv, []string{"Docs"}, &act, func() {}, func() { asked = true }), "Move to folder").Sub
	if want := []string{"Docs", "Take out of Apps", "", "New folder…"}; !slices.Equal(labels(sub), want) {
		t.Fatalf("submenu %v, want %v", labels(sub), want)
	}
	entry(t, sub, "Docs").OnClick()
	if !slices.Equal(act.file.ids, []string{"s1"}) || act.file.folder != "Docs" {
		t.Errorf("Docs filed %+v", act.file)
	}
	entry(t, sub, "Take out of Apps").OnClick()
	if !slices.Equal(act.file.ids, []string{"s1"}) || act.file.folder != "" {
		t.Errorf("Take out filed %+v", act.file)
	}
	entry(t, sub, "New folder…").OnClick()
	if !asked {
		t.Error("New folder… did not ask for a name")
	}

	sv.Folder = ""
	sub = entry(t, cardMenu(sv, nil, &act, func() {}, func() {}), "Move to folder").Sub
	if want := []string{"New folder…"}; !slices.Equal(labels(sub), want) {
		t.Errorf("unfiled card with no folders: %v, want %v", labels(sub), want)
	}
}

func TestCardMenuForkEntry(t *testing.T) {
	var act sidebarAction
	sv := &sessionView{ID: "s1", Kind: "claude", ProviderSessionID: "conv-1"}
	fork := entry(t, cardMenu(sv, nil, &act, func() {}, func() {}), "Fork")
	if fork.Kind != ui.MenuSubTrigger || !slices.Equal(labels(fork.Sub), []string{"Here", "Worktree…"}) {
		t.Fatalf("fork entry %+v, want a submenu of Here and Worktree…", labels(fork.Sub))
	}
	entry(t, fork.Sub, "Here").OnClick()
	entry(t, fork.Sub, "Worktree…").OnClick()
	if act.forkHere != "s1" || act.forkWorktree != "s1" {
		t.Fatalf("act %+v, want both forks asked for s1", act)
	}

	sv.Kind = "crush"
	dead := entry(t, cardMenu(sv, nil, &act, func() {}, func() {}), "Fork")
	if !dead.Disabled || dead.Sub != nil || dead.Shortcut == "" {
		t.Errorf("crush fork entry %+v, want it disabled, saying why, with no submenu", dead)
	}

	for _, s := range []backend.Session{
		{ID: "s1", Kind: "claude"},                             // no conversation to branch yet
		{ID: "s1", Kind: "shell", ProviderSessionID: "conv-1"}, // nothing a shell could fork
	} {
		sv.Session = s
		if slices.Contains(labels(cardMenu(sv, nil, &act, func() {}, func() {})), "Fork") {
			t.Errorf("%s session with conversation %q offers Fork", s.Kind, s.ProviderSessionID)
		}
	}
}

// A shell that cd'd into another repository has that repository's pull request
// on its card; its number means nothing on the Pulls screen, which lists the
// project's, so the click opens it in the browser.
func TestTheCardsPullRequestOpensWhereItBelongs(t *testing.T) {
	pr := &backend.PullRequest{Number: 7, URL: "https://github.com/o/r/pull/7"}
	cases := []struct {
		name, shown string
		number      int
		url         string
	}{
		{"in its checkout", "/wt/feat", 7, ""},
		{"in a folder of its checkout", "/wt/feat/internal", 7, ""},
		{"in another repository", "/src/other", 0, pr.URL},
		{"in a sibling with the same prefix", "/wt/feat-2", 0, pr.URL},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sv := &sessionView{ID: "s1", path: "/wt/feat", shown: c.shown, pr: pr}
			var act sidebarAction
			pullRequestItem(sv, &act).OnClick()
			if act.activate != "s1" || act.openPR != c.number || act.openPRURL != c.url {
				t.Fatalf("click asked activate %q, Pulls #%d, browser %q; want s1, #%d, %q", act.activate, act.openPR, act.openPRURL, c.number, c.url)
			}
		})
	}
}

func TestCardMenuTakesASessionOutOfItsSplit(t *testing.T) {
	var act sidebarAction
	sv := &sessionView{ID: "s1", Kind: "claude", split: "layout-1"}
	entry(t, cardMenu(sv, nil, &act, nil, func() {}), "Take out of the layout").OnClick()
	if act.unsplit != "s1" {
		t.Fatalf("act %+v, want s1 taken out", act)
	}
	sv.split = ""
	if slices.Contains(labels(cardMenu(sv, nil, &act, nil, func() {})), "Take out of the layout") {
		t.Fatal("a session in no split is offered a way out of one")
	}
}

func TestACardInALayoutsOwnSidebarIsFiledNowhere(t *testing.T) {
	var act sidebarAction
	sv := &sessionView{ID: "s1", Kind: "claude", split: "layout-1", guest: true}
	if got := labels(cardMenu(sv, []string{"Work"}, &act, nil, func() {})); slices.Contains(got, "Move to folder") {
		t.Fatalf("menu %v offers a folder of a project the list does not show", got)
	}
}

func TestCardMenuClosesChildren(t *testing.T) {
	var act sidebarAction
	sv := &sessionView{ID: "m", Kind: "claude"}
	sv.place.descendants = []string{"c1", "c2"}
	menu := cardMenu(sv, nil, &act, func() {}, func() {})
	if got := labels(menu)[len(menu)-3:]; !slices.Equal(got, []string{"", "Close child sessions", "Close session"}) {
		t.Fatalf("menu ends %v", got)
	}
	entry(t, menu, "Close child sessions").OnClick()
	if !slices.Equal(act.closeAll, []string{"c1", "c2"}) || act.close != "" {
		t.Errorf("Close child sessions: closeAll %v, close %q", act.closeAll, act.close)
	}
	sv.Pinned = true
	if got := labels(cardMenu(sv, nil, &act, func() {}, func() {})); !slices.Contains(got, "Close child sessions") {
		t.Errorf("a pinned mother cannot close her children: %v", got)
	}
	sv.place.descendants = nil
	if got := labels(cardMenu(sv, nil, &act, func() {}, func() {})); slices.Contains(got, "Close child sessions") {
		t.Errorf("a session with no children offers to close them: %v", got)
	}
}

func TestDescendantsOf(t *testing.T) {
	sessions := []sessionView{
		{ID: "m"}, {ID: "c1", OriginSessionID: "m"}, {ID: "g1", OriginSessionID: "c1"},
		{ID: "c2", OriginSessionID: "m"}, {ID: "other"}, {ID: "self", OriginSessionID: "self"},
	}
	if got := descendantsOf(sessions, "m"); !slices.Equal(got, []string{"c1", "g1", "c2"}) {
		t.Errorf("descendants of m %v", got)
	}
	if got := descendantsOf(sessions, "self"); got != nil {
		t.Errorf("a session of its own origin is its own child: %v", got)
	}
	loop := []sessionView{{ID: "a", OriginSessionID: "b"}, {ID: "b", OriginSessionID: "a"}}
	if got := descendantsOf(loop, "a"); !slices.Equal(got, []string{"b"}) {
		t.Errorf("an origin loop gives %v", got)
	}
}
