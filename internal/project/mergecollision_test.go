package project

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// landed is a clone with two worktrees, ours and theirs, off one base that
// holds shared.txt and calm.txt. theirs changed both and added new.txt.
type landed struct {
	ours             string
	oursGit, origin  func(args ...string) string
	commit, originAt string
}

func landTheirs(t *testing.T, merge ...string) landed {
	t.Helper()
	clone, cloneGit, originGit := initClone(t)
	originAt := originGit("rev-parse", "--show-toplevel")
	commitFile(t, originAt, originGit, "shared.txt", "one\n", "shared")
	commitFile(t, originAt, originGit, "calm.txt", "one\n", "calm")
	cloneGit("fetch", "origin")
	wt := t.TempDir()
	ours, theirs := filepath.Join(wt, "ours"), filepath.Join(wt, "theirs")
	cloneGit("worktree", "add", "-b", "ours", ours, "origin/main")
	cloneGit("worktree", "add", "-b", "theirs", theirs, "origin/main")
	theirsGit := gitIn(t, theirs)
	commitFile(t, theirs, theirsGit, "shared.txt", "theirs\n", "shared")
	commitFile(t, theirs, theirsGit, "calm.txt", "theirs\n", "calm")
	commitFile(t, theirs, theirsGit, "new.txt", "theirs\n", "new")
	commit := New(nil).HeadCommit(theirs)
	originGit("fetch", clone, "theirs")
	originGit(append([]string{"merge"}, append(merge, "FETCH_HEAD")...)...)
	if slices.Contains(merge, "--squash") {
		originGit("commit", "-m", "squashed")
	}
	return landed{ours: ours, oursGit: gitIn(t, ours), origin: originGit, commit: commit, originAt: originAt}
}

func TestMergeCollisions(t *testing.T) {
	t.Parallel()
	ways := map[string][]string{
		"squash":       {"--squash"},
		"merge commit": {"--no-ff", "-m", "merged"},
		"fast-forward": {"--ff-only"},
	}
	cases := map[string]struct {
		work func(t *testing.T, l landed)
		want []string
	}{
		"no work of its own":    {func(*testing.T, landed) {}, nil},
		"a committed change":    {func(t *testing.T, l landed) { commitFile(t, l.ours, l.oursGit, "shared.txt", "ours\n", "ours") }, []string{"shared.txt"}},
		"an uncommitted change": {func(t *testing.T, l landed) { writeWork(t, l.ours, "shared.txt", "ours\n") }, []string{"shared.txt"}},
		"an untracked file":     {func(t *testing.T, l landed) { writeWork(t, l.ours, "new.txt", "ours\n") }, []string{"new.txt"}},
		"the same change":       {func(t *testing.T, l landed) { writeWork(t, l.ours, "shared.txt", "theirs\n") }, nil},
		"a file of its own":     {func(t *testing.T, l landed) { writeWork(t, l.ours, "mine.txt", "ours\n") }, nil},
		"pulled, then changed further": {func(t *testing.T, l landed) {
			l.oursGit("pull", "origin", "main")
			writeWork(t, l.ours, "shared.txt", "ours\n")
		}, nil},
	}
	for way, args := range ways {
		for name, c := range cases {
			t.Run(way+"/"+name, func(t *testing.T) {
				t.Parallel()
				l := landTheirs(t, args...)
				c.work(t, l)
				before := l.oursGit("status", "--porcelain")
				if got := New(nil).MergeCollisions(l.ours, l.commit, "main"); !slices.Equal(got, c.want) {
					t.Fatalf("collisions = %v, want %v", got, c.want)
				}
				if after := l.oursGit("status", "--porcelain"); after != before {
					t.Fatalf("the checkout changed: %q, was %q", after, before)
				}
				if stashes := l.oursGit("stash", "list"); stashes != "" {
					t.Fatalf("left a stash: %q", stashes)
				}
			})
		}
	}
}

// A conflict with somebody else's work on the base is not this merge's news.
func TestMergeCollisionsLeaveOutFilesTheBranchDidNotChange(t *testing.T) {
	t.Parallel()
	l := landTheirs(t, "--squash")
	commitFile(t, l.originAt, l.origin, "README.md", "somebody else\n", "other")
	commitFile(t, l.ours, l.oursGit, "README.md", "ours\n", "ours")
	writeWork(t, l.ours, "calm.txt", "ours\n")
	if got := New(nil).MergeCollisions(l.ours, l.commit, "main"); !slices.Equal(got, []string{"calm.txt"}) {
		t.Fatalf("collisions = %v, want calm.txt alone", got)
	}
}

func TestMergeCollisionsSayNothingOfACheckoutAlreadyMerging(t *testing.T) {
	t.Parallel()
	l := landTheirs(t, "--squash")
	commitFile(t, l.ours, l.oursGit, "shared.txt", "ours\n", "ours")
	l.oursGit("fetch", "origin")
	if _, err := runGit(l.ours, "-c", "user.name=t", "-c", "user.email=t@t", "merge", "origin/main"); err == nil {
		t.Fatal("the merge was clean, want it stopped on shared.txt")
	}
	if got := New(nil).MergeCollisions(l.ours, l.commit, "main"); got != nil {
		t.Fatalf("collisions = %v, want none", got)
	}
}

func TestMergeCollisionsSayNothingOfAnotherRepository(t *testing.T) {
	t.Parallel()
	l := landTheirs(t, "--squash")
	other, _ := initRepo(t)
	writeWork(t, other, "shared.txt", "ours\n")
	for _, checkout := range []string{other, t.TempDir()} {
		if got := New(nil).MergeCollisions(checkout, l.commit, "main"); got != nil {
			t.Errorf("collisions at %s = %v, want none", checkout, got)
		}
	}
	if got := New(nil).HeadCommit(t.TempDir()); got != "" || strings.TrimSpace(l.commit) == "" {
		t.Errorf("HeadCommit outside a repository = %q, of the branch = %q", got, l.commit)
	}
}

func writeWork(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
