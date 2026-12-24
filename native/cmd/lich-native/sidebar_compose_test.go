package main

import (
	"context"
	"slices"
	"testing"

	"github.com/lichdotdev/lich/native/ui"
)

var twoProviders = []launchProvider{{id: "claude", name: "Claude Code"}, {id: "codex", name: "Codex"}}

func pickedLaunch(t *testing.T, entries []ui.MenuEntry, act *sidebarAction, path ...string) launchRequest {
	t.Helper()
	for _, label := range path[:len(path)-1] {
		entries = entry(t, entries, label).Sub
	}
	entry(t, entries, path[len(path)-1]).OnClick()
	return act.launch
}

func TestBlockLaunchOpensInTheBlocksCheckoutOrAsksAFoldersWhere(t *testing.T) {
	var act sidebarAction
	if blockLaunch(blockView{kind: blockPinned}, twoProviders, &act) != nil {
		t.Error("the pinned block offers a +")
	}
	checkout := blockLaunch(blockView{kind: blockLoose, path: "/wt/a"}, twoProviders, &act)
	if want := []string{"Claude Code", "Codex", "", "Terminal"}; !slices.Equal(labels(checkout), want) {
		t.Fatalf("checkout + %v, want %v", labels(checkout), want)
	}
	if got := pickedLaunch(t, checkout, &act, "Terminal"); got != (launchRequest{kind: "shell", dir: "/wt/a"}) {
		t.Errorf("Terminal launched %+v", got)
	}

	one := blockView{kind: blockFolder, folder: "Apps", title: "Apps", checkouts: []launchCheckout{{path: "/wt/a", label: "a"}}}
	menu := blockLaunch(one, twoProviders, &act)
	if want := []string{"New session in Apps, on a", "Claude Code", "Codex", "", "Terminal"}; !slices.Equal(labels(menu), want) {
		t.Fatalf("one-checkout folder + %v, want %v", labels(menu), want)
	}
	if got := pickedLaunch(t, menu, &act, "Codex"); got != (launchRequest{kind: "codex", dir: "/wt/a", folder: "Apps"}) {
		t.Errorf("Codex launched %+v", got)
	}

	two := one
	two.checkouts = append(two.checkouts, launchCheckout{path: "", label: "repo"})
	menu = blockLaunch(two, twoProviders, &act)
	if want := []string{"New session in Apps", "a", "repo"}; !slices.Equal(labels(menu), want) {
		t.Fatalf("two-checkout folder + %v, want %v", labels(menu), want)
	}
	if got := pickedLaunch(t, menu, &act, "repo", "Claude Code"); got != (launchRequest{kind: "claude", folder: "Apps"}) {
		t.Errorf("repo › Claude Code launched %+v", got)
	}
}

func TestBlockOptionsByKindAndFilter(t *testing.T) {
	var act sidebarAction
	renamed, asked := false, []string(nil)
	hooks := blockMenuHooks{rename: func() { renamed = true }, newFolder: func(ids []string) { asked = ids }}
	folder := blockView{kind: blockFolder, folder: "Apps", color: "teal", sessions: views("f1", "f2")}
	checkout := blockView{kind: blockLoose, sessions: views("r1", "r2")}

	if blockOptions(blockView{kind: blockPinned}, nil, false, &act, hooks) != nil {
		t.Error("the pinned block has a … menu")
	}
	menu := blockOptions(folder, []string{"Apps"}, false, &act, hooks)
	if want := []string{"Rename folder", "Ungroup", "Color", "", "Close all sessions"}; !slices.Equal(labels(menu), want) {
		t.Fatalf("folder … %v, want %v", labels(menu), want)
	}
	entry(t, menu, "Rename folder").OnClick()
	entry(t, menu, "Ungroup").OnClick()
	entry(t, entry(t, menu, "Color").Sub, "Red").OnClick()
	if !renamed || act.folder != (folderRename{from: "Apps"}) || act.paint.color != "red" || !slices.Equal(act.paint.ids, []string{"f1", "f2"}) {
		t.Fatalf("after the clicks: renamed %v, act %+v", renamed, act.sidebarWrites)
	}
	entry(t, menu, "Close all sessions").OnClick()
	if !slices.Equal(act.closeAll, []string{"f1", "f2"}) {
		t.Errorf("the folder's Close all sessions closed %v", act.closeAll)
	}
	if !entry(t, entry(t, menu, "Color").Sub, "Teal").Checked {
		t.Error("the folder's shared color is not checked")
	}
	if want := []string{"Rename folder", "Ungroup"}; !slices.Equal(labels(blockOptions(folder, nil, true, &act, hooks)), want) {
		t.Error("a filtered folder still recolors the cards it did not draw")
	}

	sub := entry(t, blockOptions(checkout, []string{"Apps", "Docs"}, false, &act, hooks), "Move group to folder").Sub
	if want := []string{"Apps", "Docs", "", "New folder…"}; !slices.Equal(labels(sub), want) {
		t.Fatalf("Move group to folder %v, want %v", labels(sub), want)
	}
	entry(t, sub, "Docs").OnClick()
	entry(t, sub, "New folder…").OnClick()
	if act.file.folder != "Docs" || !slices.Equal(act.file.ids, []string{"r1", "r2"}) || !slices.Equal(asked, []string{"r1", "r2"}) {
		t.Errorf("filed %+v, asked a name for %v", act.file, asked)
	}
	entry(t, blockOptions(checkout, nil, false, &act, hooks), "Close all sessions").OnClick()
	if !slices.Equal(act.closeAll, []string{"r1", "r2"}) {
		t.Errorf("Close all sessions closed %v", act.closeAll)
	}
	if blockOptions(checkout, []string{"Apps"}, true, &act, hooks) != nil {
		t.Error("a filtered checkout block files the cards it did not draw")
	}
}

func TestTakesCard(t *testing.T) {
	card := func(folder, path string) sessionView {
		return sessionView{ID: "c", Folder: folder, Path: path}
	}
	apps := blockView{kind: blockFolder, folder: "Apps"}
	root := blockView{kind: blockLoose}
	wt := blockView{kind: blockLoose, path: "/wt/a"}
	cases := []struct {
		name   string
		target blockView
		card   sessionView
		want   bool
	}{
		{"folder takes an unfiled card", apps, card("", ""), true},
		{"folder takes another folder's card", apps, card("Docs", "/wt/a"), true},
		{"folder refuses its own card", apps, card("Apps", ""), false},
		{"checkout takes its own card out of a folder", wt, card("Apps", "/wt/a"), true},
		{"root takes its own card out of a folder", root, card("Apps", ""), true},
		{"checkout refuses another checkout's card", root, card("Apps", "/wt/a"), false},
		{"checkout refuses an unfiled card", wt, card("", "/wt/a"), false},
		{"pinned takes nothing", blockView{kind: blockPinned}, card("Apps", ""), false},
	}
	for _, c := range cases {
		if got := takesCard(c.target, c.card); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestArrayMove(t *testing.T) {
	ids := []string{"a", "b", "c", "d"}
	if got := arrayMove(ids, "a", "c"); !slices.Equal(got, []string{"b", "c", "a", "d"}) {
		t.Errorf("down: %v", got)
	}
	if got := arrayMove(ids, "d", "b"); !slices.Equal(got, []string{"a", "d", "b", "c"}) {
		t.Errorf("up: %v", got)
	}
	if got := arrayMove(ids, "x", "b"); !slices.Equal(got, ids) {
		t.Errorf("unknown id: %v", got)
	}
	if !slices.Equal(ids, []string{"a", "b", "c", "d"}) {
		t.Error("arrayMove changed its input")
	}
}

func TestFolderNamingCommitAndMergeNote(t *testing.T) {
	if _, ok, _ := folderCommit("   ", nil); ok {
		t.Error("a blank name commits")
	}
	if name, ok, known := folderCommit(" Apps ", []string{"Apps"}); name != "Apps" || !ok || !known {
		t.Errorf("existing name: %q %v %v", name, ok, known)
	}
	if !mergesInto("Apps", "Docs", []string{"Apps", "Docs"}) || mergesInto("Apps", "Apps", []string{"Apps"}) || mergesInto("Apps", "New", []string{"Apps"}) {
		t.Error("mergesInto names the wrong renames")
	}
	if folderDescription(1) == folderDescription(2) {
		t.Error("one session and two read the same")
	}
}

func TestFilterToggleAndEscape(t *testing.T) {
	h := sidebarHeader{phases: map[sessionPhase]bool{}}
	h.toggle()
	h.query.SetText("api")
	h.phases[phaseWaiting] = true
	if f := h.filter(); f.query != "api" || !f.narrows() {
		t.Fatalf("open filter = %+v", f)
	}
	// Escape restores New and clears both the query and the selected states.
	h.escape()
	if h.open || h.query.Text() != "" || len(h.phases) != 0 || h.filter().narrows() {
		t.Fatal("Escape did not close and clear search")
	}
	h.toggle()
	h.escape()
	if h.open {
		t.Fatal("Escape did not close an empty field")
	}
	h.toggle()
	h.query.SetText("x")
	h.toggle()
	if h.filter().narrows() || h.query.Text() != "" {
		t.Error("closing the filter kept a query hiding cards")
	}
}

func TestTakeCardKeepsTheFramesWrites(t *testing.T) {
	act := sidebarAction{fold: "k", saveOpen: true}
	act.takeCard(sidebarAction{activate: "s1", pin: "s1", pinTo: true, launch: launchRequest{kind: "shell", dir: "/wt/feature", folder: "Apps"}, file: fileRequest{ids: []string{"s1"}, folder: "Apps"}})
	act.takeCard(sidebarAction{})
	if act.activate != "s1" || act.pin != "s1" || !act.pinTo || act.fold != "k" || !act.saveOpen || act.file.folder != "Apps" || act.launch != (launchRequest{kind: "shell", dir: "/wt/feature", folder: "Apps"}) {
		t.Errorf("act = %+v", act)
	}
}

func TestTakeCardKeepsAContinueIn(t *testing.T) {
	var act sidebarAction
	act.takeCard(sidebarAction{continueIn: continueRequest{id: "s1", slug: "work"}})
	act.takeCard(sidebarAction{})
	if act.continueIn != (continueRequest{id: "s1", slug: "work"}) {
		t.Errorf("continueIn = %+v, want the card's request", act.continueIn)
	}
}

func TestWriteSidebarStoresFoldsFilesAndLayout(t *testing.T) {
	stored := filed(ss("r1", "f1", "w1@/x/worktrees/p/feat"), "Apps", "f1")
	m, f := sidebarModel(t, stored)
	ctx := context.Background()
	feat := folderKey("Apps")
	w := sidebarWrites{fold: feat, file: fileRequest{ids: []string{"r1"}, folder: "Apps"}, saveWidth: true, saveOpen: true}
	if err := writeSidebar(ctx, m, w, sidebarLayout{widthRem: 20, open: false}); err != nil {
		t.Fatal(err)
	}
	if f.get(sidebarCollapsedKey+feat+"@p") != "true" {
		t.Error("the fold was not stored under the project")
	}
	if f.get(sidebarWidthKey+"@") != "20" || f.get(sidebarOpenKey+"@") != "false" {
		t.Errorf("layout stored as width %q open %q", f.get(sidebarWidthKey+"@"), f.get(sidebarOpenKey+"@"))
	}
	if want := []string{`store.SetSessionFolder({"sessionId":"r1","folder":"Apps"})`}; !slices.Equal(f.calls, want) {
		t.Errorf("calls %v, want %v", f.calls, want)
	}
	if v := m.sidebarBlocks(sidebarFilter{}); !slices.Equal(blockKeys(v), []string{rootBlockKey, feat}) || !blockFolded(v, feat) {
		t.Errorf("blocks after the writes: %v, feat folded %v", blockKeys(v), blockFolded(v, feat))
	}

	f.calls = nil
	if err := writeSidebar(ctx, m, sidebarWrites{paint: paintRequest{ids: []string{"r1", "f1"}, color: "red"}}, sidebarLayout{}); err != nil {
		t.Fatal(err)
	}
	if want := []string{`store.SetSessionColor({"sessionId":"r1","color":"red"})`, `store.SetSessionColor({"sessionId":"f1","color":"red"})`}; !slices.Equal(f.calls, want) {
		t.Errorf("paint calls %v, want %v", f.calls, want)
	}
	if v := m.sidebarBlocks(sidebarFilter{}); v.blocks[1].color != "red" {
		t.Errorf("folder color %q after the paint", v.blocks[1].color)
	}
}

func blockFolded(v sidebarView, key string) bool {
	for _, b := range v.blocks {
		if b.key == key {
			return b.collapsed
		}
	}
	return false
}

func TestNewMenuSessionOpensTheDefaultOrListsTheProviders(t *testing.T) {
	var act sidebarAction
	s := &sidebar{launchProviders: twoProviders, defaultKind: "codex"}
	menu := s.newEntries(&act)
	if want := []string{"Session", "Terminal", "", "Worktree", "Channel", "Bot"}; !slices.Equal(labels(menu), want) {
		t.Fatalf("New %v, want %v", labels(menu), want)
	}
	session := entry(t, menu, "Session")
	if want := []string{"Claude Code", "Codex"}; session.Kind != ui.MenuSubTrigger || !slices.Equal(labels(session.Sub), want) {
		t.Fatalf("Session lists %v, want a submenu of %v", labels(session.Sub), want)
	}
	if got := pickedLaunch(t, menu, &act, "Session"); got != (launchRequest{kind: "codex"}) {
		t.Errorf("a click on Session launched %+v, want the default", got)
	}
	if got := pickedLaunch(t, menu, &act, "Session", "Claude Code"); got != (launchRequest{kind: "claude"}) {
		t.Errorf("Session › Claude Code launched %+v", got)
	}

	s.launchProviders = twoProviders[:1]
	session = entry(t, s.newEntries(&act), "Session")
	if session.Kind != ui.MenuItem || session.Sub != nil {
		t.Fatal("with one provider Session is a plain item")
	}
	session.OnClick()
	if act.launch != (launchRequest{kind: "claude"}) {
		t.Errorf("Session with one provider launched %+v", act.launch)
	}

	s.launchProviders = nil
	if want := []string{"Terminal", "", "Worktree", "Channel", "Bot"}; !slices.Equal(labels(s.newEntries(&act)), want) {
		t.Errorf("New with no provider %v, want %v", labels(s.newEntries(&act)), want)
	}
}

func TestNewSessionHereClickOpensTheDefaultWhereTheBlockHasOnePlace(t *testing.T) {
	cases := []struct {
		name string
		b    blockView
		want launchRequest
		none bool
	}{
		{name: "checkout", b: blockView{kind: blockLoose, path: "/wt/a"}, want: launchRequest{kind: "codex", dir: "/wt/a"}},
		{name: "folder of one", b: blockView{kind: blockFolder, folder: "Apps", checkouts: []launchCheckout{{path: "/wt/a"}}}, want: launchRequest{kind: "codex", dir: "/wt/a", folder: "Apps"}},
		{name: "folder of two", b: blockView{kind: blockFolder, folder: "Apps", checkouts: []launchCheckout{{path: "/wt/a"}, {path: ""}}}, none: true},
	}
	for _, c := range cases {
		var act sidebarAction
		here := entry(t, headerEntries(c.b, blockFrame{act: &act}, twoProviders, "codex", blockMenuHooks{}), "New session here")
		if c.none {
			if here.OnClick != nil {
				t.Errorf("%s: a click opens a session, want its submenu", c.name)
			}
			continue
		}
		here.OnClick()
		if act.launch != c.want {
			t.Errorf("%s: launched %+v, want %+v", c.name, act.launch, c.want)
		}
	}
}
