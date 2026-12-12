package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

const sidebarProject = "/home/me/try/repo"

// sidebarModel is a model on project "p" at sidebarProject holding stored, the
// last session active, backed by a fake settings backend.
func sidebarModel(t *testing.T, stored []backend.Session) (*model, *sidebarBackend) {
	t.Helper()
	f, c := newSidebarBackend(t)
	m := newModel(c, func() {})
	m.projects = []backend.Project{{ID: "p", Path: sidebarProject, Sessions: stored}}
	m.activeProject, m.active = "p", stored[len(stored)-1].ID
	return m, f
}

func reportStatus(m *model, id, state string) {
	send(m, api.SessionStatusEvent.Name, statusEvent{ID: id, State: state})
}

func blockKeys(v sidebarView) []string {
	var keys []string
	for _, b := range v.blocks {
		keys = append(keys, b.key)
	}
	return keys
}

func TestSidebarBlocksTitleEachKind(t *testing.T) {
	m, _ := sidebarModel(t, ss("s1"))
	if v := m.sidebarBlocks(sidebarFilter{}); len(v.blocks) != 1 || v.blocks[0].key != rootBlockKey {
		t.Fatalf("lone block: %+v", v)
	}
	stored := pin(filed(ss("s1", "w1@/x/worktrees/p/feat/a", "w2@/x/worktrees/p/feat/a"), "Apps", "w1"), "s1")
	stored = with(stored, "w1", func(s *backend.Session) { s.Color = "teal" })
	m, _ = sidebarModel(t, stored)
	v := m.sidebarBlocks(sidebarFilter{})
	if keys := blockKeys(v); !slices.Equal(keys, []string{pinnedBlockKey, rootBlockKey, folderKey("Apps")}) {
		t.Fatalf("blocks = %v, want the pinned block, the sessions filed nowhere, then the folder", keys)
	}
	if v.blocks[0].title != "Pinned" || v.blocks[2].title != "Apps" {
		t.Fatalf("titles = %q, %q", v.blocks[0].title, v.blocks[2].title)
	}
	folder := v.blocks[2]
	if folder.color != "teal" || len(folder.checkouts) != 1 || folder.checkouts[0] != (launchCheckout{path: "/x/worktrees/p/feat/a", label: "feat/a"}) {
		t.Fatalf("folder block = %+v", folder)
	}
	if !slices.Equal(v.folders, []string{"Apps"}) {
		t.Fatalf("folders = %v", v.folders)
	}
}

func TestAFoldersCardsHangFromNoCheckout(t *testing.T) {
	m, _ := sidebarModel(t, filed(ss("s1"), "Apps", "s1"))
	v := m.sidebarBlocks(sidebarFilter{})
	if len(v.blocks) != 1 || v.blocks[0].title != "Apps" {
		t.Fatalf("lone folder: %+v", v)
	}
	rows := blockRows(v.blocks[0], v.blocks[0].sessions)
	if len(rows) != 1 || rows[0].kind != rowCard || rows[0].sv.ID != "s1" || rows[0].depth != 0 {
		t.Fatalf("lone folder rows = %+v", rows)
	}
}

func TestABlocksSessionsKeepTheirOrderWhateverTheirStatus(t *testing.T) {
	m, _ := sidebarModel(t, ss("idle", "done", "busy", "wait"))
	reportStatus(m, "done", "done")
	reportStatus(m, "busy", "busy")
	reportStatus(m, "wait", "waiting")
	var ids []string
	for _, sv := range m.sidebarBlocks(sidebarFilter{}).blocks[0].sessions {
		ids = append(ids, sv.ID)
	}
	if want := []string{"idle", "done", "busy", "wait"}; !slices.Equal(ids, want) {
		t.Fatalf("order %v, want %v: the stored order, status moves nothing", ids, want)
	}
}

func TestSidebarBlocksFilterKeepsTheActiveCardAndSaysWhy(t *testing.T) {
	m, _ := sidebarModel(t, ss("Relay a", "Docs", "Shell"))
	reportStatus(m, "Docs", "busy")
	v := m.sidebarBlocks(sidebarFilter{query: "webgl"})
	if v.matched || v.notice != "No sessions match “webgl”. The active session stays." {
		t.Fatalf("no-match view: %+v", v)
	}
	if len(v.blocks) != 1 || len(v.blocks[0].sessions) != 1 || v.blocks[0].sessions[0].ID != "Shell" {
		t.Fatalf("kept %+v", v.blocks)
	}
	v = m.sidebarBlocks(sidebarFilter{phases: picked(phaseRunning)})
	if v.blocks[0].sessions[0].ID != "Docs" || v.counts[phaseRunning] != 1 || v.counts[phaseIdle] != 2 || v.notice != "" {
		t.Fatalf("running view: %+v", v)
	}
}

func TestFoldIsReadStoredAndMarked(t *testing.T) {
	ctx := context.Background()
	m, f := sidebarModel(t, filed(ss("s1", "w1@/wt/a"), "Apps", "w1"))
	f.settings["lich.sidebar.collapsed."+folderKey("Apps")+"@p"] = "true"
	if err := m.loadFolds(ctx); err != nil {
		t.Fatal(err)
	}
	reportStatus(m, "w1", "waiting")
	v := m.sidebarBlocks(sidebarFilter{})
	if b := v.blocks[1]; !b.collapsed || b.mark != markWait {
		t.Fatalf("folded block = %+v", b)
	}
	if b := v.blocks[0]; b.collapsed || b.mark != markNone {
		t.Fatalf("open block = %+v", b)
	}
	if err := m.toggleFold(ctx, rootBlockKey); err != nil {
		t.Fatal(err)
	}
	if f.get("lich.sidebar.collapsed."+rootBlockKey+"@p") != "true" || !m.sidebarBlocks(sidebarFilter{}).blocks[0].collapsed {
		t.Fatal("toggle did not fold and store the root block")
	}
}

// Up to 0.93 the main checkout had a header that folded it. The list that took
// its key has none, so a fold stored back then would hide it for good.
func TestAFoldStoredByAnOlderVersionDoesNotHideTheSessionsFiledNowhere(t *testing.T) {
	m, f := sidebarModel(t, ss("s1", "s2"))
	f.settings["lich.sidebar.collapsed."+rootBlockKey+"@p"] = "true"
	if err := m.loadFolds(context.Background()); err != nil {
		t.Fatal(err)
	}
	b := m.sidebarBlocks(sidebarFilter{}).blocks[0]
	if rows := foldedRows(b, blockRows(b, b.sessions)); len(rows) != 2 {
		t.Fatalf("%d rows drawn, want both sessions", len(rows))
	}
}

func TestCommitDragOrderStoresTheWholeList(t *testing.T) {
	m, f := sidebarModel(t, pin(filed(ss("p1", "r1", "a1"), "Apps", "a1"), "p1"))
	if err := m.commitDragOrder(context.Background(), []string{folderKey("Apps"), rootBlockKey}); err != nil {
		t.Fatal(err)
	}
	p, _ := m.project()
	if idList(p.Sessions) != "p1,a1,r1" || !slices.Equal(f.calls, []string{`store.ReorderSessions({"projectId":"p","ids":["p1","a1","r1"]})`}) {
		t.Fatalf("order %s, calls %v", idList(p.Sessions), f.calls)
	}
}

func TestCommitBlockOrderDropsAStaleOrderSilently(t *testing.T) {
	m, f := sidebarModel(t, filed(ss("r1", "f1", "r2", "f2"), "Apps", "f1", "f2"))
	ctx := context.Background()
	if err := m.commitBlockOrder(ctx, folderKey("Apps"), []string{"f2", "f1"}); err != nil {
		t.Fatal(err)
	}
	// f2 closed mid-drag: the order names the block short, so nothing is sent.
	if err := m.commitBlockOrder(ctx, folderKey("Apps"), []string{"f1"}); err != nil {
		t.Fatal(err)
	}
	p, _ := m.project()
	if idList(p.Sessions) != "r1,f2,r2,f1" || len(f.calls) != 1 {
		t.Fatalf("order %s, calls %v", idList(p.Sessions), f.calls)
	}
}

func TestFileSessionsChangesTheModelThenTheStore(t *testing.T) {
	m, f := sidebarModel(t, ss("s1", "s2"))
	if err := m.fileSessions(context.Background(), []string{"s1", "ghost"}, "Apps"); err != nil {
		t.Fatal(err)
	}
	p, _ := m.project()
	want := []string{`store.SetSessionFolder({"sessionId":"s1","folder":"Apps"})`, `store.SetSessionFolder({"sessionId":"ghost","folder":"Apps"})`}
	if folderList(p.Sessions) != "Apps," || !slices.Equal(f.calls, want) {
		t.Fatalf("folders %s, calls %v", folderList(p.Sessions), f.calls)
	}
}

func TestRenameFolderMovesTheFoldAndUngroupDropsIt(t *testing.T) {
	ctx := context.Background()
	m, f := sidebarModel(t, filed(ss("s1", "s2"), "Apps", "s1"))
	_ = m.toggleFold(ctx, folderKey("Apps"))
	if err := m.renameFolder(ctx, "Apps", "Ops"); err != nil {
		t.Fatal(err)
	}
	v := m.sidebarBlocks(sidebarFilter{})
	if !slices.Equal(blockKeys(v), []string{rootBlockKey, folderKey("Ops")}) || !v.blocks[1].collapsed {
		t.Fatalf("after rename: %v %+v", blockKeys(v), v.blocks[1])
	}
	if f.get("lich.sidebar.collapsed.__folder__:Ops@p") != "true" || f.get("lich.sidebar.collapsed.__folder__:Apps@p") != "" {
		t.Fatalf("stored folds %v", f.settings)
	}
	if err := m.ungroupFolder(ctx, "Ops"); err != nil {
		t.Fatal(err)
	}
	want := []string{`store.RenameFolder({"projectId":"p","from":"Apps","to":"Ops"})`, `store.RenameFolder({"projectId":"p","from":"Ops","to":""})`}
	if got := m.sidebarBlocks(sidebarFilter{}); !slices.Equal(blockKeys(got), []string{rootBlockKey}) || !slices.Equal(f.calls, want) {
		t.Fatalf("after ungroup: %v, calls %v", blockKeys(got), f.calls)
	}
	if f.get("lich.sidebar.collapsed.__folder__:Ops@p") != "" {
		t.Fatal("ungroup kept the fold")
	}
}

func TestBlockViewsCarryTheCardsLiveState(t *testing.T) {
	m, _ := sidebarModel(t, ss("s1"))
	reportStatus(m, "s1", "busy")
	sv := m.sidebarBlocks(sidebarFilter{}).blocks[0].sessions[0]
	if sv.status != statusBusy || !sv.aged || sv.path != sidebarProject || sv.age > time.Minute {
		t.Fatalf("card view = %+v", sv)
	}
}

// A child sits in her mother's folder without being filed there, so filing
// the mother, or an agent opening a child under her, took the folder's color
// off and left the child without it.
func TestAChildWearsTheColorOfItsMothersFolder(t *testing.T) {
	m, _ := sidebarModel(t, []backend.Session{
		{ID: "a", Folder: "Apps", Color: "teal"}, {ID: "mother", Folder: "Apps", Color: "teal"},
		{ID: "child", OriginSessionID: "mother"}, {ID: "own", OriginSessionID: "mother", Color: "red"},
	})
	b := m.sidebarBlocks(sidebarFilter{}).blocks[0]
	if b.color != "teal" {
		t.Fatalf("the folder wears %q, want teal", b.color)
	}
	for _, sv := range b.sessions {
		if want := map[string]string{"own": "red"}[sv.ID]; want == "" && sv.Color != "teal" || want != "" && sv.Color != want {
			t.Errorf("%s wears %q", sv.ID, sv.Color)
		}
	}
}

// A folder leads with the look of the bot that opened its sessions, wherever
// the bot itself is filed; one mixing openers shows the bot that opened most
// of them, the first drawn on a tie, and one no bot opened shows none.
func TestAFolderOfABotsSessionsWearsItsLook(t *testing.T) {
	opened := func(by string) func(*backend.Session) {
		return func(s *backend.Session) { s.OriginSessionID = by }
	}
	sessions := ss("bot", "other", "w1", "w2", "w3", "x1", "x2", "u1")
	for id, by := range map[string]string{"w1": "bot", "w2": "bot", "w3": "other", "x1": "bot", "x2": "other"} {
		sessions = with(sessions, id, opened(by))
	}
	sessions = filed(sessions, "Reviews", "w1", "w2", "w3")
	sessions = filed(sessions, "Tie", "x1", "x2")
	sessions = filed(sessions, "Mine", "u1")
	m, _ := sidebarModel(t, sessions)
	m.bots.set("", []api.Bot{{SessionID: "bot", Role: "Review", Look: "ladino"}, {SessionID: "other", Role: "Fix", Look: "kiko"}})
	got := map[string]string{}
	for _, b := range m.sidebarBlocks(sidebarFilter{}).blocks {
		if b.kind == blockFolder {
			got[b.title] = b.look
		}
	}
	want := map[string]string{"Reviews": "ladino", "Tie": "ladino", "Mine": ""}
	if !maps.Equal(got, want) {
		t.Fatalf("folders %v, want %v", got, want)
	}
}

// A tie goes to the bot whose session is drawn first, not to the one that
// reaches the top count first, and a bot moved to a new session by a runtime
// change keeps the folders its former session opened.
func TestAFolderBotTieAndMovedBot(t *testing.T) {
	cases := []struct {
		name    string
		origins []string
		want    string
		seat    bool // "S", a routine seat of bot a, is open, and may be an origin
		oldChat bool // "old", the chat bot "new" left, is open in the folder
	}{
		{"tie goes to the first drawn", []string{"a", "b", "b", "a"}, "look-a", false, false},
		{"most wins", []string{"a", "b", "b"}, "look-b", false, false},
		{"former session still owns", []string{"old", "old"}, "look-new", false, false},
		{"one worker among user sessions", []string{"a", "", "", "", ""}, "", false, false},
		{"a tie with user sessions is no win", []string{"a", "a", "", ""}, "", false, false},
		{"more than the user sessions wins", []string{"a", "a", "a", "", ""}, "look-a", false, false},
		{"a subagent card a worker opened is the bot's", []string{"a", "w0", "w0"}, "look-a", false, false},
		{"workers a routine seat opened are the bot's", []string{"S", "S"}, "look-a", true, false},
		{"a worker closed mid-chain breaks it", []string{"a", "gone", "gone"}, "", false, false},
		{"the chat a bot left is nobody's vote", []string{"old"}, "look-new", false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var sessions []backend.Session
			ids := []string{}
			for i, o := range c.origins {
				id := fmt.Sprintf("w%d", i)
				sessions = append(sessions, backend.Session{ID: id, Label: id, OriginSessionID: o})
				ids = append(ids, id)
			}
			extra := ss("a", "b", "new")
			if c.seat {
				extra = append(extra, backend.Session{ID: "S", Label: "S", OriginSessionID: "a"})
			}
			if c.oldChat {
				extra = append(extra, backend.Session{ID: "old", Label: "old"})
				ids = append(ids, "old")
			}
			sessions = filed(append(extra, sessions...), "F", ids...)
			m, _ := sidebarModel(t, sessions)
			a := api.Bot{SessionID: "a", Look: "look-a"}
			if c.seat {
				a.Routines = []api.Routine{{Seat: "S"}}
			}
			m.bots.set("", []api.Bot{
				a, {SessionID: "b", Look: "look-b"},
				{SessionID: "new", Look: "look-new", Former: "old"},
			})
			if got := folderLooks(m.sidebarBlocks(sidebarFilter{})); !slices.Equal(got, []string{c.want}) {
				t.Fatalf("looks %q, want %q", got, c.want)
			}
		})
	}
}

// folderLooks is the look of every folder block drawn.
func folderLooks(v sidebarView) []string {
	var out []string
	for _, b := range v.blocks {
		if b.kind == blockFolder {
			out = append(out, b.look)
		}
	}
	return out
}

// A search or a phase filter narrows the rows, never the folder's owner: the
// face reads every member.
func TestAFolderFaceIgnoresTheFilter(t *testing.T) {
	cases := []struct {
		name    string
		workers int
		want    string
	}{
		{"two workers against three users", 2, ""},
		{"three workers against two users", 3, "ladino"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var sessions []backend.Session
			var ids []string
			for i := range c.workers {
				id := fmt.Sprintf("w%d", i+1)
				sessions = append(sessions, backend.Session{ID: id, Label: id, OriginSessionID: "bot"})
				ids = append(ids, id)
			}
			for i := range 5 - c.workers {
				id := fmt.Sprintf("u%d", i+1)
				sessions = append(sessions, backend.Session{ID: id, Label: id})
				ids = append(ids, id)
			}
			m, _ := sidebarModel(t, filed(append(ss("bot"), sessions...), "F", ids...))
			m.bots.set("", []api.Bot{{SessionID: "bot", Look: "ladino"}})
			for _, q := range []string{"", "w1", "u1"} {
				if got := folderLooks(m.sidebarBlocks(sidebarFilter{query: q})); !slices.Equal(got, []string{c.want}) {
					t.Errorf("query %q: looks %q, want %q", q, got, c.want)
				}
			}
		})
	}
}
