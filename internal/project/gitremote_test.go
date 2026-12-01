package project

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// remotePair is repo with a bare origin it has published main to, and a
// second clone of that origin standing for someone else pushing.
func remotePair(t *testing.T) (repo string, git func(...string) string, other func(...string) string) {
	t.Helper()
	repo, git = initRepo(t)
	bare := filepath.Join(t.TempDir(), "origin.git")
	if out, err := exec.Command("git", "init", "--quiet", "--bare", "--initial-branch=main", bare).CombinedOutput(); err != nil {
		t.Skipf("git init --bare: %v (%s)", err, out)
	}
	git("remote", "add", "origin", bare)
	if _, err := new(Service).GitPublish(context.Background(), api.PathOptions{Path: repo}); err != nil {
		t.Fatalf("publish: %v", err)
	}
	clone := filepath.Join(t.TempDir(), "clone")
	if out, err := exec.Command("git", "clone", "--quiet", bare, clone).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v (%s)", err, out)
	}
	return repo, git, gitIn(t, clone)
}

func commitNamed(t *testing.T, git func(...string) string, dir, name string) {
	t.Helper()
	writeTree(t, dir, name, name+"\n")
	git("add", name)
	git("commit", "--quiet", "-m", name)
}

func TestPublishSetsTheUpstreamAndStatusCountsAheadAndBehind(t *testing.T) {
	repo, git, other := remotePair(t)
	s := new(Service)
	if d := s.diff(repo); d.Upstream != "origin/main" || d.Ahead != 0 || d.Behind != 0 {
		t.Fatalf("after publish: %+v", d)
	}
	commitNamed(t, git, repo, "mine.txt")
	clone := other("rev-parse", "--show-toplevel")
	commitNamed(t, other, clone, "theirs.txt")
	other("push", "--quiet")
	git("fetch", "--quiet")
	if d := s.diff(repo); d.Ahead != 1 || d.Behind != 1 {
		t.Fatalf("diverged: ahead %d behind %d, want 1 and 1", d.Ahead, d.Behind)
	}
}

func TestPushSendsTheBranchAndPullFastForwards(t *testing.T) {
	repo, git, other := remotePair(t)
	s, ctx := new(Service), context.Background()
	commitNamed(t, git, repo, "mine.txt")
	if _, err := s.GitPush(ctx, api.PathOptions{Path: repo}); err != nil {
		t.Fatalf("push: %v", err)
	}
	other("pull", "--quiet")
	clone := other("rev-parse", "--show-toplevel")
	commitNamed(t, other, clone, "theirs.txt")
	other("push", "--quiet")
	if _, err := s.GitPull(ctx, api.PathOptions{Path: repo}); err != nil {
		t.Fatalf("pull: %v", err)
	}
	if got, want := git("rev-parse", "HEAD"), other("rev-parse", "HEAD"); got != want {
		t.Fatalf("after pull HEAD %s, want %s", got, want)
	}
}

func TestDivergedBranchesRefuseBothWaysInGitsWords(t *testing.T) {
	repo, git, other := remotePair(t)
	s, ctx := new(Service), context.Background()
	commitNamed(t, git, repo, "mine.txt")
	clone := other("rev-parse", "--show-toplevel")
	commitNamed(t, other, clone, "theirs.txt")
	other("push", "--quiet")
	before := git("rev-parse", "HEAD")
	_, err := s.GitPush(ctx, api.PathOptions{Path: repo})
	if err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Errorf("push of a diverged branch: %v, want git's rejection", err)
	}
	_, err = s.GitPull(ctx, api.PathOptions{Path: repo})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "fast-forward") {
		t.Errorf("pull of a diverged branch: %v, want git's refusal to fast-forward", err)
	}
	if got := git("rev-parse", "HEAD"); got != before {
		t.Error("a refused pull moved HEAD")
	}
}

func TestPublishNeedsABranch(t *testing.T) {
	repo, git := initRepo(t)
	git("checkout", "--quiet", "--detach")
	if _, err := new(Service).GitPublish(context.Background(), api.PathOptions{Path: repo}); err == nil {
		t.Fatal("published a detached HEAD")
	}
}
