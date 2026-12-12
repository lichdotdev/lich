package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/text"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/ui"
)

// worktreesBackend answers the page's reads and removes what it is told to.
type worktreesBackend struct {
	mu      sync.Mutex
	list    []api.WorktreeFacts
	refuse  bool
	nested  string
	removed []string
	asked   []api.CleanUpWorktreeOptions
	purged  []string
	prFails bool
	// sizing holds a size's answer until it is closed, nil for at once.
	sizing chan struct{}
}

func (b *worktreesBackend) answer(method string, args []json.RawMessage) (any, int) {
	if method == "project.WorktreeSize" && b.sizing != nil {
		<-b.sizing
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	switch method {
	case "project.Worktrees":
		return b.list, http.StatusOK
	case "project.WorktreeSize":
		return 2_100_000_000, http.StatusOK
	case "project.MergedPullRequests":
		if b.prFails {
			return failing("gh is not installed")
		}
		return map[string]backend.PullRequest{"merged": {Number: 1274, State: "MERGED"}}, http.StatusOK
	case "project.NestedWorktree":
		return b.nested, http.StatusOK
	case "project.RemoveWorktree", "project.CleanUpWorktree":
		if b.refuse {
			return failing("fatal: cannot remove a locked working tree")
		}
		var opts api.CleanUpWorktreeOptions
		_ = json.Unmarshal(args[0], &opts)
		b.asked = append(b.asked, opts)
		b.removed = append(b.removed, opts.WorktreePath)
		b.list = slices.DeleteFunc(slices.Clone(b.list), func(wt api.WorktreeFacts) bool { return wt.Path == opts.WorktreePath })
	case "store.PurgeWorktreeSessions":
		var opts api.WorktreeSessionsOptions
		_ = json.Unmarshal(args[0], &opts)
		b.purged = append(b.purged, opts.Path)
	}
	return nil, http.StatusOK
}

func (b *worktreesBackend) gone() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.removed)
}

func pageWorktrees() []api.WorktreeFacts {
	return []api.WorktreeFacts{
		{Path: "/wt/open", Branch: "open", Head: "a", Base: "origin/main"},
		{Path: "/wt/clean", Branch: "clean", Head: "b", Base: "origin/main", ClosedSessions: 3},
		{Path: "/wt/dirty", Branch: "dirty", Head: "c", Base: "origin/main", Changes: 4},
		{Path: "/wt/merged", Head: "merged", Base: "origin/main", Ahead: 2, ClosedSessions: 2},
		{Path: "/wt/loose", Head: "d", Base: "origin/main", Ahead: 1},
		{Path: "/wt/unread", Branch: "unread", Head: "e", Base: "origin/main", Error: "git could not read this worktree"},
		{Path: "/elsewhere/adopted", Branch: "adopted", Head: "f", Base: "origin/main", Adopted: true},
	}
}

// worktreesWindow is a window on Version Control in project pg, with a
// session open in /wt/open.
func worktreesWindow(t *testing.T, b *worktreesBackend) (*window, *frameRig) {
	t.Helper()
	client := (&rpcStub{answer: b.answer}).client(t)
	r := newFrameRig(rigWindow, nil)
	u := &window{ctx: t.Context(), client: client, model: newModel(client, r.invalidate), terms: &terminals{}}
	u.model.projects = []backend.Project{{ID: "pg", Path: "/repo", Sessions: []backend.Session{{ID: "s", Path: "/wt/open"}}}}
	s := newSettingsScreen(t.Context(), client, &u.root, r.invalidate)
	s.worktrees = worktreesSettings{store: newWorktreesStore(t.Context(), client, func(string) string { return "" }, r.invalidate), inUse: u.model.checkoutInUse, ask: u.closeWorktree.askPicked, fail: func(text string) { t.Error(text) }}
	s.open, s.section, s.scope = true, sectionVersionControl, "pg"
	s.vcs.pathOf = u.model.projectPath
	s.vcs.gitLab = func(string) bool { return false }
	u.settings = s
	u.pulls = newPullsScreen(newPullsStore(t.Context(), client, newForgeStore(client, func() {}), func() {}), &u.root)
	r.draw = func(gtx C, th *ui.Theme) {
		u.root.Layout(gtx, func(gtx C) D {
			u.layoutCloseWorktreeConfirm(gtx, th)
			s.layout(gtx, th, []settingsProject{{id: "pg", name: "repo", path: "/repo"}})
			return D{Size: gtx.Constraints.Max}
		})
		s.worktrees.store.follow(s.worktreeProjects())
	}
	return u, r
}

func TestWorktreeStateKeepsWhatARemovalWouldLose(t *testing.T) {
	merged := backend.PullRequest{Number: 7}
	none := backend.PullRequest{}
	ahead := api.WorktreeFacts{Ahead: 2, Base: "origin/main", Branch: "b"}
	loose := ahead
	loose.Branch = ""
	cases := []struct {
		name     string
		facts    api.WorktreeFacts
		inUse    bool
		merged   backend.PullRequest
		forge    string
		want     string
		pickable bool
	}{
		{"in use", api.WorktreeFacts{}, true, merged, "", "Session open", false},
		{"dirty, its base unknown", api.WorktreeFacts{Changes: 1, Error: "x"}, false, merged, "", "1 uncommitted", false},
		{"unread", api.WorktreeFacts{Error: "x"}, false, merged, "", "Could not check", false},
		{"holds another", api.WorktreeFacts{Contains: "/wt/a/.claude/worktrees/inner"}, false, merged, "", "Contains worktree inner", false},
		{"merged", ahead, false, merged, "", "Merged in #7", true},
		{"merged on GitLab", ahead, false, merged, api.ForgeGitLab, "Merged in !7", true},
		{"merged, on no branch", loose, false, merged, "", "Merged in #7", true},
		{"ahead, no pull request known", ahead, false, none, "", "2 commits outside main", true},
		{"ahead, on no branch", loose, false, none, "", "2 commits outside main", false},
		{"nothing", api.WorktreeFacts{Base: "origin/main"}, false, none, "", "Nothing outside main", true},
		{"nothing, not lich's", api.WorktreeFacts{Base: "origin/main", Adopted: true}, false, none, "", "Nothing outside main", false},
	}
	for _, c := range cases {
		if got, pickable := worktreeState(c.facts, c.inUse, c.merged, c.forge); got != c.want || pickable != c.pickable {
			t.Errorf("%s = %q %v, want %q %v", c.name, got, pickable, c.want, c.pickable)
		}
	}
}

func TestWorktreesListRemovesOnlyWhatWasPickedAndConfirmed(t *testing.T) {
	b := &worktreesBackend{list: pageWorktrees()}
	u, r := worktreesWindow(t, b)
	r.waitFor(t, "Merged in #1274")
	// Every size, so none lands between a click's frame and the next.
	waitFor(t, "the sizes", func() bool { return len(u.settings.worktrees.store.of("/repo").sizes) == len(b.list) })
	r.waitFor(t, "2.1 GB")
	for _, want := range []string{"Session open", "Nothing outside main", "4 uncommitted", "1 commit outside main", "Could not check"} {
		if !r.shows(want) {
			t.Errorf("the list does not say %q: %s", want, r.drawn())
		}
	}
	for _, p := range u.settings.worktrees.picks {
		if p.Value {
			t.Fatal("a worktree starts picked")
		}
	}
	for _, name := range []string{"open", "dirty", "loose", "unread", "adopted"} {
		r.pressLabel(t, name)
	}
	if !r.shows("Remove") {
		t.Fatal("a worktree that stays was picked")
	}
	r.clickLabel(t, "clean")
	r.clickLabel(t, "merged")
	r.clickLabel(t, "Remove 2")
	r.waitFor(t, "Remove 2 worktrees?")
	want := "Their branches are kept. Ignored files, such as .env and build output, are deleted. 5 closed sessions leave the history."
	if _, got, _ := u.closeWorktree.copy(); got != want {
		t.Errorf("warning = %q, want %q", got, want)
	}
	if got := b.gone(); len(got) != 0 {
		t.Fatalf("removed %v before the yes", got)
	}
	u.closeWorktree.confirm.Click()
	r.frames(1)
	waitFor(t, "both removed", func() bool { return len(b.gone()) == 2 })
	if got := b.gone(); !slices.Equal(got, []string{"/wt/clean", "/wt/merged"}) {
		t.Errorf("removed %v", got)
	}
}

// What else may have changed is the backend's to read again
// (TestCleanUpRefusesWhatARemovalWouldLose).
func TestAWorktreeInUseSinceTheQuestionIsKept(t *testing.T) {
	asked := pageWorktrees()[1]
	yes := []worktreeRemoval{{project: settingsProject{id: "pg", path: "/repo"}, facts: asked}}
	for name, now := range map[string]func(u *window){
		"a session opened": func(u *window) { u.model.projects[0].Sessions[0].Path = asked.Path },
		"a shell moved in": func(u *window) { u.model.cwd["s"] = sessionCwd{ID: "s", Cwd: asked.Path + "/src"} },
		"opened as project": func(u *window) {
			u.model.projects = append(u.model.projects, backend.Project{ID: "o", Path: asked.Path})
		},
		"a folder of it opened as project": func(u *window) {
			u.model.projects = append(u.model.projects, backend.Project{ID: "o", Path: asked.Path + "/web"})
		},
		"a session opened in a folder of it": func(u *window) { u.model.projects[0].Sessions[0].Path = asked.Path + "/web" },
	} {
		t.Run(name, func(t *testing.T) {
			b := &worktreesBackend{}
			u, _ := worktreesWindow(t, b)
			now(u)
			u.takeWorktrees(yes)
			if len(b.asked) != 0 || len(b.purged) != 0 {
				t.Errorf("asked to remove %v, purged %v", b.asked, b.purged)
			}
		})
	}
	b := &worktreesBackend{list: []api.WorktreeFacts{asked}, refuse: true}
	u, _ := worktreesWindow(t, b)
	u.takeWorktrees(yes)
	if len(b.purged) != 0 {
		t.Errorf("purged %v of a worktree the backend kept", b.purged)
	}
	b.refuse = false
	u.takeWorktrees(yes)
	want := api.CleanUpWorktreeOptions{ProjectPath: "/repo", WorktreePath: asked.Path, Head: asked.Head}
	if !slices.Equal(b.asked, []api.CleanUpWorktreeOptions{want}) || !slices.Equal(b.purged, []string{asked.Path}) {
		t.Errorf("asked to remove %+v, purged %v, want %+v", b.asked, b.purged, want)
	}
}

// A removal git refuses leaves the worktree, so its sessions stay in the
// history too.
func TestARefusedRemovalKeepsTheHistory(t *testing.T) {
	b := &worktreesBackend{refuse: true}
	u, _ := worktreesWindow(t, b)
	if err := u.takeCheckout(backend.Project{ID: "pg", Path: "/repo"}, "/wt/clean", false, false); err == nil {
		t.Fatal("the refusal was not answered")
	}
	if len(b.purged) != 0 {
		t.Errorf("purged %v of a worktree still there", b.purged)
	}
	b.refuse = false
	if err := u.takeCheckout(backend.Project{ID: "pg", Path: "/repo"}, "/wt/clean", false, false); err != nil || !slices.Equal(b.purged, []string{"/wt/clean"}) {
		t.Errorf("err %v, purged %v", err, b.purged)
	}
}

// The refusal comes before the sessions in the worktree are closed for nothing.
func TestAWorktreeHoldingAnotherKeepsItsSessionsOpen(t *testing.T) {
	b := &worktreesBackend{nested: "/wt/open/.claude/worktrees/inner"}
	u, _ := worktreesWindow(t, b)
	err := u.takeCheckout(backend.Project{ID: "pg", Path: "/repo"}, "/wt/open", true, true)
	if err == nil || !strings.Contains(err.Error(), "inner") {
		t.Errorf("err = %v, want the worktree inside named", err)
	}
	if ids, _, _ := u.model.sessionsAt("pg", "/wt/open"); len(ids) != 1 || len(b.asked) != 0 {
		t.Errorf("sessions left %v, asked to remove %v", ids, b.asked)
	}
}

func TestThePickedCopySaysOnlyWhatIsTrue(t *testing.T) {
	_, got, _ := pickedCopy([]worktreeRemoval{{facts: api.WorktreeFacts{}}})
	if want := "Ignored files, such as .env and build output, are deleted."; got != want {
		t.Errorf("warning = %q, want %q", got, want)
	}
}

func TestWorktreesStoreReadsAgainOnTheEventAndStopsWhenThePageLeaves(t *testing.T) {
	b := &worktreesBackend{list: pageWorktrees(), prFails: true, sizing: make(chan struct{})}
	stub := &rpcStub{answer: b.answer}
	client := stub.client(t)
	s := newWorktreesStore(context.Background(), client, func(string) string { return "" }, func() {})
	page := []settingsProject{{id: "pg", path: "/repo"}}
	s.follow(page)
	waitFor(t, "the list, its sizes still being read", func() bool { return s.of("/repo").loaded && stub.calls("project.WorktreeSize") == 1 })
	if seen := s.of("/repo"); len(seen.merged) != 0 || len(seen.sizes) != 0 {
		t.Errorf("a failed lookup said %v, sizes %v", seen.merged, seen.sizes)
	}
	s.follow(nil)
	close(b.sizing)
	time.Sleep(50 * time.Millisecond)
	if got := stub.calls("project.WorktreeSize"); got != 1 || len(s.of("/repo").sizes) != 0 {
		t.Errorf("%d sizes asked for and %v kept after the page left", got, s.of("/repo").sizes)
	}
	s.changed("/repo")
	s.follow(nil)
	if got := stub.calls("project.Worktrees"); got != 1 {
		t.Errorf("reads off screen = %d", got)
	}
	s.follow(page)
	waitFor(t, "every size", func() bool { return len(s.of("/repo").sizes) == len(b.list) })
	b.mu.Lock()
	b.list = b.list[1:]
	b.mu.Unlock()
	s.changed("/repo")
	s.follow(page)
	waitFor(t, "the list the event owes", func() bool { return len(s.of("/repo").list) == 6 })
}

func TestSizeLabel(t *testing.T) {
	for n, want := range map[int64]string{0: "<1 MB", 980_400_000: "980 MB", 1_240_000_000: "1.2 GB"} {
		if got := sizeLabel(n); got != want {
			t.Errorf("sizeLabel(%d) = %q, want %q", n, got, want)
		}
	}
	if strings.Contains(sizeLabel(999_999), "0 MB") {
		t.Error("a small worktree reads as empty")
	}
}

// TestWorktreesShots writes the list with two picked and the question about
// them, in the window's own fonts, where LICH_SHOT_DIR names a folder.
func TestWorktreesShots(t *testing.T) {
	if os.Getenv("LICH_SHOT_DIR") == "" {
		t.Skip("LICH_SHOT_DIR is not set")
	}
	sans, err := fonts.Faces()
	if err != nil {
		t.Fatal(err)
	}
	list := pageWorktrees()
	for i, name := range []string{"lsp-hover", "usage-ledger", "queue-messages", "browser-notes", "old-spike", "calm-dune", "by-hand"} {
		list[i].Path = "/home/ana/.local/share/lich/worktrees/4f1c/" + name
	}
	u, r := worktreesWindow(t, &worktreesBackend{list: list})
	u.model.projects[0].Sessions[0].Path = list[0].Path
	r.now, r.ground = time.Now(), r.theme.Canvas
	r.theme.Shaper, r.theme.Sans = text.NewShaper(text.WithCollection(sans)), fonts.Sans
	r.waitFor(t, "Merged in #1274")
	for _, i := range []int{1, 3} {
		u.settings.worktrees.picks[list[i].Path].Value = true
	}
	r.frames(maxSettleFrames)
	writeShot(t, r, "worktrees.png")
	u.settings.askWorktrees()
	r.waitFor(t, "Remove 2 worktrees?")
	r.frames(maxSettleFrames)
	writeShot(t, r, "worktrees-removing.png")
}
