package project

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func factsByName(t *testing.T, s *Service, repo string) map[string]api.WorktreeFacts {
	t.Helper()
	list, err := s.Worktrees(t.Context(), api.WorktreeFactsOptions{ProjectID: "pid", Path: repo})
	if err != nil {
		t.Fatalf("Worktrees: %v", err)
	}
	byName := map[string]api.WorktreeFacts{}
	for _, wt := range list {
		byName[filepath.Base(wt.Path)] = wt
	}
	return byName
}

func TestWorktreesSayWhatARemovalWouldLose(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo, git := initRepo(t)
	addLocalOrigin(t, git)
	s := New(nil)
	add := func(name string) (string, func(args ...string) string) {
		wt, err := s.CreateWorktree(t.Context(), api.CreateWorktreeOptions{ProjectPath: repo, ProjectID: "pid", Name: name, Base: "main"})
		if err != nil {
			t.Fatalf("CreateWorktree(%s): %v", name, err)
		}
		return wt.Path, gitIn(t, wt.Path)
	}
	clean, _ := add("clean")
	dirty, _ := add("dirty")
	if err := os.WriteFile(filepath.Join(dirty, "new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, aheadGit := add("ahead")
	aheadGit("commit", "--allow-empty", "-m", "kept by its branch")
	_, looseGit := add("loose")
	looseGit("checkout", "--detach")
	looseGit("commit", "--allow-empty", "-m", "on no branch")
	gone, _ := add("gone")
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	adopted := filepath.Join(t.TempDir(), "adopted")
	git("worktree", "add", "-b", "adopted", adopted)
	s.SetClosedSessions(func(id string) (map[string]api.ClosedSessionsAt, error) {
		return map[string]api.ClosedSessionsAt{clean: {Count: 3, ClosedAt: 1 << 40}, "": {Count: 9}}, nil
	})

	got := factsByName(t, s, repo)
	if len(got) != 5 {
		t.Fatalf("worktrees = %v, want the five on disk and not the project itself", got)
	}
	if got["clean"].UsedAt != 1<<40 || got["dirty"].UsedAt >= 1<<40 {
		t.Errorf("used at %d and %d, want the last closed session to count", got["clean"].UsedAt, got["dirty"].UsedAt)
	}
	for name, want := range map[string]api.WorktreeFacts{
		"clean":   {Branch: "clean", ClosedSessions: 3},
		"dirty":   {Branch: "dirty", Changes: 1},
		"ahead":   {Branch: "ahead", Ahead: 1},
		"loose":   {Ahead: 1},
		"adopted": {Branch: "adopted", Adopted: true},
	} {
		wt := got[name]
		if wt.Head == "" || wt.UsedAt == 0 || wt.Base != "origin/main" {
			t.Errorf("%s = %+v, want a head, a date and the base origin/main", name, wt)
		}
		want.Path, want.Head, want.Base, want.UsedAt = wt.Path, wt.Head, wt.Base, wt.UsedAt
		if wt != want {
			t.Errorf("%s = %+v, want %+v", name, wt, want)
		}
	}
}

// Without origin/HEAD there is no base, and a count of zero would read as
// nothing outside it.
func TestWorktreesWithNoBaseSaySo(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo, git := initRepo(t)
	addLocalOrigin(t, git)
	git("remote", "set-head", "origin", "--delete")
	s := New(nil)
	wt, err := s.CreateWorktree(t.Context(), api.CreateWorktreeOptions{ProjectPath: repo, ProjectID: "pid", Name: "solo", Base: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if got := factsByName(t, s, repo)["solo"]; got.Base != "" || got.Error == "" {
		t.Errorf("facts = %+v, want no base and the error said", got)
	}
	// Opened as the project, the worktree leaves itself out of its own list.
	if got := factsByName(t, s, wt.Path); len(got) != 0 {
		t.Errorf("worktrees of the worktree = %v, want none", got)
	}
}

// A squash puts the work on the base under another commit, and a branch name
// comes back for new work: only the commit tells the two apart.
func TestMergedIsTheCommitsAndNotTheBranchsName(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo, git := initRepo(t)
	addLocalOrigin(t, git)
	s := New(nil)
	head := func(name, base string) string {
		wt, err := s.CreateWorktree(t.Context(), api.CreateWorktreeOptions{ProjectPath: repo, ProjectID: "pid", Name: name, Base: base})
		if err != nil {
			t.Fatal(err)
		}
		gitIn(t, wt.Path)("commit", "--allow-empty", "-m", name)
		return factsByName(t, s, repo)[name].Head
	}
	squashed, reused := head("squashed", "main"), head("reused", "main")
	git("update-ref", "refs/remotes/origin/main", strings.TrimSpace(git("commit-tree", "main^{tree}", "-p", "main", "-m", "squashed (#7)")))
	facts := factsByName(t, s, repo)
	if facts["squashed"].Ahead != 1 || facts["reused"].Ahead != 1 {
		t.Fatalf("facts = %+v, want git to see one commit outside the base in each", facts)
	}
	// The forge knows a merged pull request from a branch called reused, and
	// not this commit of it.
	gh := &fakeGH{out: []byte(`{"data":{"repository":{"c0":{"oid":"` + squashed + `","associatedPullRequests":{"nodes":[{"number":7,"state":"MERGED","headRefName":"reused"}]}},"c1":null}}}`)}
	got, err := withGH(gh).MergedPullRequests(t.Context(), api.CommitsOptions{Path: repo, Commits: []string{squashed, reused}})
	if err != nil || len(got) != 1 || got[squashed].Number != 7 {
		t.Errorf("merged = %+v, %v, want the squashed commit alone", got, err)
	}
	if query := gh.args[len(gh.args)-1]; strings.Contains(query, "headRefName:") {
		t.Errorf("the lookup filters by branch name: %s", query)
	}
}

// commit-mrs.json is glab 1.131's own answer for the head of gitlab-org/cli's
// merged !4733, its description left out.
func TestMergedMergeRequestsAreFoundByCommit(t *testing.T) {
	t.Parallel()
	merged, behind, unpushed := "ce76f96915144e94fd1ef50b99d50e80c27d1510", strings.Repeat("b", 40), strings.Repeat("c", 40)
	call := func(c string) string { return "api projects/:id/repository/commits/" + c + "/merge_requests" }
	glab := newFakeGLab().on(call(merged), fixture(t, "commit-mrs.json")).on(call(behind), fixture(t, "commit-mrs.json"))
	glab.fail(call(unpushed), glabFailure(nil, `{"message":"404 Commit Not Found"}glab: 404 Commit Not Found (HTTP 404)`, errors.New("exit status 1"), nil))
	g := gitlabForge{run: glab.run}
	got, err := g.mergedPullRequests(t.Context(), "/repo", []string{merged, behind, unpushed})
	if err != nil || len(got) != 1 || got[merged].Number != 4733 {
		t.Errorf("merged = %+v, %v, want !4733 for its own head alone", got, err)
	}
	glab.fail(call(merged), errors.New(glabSignedOut))
	if _, err := g.mergedPullRequests(t.Context(), "/repo", []string{merged}); err == nil {
		t.Error("a failed lookup answered as no merge request")
	}
}

func TestWorktreesOfAFolderThatIsNoRepository(t *testing.T) {
	t.Parallel()
	if got := factsByName(t, New(nil), t.TempDir()); len(got) != 0 {
		t.Errorf("worktrees = %v, want none", got)
	}
}

// Zero values read as "nothing to lose", so a read that failed has to say so.
func TestWorktreesReportAWorktreeGitCannotRead(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo, git := initRepo(t)
	addLocalOrigin(t, git)
	s := New(nil)
	wt, err := s.CreateWorktree(t.Context(), api.CreateWorktreeOptions{ProjectPath: repo, ProjectID: "pid", Name: "broken", Base: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt.Path, ".git"), []byte("gitdir: /nowhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := factsByName(t, s, repo)["broken"]; got.Error == "" {
		t.Errorf("facts = %+v, want the error said", got)
	}
	s.SetClosedSessions(func(string) (map[string]api.ClosedSessionsAt, error) { return nil, errors.New("locked") })
	if _, err := s.Worktrees(t.Context(), api.WorktreeFactsOptions{Path: repo}); err == nil {
		t.Error("an unread history answered the list, which would count its sessions as none")
	}
}

func TestWorktreeSize(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, size := range map[string]int{"x": 10, "a/y": 200, "a/b/z": 3000} {
		if err := os.WriteFile(filepath.Join(dir, name), make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := New(nil)
	if n, err := s.WorktreeSize(t.Context(), api.PathOptions{Path: dir}); err != nil || n != 3210 {
		t.Errorf("WorktreeSize = %d, %v, want 3210", n, err)
	}
	if _, err := s.WorktreeSize(t.Context(), api.PathOptions{Path: filepath.Join(dir, "gone")}); err == nil {
		t.Error("a missing directory has a size")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.WorktreeSize(ctx, api.PathOptions{Path: dir}); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled walk answered %v", err)
	}
}

func TestMergedPullRequestsAreFoundByCommit(t *testing.T) {
	t.Parallel()
	merged, open, unpushed := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	gh := &fakeGH{out: []byte(`{"data":{"repository":{
		"c0":{"oid":"` + merged + `","associatedPullRequests":{"nodes":[
			{"number":6,"state":"CLOSED","baseRefName":"main"},
			{"number":7,"state":"MERGED","baseRefName":"reborn","title":"feat: x","url":"u"}]}},
		"c1":{"oid":"` + open + `","associatedPullRequests":{"nodes":[{"number":8,"state":"OPEN"}]}},
		"c2":null}}}`)}
	got, err := withGH(gh).MergedPullRequests(t.Context(), api.CommitsOptions{Path: "/repo", Commits: []string{merged, open, unpushed}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[merged].Number != 7 || got[merged].BaseRefName != "reborn" {
		t.Errorf("merged = %+v, want #7 alone", got)
	}
	if !slices.Contains(gh.args, "owner={owner}") || strings.Count(gh.args[len(gh.args)-1], "object(oid:") != 3 {
		t.Errorf("args = %q, want every commit in one query on the checkout's repository", gh.args)
	}

	if _, err := withGH(gh).MergedPullRequests(t.Context(), api.CommitsOptions{Path: "/repo", Commits: []string{`"){x}`}}); err == nil {
		t.Error("a commit that is no id reached the query")
	}
	failing := withGH(&fakeGH{err: errors.New("no gh")})
	if _, err := failing.MergedPullRequests(t.Context(), api.CommitsOptions{Path: "/repo", Commits: []string{merged}}); err == nil {
		t.Error("a failed lookup answered as no pull request")
	}
	if got, err := failing.MergedPullRequests(t.Context(), api.CommitsOptions{Path: "/repo"}); err != nil || len(got) != 0 {
		t.Errorf("no commits = %v, %v, want no gh call", got, err)
	}
}

func TestWorktreeChangesAreAnnouncedOnceTrue(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo, _ := initRepo(t)
	s := New(nil)
	var seen []int
	s.SetEmit(func(name string, data any) {
		if name != api.WorktreesEvent.Name || data.(api.PathOptions).Path != repo {
			t.Errorf("emitted %s %v", name, data)
		}
		seen = append(seen, len(factsByName(t, s, repo)))
	})
	wt, err := s.CreateWorktree(t.Context(), api.CreateWorktreeOptions{ProjectPath: repo, ProjectID: "pid", Name: "one", Base: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt.Path, "new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	remove := api.RemoveWorktreeOptions{ProjectPath: repo, WorktreePath: wt.Path}
	if _, err := s.RemoveWorktree(t.Context(), remove); err == nil {
		t.Fatal("a dirty worktree was removed without force")
	}
	remove.Force = true
	if _, err := s.RemoveWorktree(t.Context(), remove); err != nil {
		t.Fatal(err)
	}
	if !branchExists(repo, "one") {
		t.Error("the removal took the branch")
	}
	if !slices.Equal(seen, []int{1, 0}) {
		t.Errorf("worktrees at each event = %v, want one after the create and none after the removal", seen)
	}
}
