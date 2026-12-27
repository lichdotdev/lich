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
	s.SetClosedSessions(func(id string) (map[string]int, error) {
		return map[string]int{clean: 3, "": 9}, nil
	})

	got := factsByName(t, s, repo)
	if len(got) != 5 {
		t.Fatalf("worktrees = %v, want the five on disk and not the project itself", got)
	}
	for name, want := range map[string]api.WorktreeFacts{
		"clean":   {Branch: "clean", ClosedSessions: 3},
		"dirty":   {Branch: "dirty", Changes: 1},
		"ahead":   {Branch: "ahead", Ahead: 1},
		"loose":   {Ahead: 1},
		"adopted": {Branch: "adopted", Adopted: true},
	} {
		wt := got[name]
		if wt.Head == "" || wt.Base != "origin/main" {
			t.Errorf("%s = %+v, want a head and the base origin/main", name, wt)
		}
		want.Path, want.Head, want.Base = wt.Path, wt.Head, wt.Base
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
	s.SetClosedSessions(func(string) (map[string]int, error) { return nil, errors.New("locked") })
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

// The cancel lands once the base is known, so nothing but the unread facts can
// refuse the removal.
func TestCleanUpCancelledBeforeItReadsKeepsTheWorktree(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo, git := initRepo(t)
	addLocalOrigin(t, git)
	s := withGH(&fakeGH{out: []byte(`{"data":{"repository":{"c0":null}}}`)})
	wt, err := s.CreateWorktree(t.Context(), api.CreateWorktreeOptions{ProjectPath: repo, ProjectID: "pid", Name: "loose", Base: "main"})
	if err != nil {
		t.Fatal(err)
	}
	loose := gitIn(t, wt.Path)
	loose("checkout", "--detach")
	loose("commit", "--allow-empty", "-m", "on no branch")
	head := strings.TrimSpace(loose("rev-parse", "HEAD"))
	ctx, cancel := context.WithCancel(t.Context())
	s.SetOpenCheckouts(func() ([]string, error) {
		cancel()
		return nil, nil
	})

	_, err = s.CleanUpWorktree(ctx, api.CleanUpWorktreeOptions{ProjectPath: repo, WorktreePath: wt.Path, Head: head})
	if err == nil || !strings.Contains(err.Error(), context.Canceled.Error()) {
		t.Errorf("CleanUpWorktree = %v, want the cancel said", err)
	}
	if _, err := os.Stat(wt.Path); err != nil {
		t.Fatalf("the worktree is gone: %v", err)
	}
	// --all takes in the HEAD of every worktree, the only thing holding it.
	if !strings.Contains(git("rev-list", "--all"), head) {
		t.Errorf("nothing reaches %s any more", head)
	}
}

// The list is a moment old by the time of the yes, so the removal goes by what
// it reads then.
func TestCleanUpRefusesWhatARemovalWouldLose(t *testing.T) {
	merged := func(number string) *fakeGH {
		return &fakeGH{out: []byte(`{"data":{"repository":{"c0":` + number + `}}}`)}
	}
	detach := func(t *testing.T, _ *Service, _, wt string) {
		git := gitIn(t, wt)
		git("checkout", "--detach")
		git("commit", "--allow-empty", "-m", "on no branch")
	}
	for name, tt := range map[string]struct {
		gh      *fakeGH
		then    func(t *testing.T, s *Service, repo, wt string)
		stale   bool
		refusal string
	}{
		"nothing to lose": {},
		"commits on its branch": {then: func(t *testing.T, _ *Service, _, wt string) {
			gitIn(t, wt)("commit", "--allow-empty", "-m", "kept by its branch")
		}},
		"on no branch, merged":     {gh: merged(`{"oid":"HEAD","associatedPullRequests":{"nodes":[{"number":7,"state":"MERGED"}]}}`), then: detach},
		"on no branch, not merged": {gh: merged("null"), then: detach, refusal: "on no branch"},
		"on no branch, gh fails":   {gh: &fakeGH{err: errors.New("no gh")}, then: detach, refusal: "no gh"},
		"an uncommitted file": {refusal: "uncommitted", then: func(t *testing.T, _ *Service, _, wt string) {
			if err := os.WriteFile(filepath.Join(wt, "new.txt"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		"a session open in a folder of it": {refusal: "open in it", then: func(_ *testing.T, s *Service, _, wt string) {
			s.SetOpenCheckouts(func() ([]string, error) { return []string{"/elsewhere", filepath.Join(wt, "api")}, nil })
		}},
		"a session open beside it": {then: func(_ *testing.T, s *Service, _, wt string) {
			s.SetOpenCheckouts(func() ([]string, error) { return []string{wt + "-2"}, nil })
		}},
		"sessions unread": {refusal: "locked", then: func(_ *testing.T, s *Service, _, _ string) {
			s.SetOpenCheckouts(func() ([]string, error) { return nil, errors.New("locked") })
		}},
		"no base": {refusal: "no default branch", then: func(t *testing.T, _ *Service, repo, _ string) {
			gitIn(t, repo)("remote", "set-head", "origin", "--delete")
		}},
		"git cannot read it": {refusal: "could not read", then: func(t *testing.T, _ *Service, _, wt string) {
			if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: /nowhere\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		"a commit since the list": {stale: true, refusal: "changed since", then: func(t *testing.T, _ *Service, _, wt string) {
			gitIn(t, wt)("commit", "--allow-empty", "-m", "since")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			repo, git := initRepo(t)
			addLocalOrigin(t, git)
			s := New(nil)
			if tt.gh != nil {
				s = withGH(tt.gh)
			}
			wt, err := s.CreateWorktree(t.Context(), api.CreateWorktreeOptions{ProjectPath: repo, ProjectID: "pid", Name: "one", Base: "main"})
			if err != nil {
				t.Fatal(err)
			}
			opts := api.CleanUpWorktreeOptions{ProjectPath: repo, WorktreePath: wt.Path, Head: factsByName(t, s, repo)["one"].Head}
			if tt.then != nil {
				tt.then(t, s, repo, wt.Path)
			}
			if now := factsByName(t, s, repo)["one"].Head; !tt.stale {
				opts.Head = now
				if tt.gh != nil {
					tt.gh.out = []byte(strings.ReplaceAll(string(tt.gh.out), "HEAD", now))
				}
			}
			_, err = s.CleanUpWorktree(t.Context(), opts)
			_, statErr := os.Stat(wt.Path)
			if tt.refusal == "" {
				if err != nil || statErr == nil {
					t.Errorf("err = %v, directory %v, want it removed", err, statErr)
				}
				if !branchExists(repo, "one") {
					t.Error("the removal took the branch")
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.refusal) || statErr != nil {
				t.Errorf("err = %v, directory %v, want it kept for %q", err, statErr, tt.refusal)
			}
		})
	}
}

func TestCleanUpTakesOnlyAWorktreeOfTheProjectThatLichCreated(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo, git := initRepo(t)
	addLocalOrigin(t, git)
	s := New(nil)
	adopted := filepath.Join(t.TempDir(), "adopted")
	git("worktree", "add", "-b", "adopted", adopted)
	for _, path := range []string{adopted, repo, t.TempDir()} {
		opts := api.CleanUpWorktreeOptions{ProjectPath: repo, WorktreePath: path, Head: strings.TrimSpace(git("rev-parse", "HEAD"))}
		if _, err := s.CleanUpWorktree(t.Context(), opts); err == nil {
			t.Errorf("%s was removed", path)
		}
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s is gone: %v", path, err)
		}
	}
}

// An ignored folder hides the worktree inside it from git status, and git
// removes the outer one with everything in the inner.
func TestAWorktreeHoldingAnotherIsNotRemoved(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	repo, git := initRepo(t)
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(".claude/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".gitignore")
	git("commit", "-m", "ignore .claude")
	addLocalOrigin(t, git)
	s := New(nil)
	add := func(name string) string {
		wt, err := s.CreateWorktree(t.Context(), api.CreateWorktreeOptions{ProjectPath: repo, ProjectID: "pid", Name: name, Base: "main"})
		if err != nil {
			t.Fatal(err)
		}
		return wt.Path
	}
	outer, beside := add("outer"), add("outer-2")
	inner := filepath.Join(outer, ".claude", "worktrees", "inner")
	git("worktree", "add", "-b", "inner", inner)
	work := filepath.Join(inner, "work.txt")
	if err := os.WriteFile(work, []byte("in no commit"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := factsByName(t, s, repo); got["outer"].Contains != canonicalPath(inner) || got["outer-2"].Contains != "" || got["inner"].Contains != "" {
		t.Errorf("contains = %q, %q, %q, want the inner one in outer alone", got["outer"].Contains, got["outer-2"].Contains, got["inner"].Contains)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(outer, link); err != nil {
		t.Logf("no symlink here: %v", err)
		link = outer
	}
	for _, opts := range []api.RemoveWorktreeOptions{
		{WorktreePath: outer},
		{WorktreePath: outer, Force: true},
		{WorktreePath: link, Force: true, AdoptedAck: true},
	} {
		opts.ProjectPath = repo
		if _, err := s.RemoveWorktree(t.Context(), opts); err == nil || !strings.Contains(err.Error(), "inner") {
			t.Errorf("RemoveWorktree(%+v) = %v, want it refused by the one inside", opts, err)
		}
		if _, err := os.Stat(work); err != nil {
			t.Fatalf("RemoveWorktree(%+v) took the inner worktree's work: %v", opts, err)
		}
	}
	if got, err := s.NestedWorktree(t.Context(), api.PathOptions{Path: link}); err != nil || got != canonicalPath(inner) {
		t.Errorf("NestedWorktree = %q, %v", got, err)
	}

	if _, err := s.RemoveWorktree(t.Context(), api.RemoveWorktreeOptions{ProjectPath: repo, WorktreePath: beside}); err != nil {
		t.Errorf("the one beside it, its name a prefix longer: %v", err)
	}
	git("worktree", "remove", "--force", inner)
	if _, err := s.RemoveWorktree(t.Context(), api.RemoveWorktreeOptions{ProjectPath: repo, WorktreePath: outer}); err != nil {
		t.Errorf("with the inner one gone: %v", err)
	}
}

// status.showUntrackedFiles=no hides new files from git status, and from the
// check git worktree remove makes too.
func TestNewFilesAreSeenWhateverTheUsersStatusHides(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo, git := initRepo(t)
	addLocalOrigin(t, git)
	git("config", "status.showUntrackedFiles", "no")
	s := New(nil)
	wt, err := s.CreateWorktree(t.Context(), api.CreateWorktreeOptions{ProjectPath: repo, ProjectID: "pid", Name: "one", Base: "main"})
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(wt.Path, "new.txt")
	if err := os.WriteFile(work, []byte("in no commit"), 0o644); err != nil {
		t.Fatal(err)
	}
	if dirty, err := s.WorktreeDirty(t.Context(), api.PathOptions{Path: wt.Path}); err != nil || !dirty {
		t.Errorf("WorktreeDirty = %v, %v, want the new file seen", dirty, err)
	}
	if got := factsByName(t, s, repo)["one"].Changes; got != 1 {
		t.Errorf("changes = %d, want the new file", got)
	}
	if _, err := s.RemoveWorktree(t.Context(), api.RemoveWorktreeOptions{ProjectPath: repo, WorktreePath: wt.Path}); err == nil {
		t.Error("an unforced removal was not refused")
	}
	if _, err := os.Stat(work); err != nil {
		t.Errorf("the new file is gone: %v", err)
	}
}

// The checks before a removal run in the worktree, and one deleted by hand
// still has its registration to drop.
func TestAWorktreeWhoseDirectoryIsGoneIsStillRemoved(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo, git := initRepo(t)
	s := New(nil)
	wt, err := s.CreateWorktree(t.Context(), api.CreateWorktreeOptions{ProjectPath: repo, ProjectID: "pid", Name: "leftover", Base: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(wt.Path); err != nil {
		t.Fatal(err)
	}
	if got, err := s.NestedWorktree(t.Context(), api.PathOptions{Path: wt.Path}); got != "" || err != nil {
		t.Errorf("NestedWorktree = %q, %v, want none", got, err)
	}
	if _, err := s.RemoveWorktree(t.Context(), api.RemoveWorktreeOptions{ProjectPath: repo, WorktreePath: wt.Path}); err != nil {
		t.Error(err)
	}
	if list := git("worktree", "list"); strings.Contains(list, "leftover") {
		t.Errorf("still registered: %s", list)
	}
}

// What the person was shown bounds what a forced removal discards: a file that
// came after, inside a folder they saw included, keeps the worktree.
func TestAForcedRemovalTakesOnlyTheFilesItWasShown(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo, git := initRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "old name.txt"), []byte("kept as it was, only renamed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-m", "a file to rename")
	s := New(nil)
	wt, err := s.CreateWorktree(t.Context(), api.CreateWorktreeOptions{ProjectPath: repo, ProjectID: "pid", Name: "one", Base: "main"})
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string) {
		t.Helper()
		path := filepath.Join(wt.Path, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files := func() []string {
		t.Helper()
		got, err := s.UncommittedFiles(t.Context(), api.PathOptions{Path: wt.Path})
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(got)
		return got
	}
	if got := files(); len(got) != 0 {
		t.Fatalf("a clean worktree has %v", got)
	}
	gitIn(t, wt.Path)("mv", "old name.txt", "new name.txt")
	write("notes/ação.md")
	shown := files()
	if want := []string{"new name.txt", "notes/ação.md"}; !slices.Equal(shown, want) {
		t.Fatalf("uncommitted = %q, want %q", shown, want)
	}

	write("notes/later.md")
	remove := api.RemoveWorktreeOptions{ProjectPath: repo, WorktreePath: wt.Path, Force: true, Listed: shown}
	if _, err := s.RemoveWorktree(t.Context(), remove); err == nil || !strings.Contains(err.Error(), "notes/later.md") {
		t.Fatalf("RemoveWorktree = %v, want the file nobody was shown named", err)
	}
	if got := files(); len(got) != 3 {
		t.Fatalf("the refused removal left %v", got)
	}
	remove.Listed = files()
	if _, err := s.RemoveWorktree(t.Context(), remove); err != nil {
		t.Fatal(err)
	}
	if !branchExists(repo, "one") {
		t.Error("the removal took the branch")
	}
	if _, err := s.UncommittedFiles(t.Context(), api.PathOptions{Path: wt.Path}); err == nil {
		t.Error("a worktree that is gone read as clean")
	}
}
