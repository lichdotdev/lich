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
	removed []string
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
	case "project.RemoveWorktree":
		if b.refuse {
			return failing("fatal: cannot remove a locked working tree")
		}
		var opts api.RemoveWorktreeOptions
		_ = json.Unmarshal(args[0], &opts)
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
	now := time.Now().Unix()
	return []api.WorktreeFacts{
		{Path: "/wt/open", Branch: "open", Head: "a", Base: "origin/main", UsedAt: now},
		{Path: "/wt/clean", Branch: "clean", Head: "b", Base: "origin/main", UsedAt: now - 1, ClosedSessions: 3},
		{Path: "/wt/dirty", Branch: "dirty", Head: "c", Base: "origin/main", UsedAt: now - 2, Changes: 4},
		{Path: "/wt/merged", Branch: "merged", Head: "merged", Base: "origin/main", UsedAt: now - 3, Ahead: 2, ClosedSessions: 2},
		{Path: "/wt/loose", Head: "d", Base: "origin/main", UsedAt: now - 4, Ahead: 1, Unreached: 1},
		{Path: "/wt/unread", Branch: "unread", Head: "e", Base: "origin/main", UsedAt: now - 5, Error: "git could not read this worktree"},
	}
}

// worktreesWindow is a window on the Worktrees page of project pg, with a
// session open in /wt/open.
func worktreesWindow(t *testing.T, b *worktreesBackend) (*window, *frameRig) {
	t.Helper()
	client := (&rpcStub{answer: b.answer}).client(t)
	r := newFrameRig(rigWindow, nil)
	u := &window{ctx: t.Context(), client: client, model: newModel(client, r.invalidate), terms: &terminals{}}
	u.model.projects = []backend.Project{{ID: "pg", Path: "/repo", Sessions: []backend.Session{{ID: "s", Path: "/wt/open"}}}}
	s := newSettingsScreen(t.Context(), client, &u.root, r.invalidate)
	s.worktrees = worktreesSettings{store: newWorktreesStore(t.Context(), client, r.invalidate), inUse: u.model.checkoutInUse, take: u.takeWorktree, fail: func(text string) { t.Error(text) }}
	s.open, s.section, s.scope = true, sectionWorktrees, "pg"
	u.settings = s
	u.pulls = newPullsScreen(newPullsStore(t.Context(), client, newForgeStore(client, func() {}), func() {}), &u.root)
	r.draw = func(gtx C, th *ui.Theme) {
		u.root.Layout(gtx, func(gtx C) D {
			s.layoutWorktreesDialog(gtx, th)
			u.layoutCloseWorktreeConfirm(gtx, th)
			s.layout(gtx, th, []settingsProject{{id: "pg", name: "repo", path: "/repo"}})
			return D{Size: gtx.Constraints.Max}
		})
		s.worktrees.store.follow(s.worktreeProjects())
	}
	return u, r
}

func TestWorktreeStateNeverCallsAnUnreadOneRemovable(t *testing.T) {
	merged := backend.PullRequest{Number: 7}
	cases := []struct {
		name     string
		facts    api.WorktreeFacts
		inUse    bool
		merged   backend.PullRequest
		want     string
		pickable bool
	}{
		{"in use", api.WorktreeFacts{}, true, merged, "Session open", false},
		{"unread", api.WorktreeFacts{Error: "x"}, false, merged, "Could not check", false},
		{"dirty over merged", api.WorktreeFacts{Changes: 1, Ahead: 2}, false, merged, "1 uncommitted file", true},
		{"merged", api.WorktreeFacts{Ahead: 2}, false, merged, "Merged in #7", true},
		{"ahead, no pull request known", api.WorktreeFacts{Ahead: 2, Base: "origin/main"}, false, backend.PullRequest{}, "2 commits outside main", true},
		{"nothing", api.WorktreeFacts{Base: "main"}, false, backend.PullRequest{}, "Nothing outside main", true},
	}
	for _, c := range cases {
		if got, pickable := worktreeState(c.facts, c.inUse, c.merged); got != c.want || pickable != c.pickable {
			t.Errorf("%s = %q %v, want %q %v", c.name, got, pickable, c.want, c.pickable)
		}
	}
}

func TestWorktreesPageRemovesOnlyWhatWasPickedAndConfirmed(t *testing.T) {
	b := &worktreesBackend{list: pageWorktrees()}
	u, r := worktreesWindow(t, b)
	r.waitFor(t, "Merged in #1274")
	// Every size, so none lands between a click's frame and the next.
	waitFor(t, "the sizes", func() bool { return len(u.settings.worktrees.store.of("/repo").sizes) == len(b.list) })
	r.waitFor(t, "2.1 GB")
	for _, want := range []string{"Session open", "Nothing outside main", "4 uncommitted files", "1 commit outside main", "Could not check"} {
		if !r.shows(want) {
			t.Errorf("the page does not say %q: %s", want, r.drawn())
		}
	}
	for _, p := range u.settings.worktrees.picks {
		if p.Value {
			t.Fatal("a worktree starts picked")
		}
	}
	for _, name := range []string{"open", "unread"} {
		r.pressLabel(t, name)
	}
	if r.shows("Remove 1") || r.shows("Remove 2") {
		t.Fatal("a worktree that stays was picked")
	}
	r.clickLabel(t, "clean")
	r.clickLabel(t, "merged")
	r.clickLabel(t, "Remove 2")
	r.waitFor(t, "Remove 2 worktrees?")
	want := "The branches are kept. Ignored files, such as .env and build output, are deleted. 5 closed sessions leave the history."
	if got := worktreesWarning(u.settings.worktrees.targets); got != want {
		t.Errorf("warning = %q, want %q", got, want)
	}
	if got := b.gone(); len(got) != 0 {
		t.Fatalf("removed %v before the yes", got)
	}
	u.settings.worktrees.confirm.Click()
	r.frames(1)
	waitFor(t, "both removed", func() bool { return len(b.gone()) == 2 })
	if got := b.gone(); !slices.Equal(got, []string{"/wt/clean", "/wt/merged"}) {
		t.Errorf("removed %v", got)
	}
}

func TestWorktreesWithUncommittedWorkAreAskedAboutOneByOne(t *testing.T) {
	b := &worktreesBackend{list: []api.WorktreeFacts{{Path: "/wt/d1", Changes: 1}, {Path: "/wt/d2", Changes: 1, Adopted: true}}}
	u, r := worktreesWindow(t, b)
	project := settingsProject{id: "pg", path: "/repo"}
	for _, wt := range b.list {
		u.takeWorktree(worktreeRemoval{project: project, facts: wt})
	}
	c := &u.closeWorktree
	if !c.open || c.path != "/wt/d1" || len(c.waiting) != 1 {
		t.Fatalf("asking about %q with %d waiting, want d1 first", c.path, len(c.waiting))
	}
	c.cancel.Click()
	r.frames(1)
	if !c.open || c.path != "/wt/d2" || !c.adopted {
		t.Fatalf("after the first answer: open %v about %q", c.open, c.path)
	}
	c.confirm.Click()
	r.frames(1)
	waitFor(t, "the second removed", func() bool { return len(b.gone()) == 1 })
	if got := b.gone(); got[0] != "/wt/d2" || c.open {
		t.Errorf("removed %v, open %v", got, c.open)
	}
}

func TestAWorktreeInUseIsKept(t *testing.T) {
	b := &worktreesBackend{}
	u, _ := worktreesWindow(t, b)
	u.model.projects = append(u.model.projects, backend.Project{ID: "other", Path: "/wt/project", Sessions: []backend.Session{{ID: "moved"}}})
	u.model.cwd["moved"] = sessionCwd{ID: "moved", Cwd: "/wt/entered/src"}
	for _, path := range []string{"/wt/open", "/wt/project", "/wt/entered"} {
		u.takeWorktree(worktreeRemoval{project: settingsProject{id: "pg", path: "/repo"}, facts: api.WorktreeFacts{Path: path}})
	}
	if got := b.gone(); len(got) != 0 {
		t.Errorf("removed %v, all in use", got)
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

func TestWorktreesWarningSaysOnlyWhatIsTrue(t *testing.T) {
	got := worktreesWarning([]worktreeRemoval{{facts: api.WorktreeFacts{Unreached: 3}}})
	if want := "Ignored files, such as .env and build output, are deleted. 3 commits on no branch are lost."; got != want {
		t.Errorf("warning = %q, want %q", got, want)
	}
}

func TestWorktreesStoreReadsAgainOnTheEventAndStopsWhenThePageLeaves(t *testing.T) {
	b := &worktreesBackend{list: pageWorktrees(), prFails: true, sizing: make(chan struct{})}
	stub := &rpcStub{answer: b.answer}
	client := stub.client(t)
	s := newWorktreesStore(context.Background(), client, func() {})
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
	waitFor(t, "the list the event owes", func() bool { return len(s.of("/repo").list) == 5 })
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

// TestWorktreesShots writes the page with two picked, the question about them
// and Global, in the window's own fonts, where LICH_SHOT_DIR names a folder.
func TestWorktreesShots(t *testing.T) {
	if os.Getenv("LICH_SHOT_DIR") == "" {
		t.Skip("LICH_SHOT_DIR is not set")
	}
	sans, err := fonts.Faces()
	if err != nil {
		t.Fatal(err)
	}
	list := pageWorktrees()
	for i, name := range []string{"lsp-hover", "usage-ledger", "queue-messages", "browser-notes", "old-spike", "calm-dune"} {
		list[i].Path, list[i].UsedAt = "/home/ana/.local/share/lich/worktrees/4f1c/"+name, time.Now().AddDate(0, 0, -3*i).Unix()
	}
	u, r := worktreesWindow(t, &worktreesBackend{list: list})
	u.model.projects[0].Sessions[0].Path = list[0].Path
	r.now, r.ground = time.Now(), r.theme.Canvas
	r.theme.Shaper, r.theme.Sans = text.NewShaper(text.WithCollection(sans)), fonts.Sans
	u.settings.scope = ""
	r.waitFor(t, "2.1 GB")
	writeShot(t, r, "worktrees-global.png")
	u.settings.scope = "pg"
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
