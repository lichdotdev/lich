package project

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// forgeWorktree registers target in repo as the checkout of branch, writing
// nothing outside the repository.
func forgeWorktree(t *testing.T, repo, target, branch string) {
	t.Helper()
	entry := filepath.Join(repo, ".git", "worktrees", branch)
	if err := os.MkdirAll(entry, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"gitdir": filepath.ToSlash(filepath.Join(target, ".git")), "HEAD": "ref: refs/heads/" + branch, "commondir": "../..",
	} {
		if err := os.WriteFile(filepath.Join(entry, name), []byte(content+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAForgedWorktreeIsNoCheckout(t *testing.T) {
	for name, arrange := range map[string]func(t *testing.T) (repo, target string){
		"a directory outside the repository": func(t *testing.T) (string, string) {
			repo, _ := initRepo(t)
			return repo, t.TempDir()
		},
		"a directory inside it": func(t *testing.T) (string, string) {
			repo, _ := initRepo(t)
			return repo, filepath.Join(repo, "private")
		},
		"a directory inside it, named its work tree": func(t *testing.T) (string, string) {
			repo, git := initRepo(t)
			target := filepath.Join(repo, "private")
			git("config", "core.worktree", target)
			return repo, target
		},
		"another repository": func(t *testing.T) (string, string) {
			repo, _ := initRepo(t)
			other, _ := initRepo(t)
			return repo, other
		},
		"a worktree of another repository": func(t *testing.T) (string, string) {
			repo, _ := initRepo(t)
			_, git := initRepo(t)
			target := filepath.Join(t.TempDir(), "theirs")
			git("worktree", "add", "-b", "theirs", target)
			return repo, target
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			repo, target := arrange(t)
			if err := os.MkdirAll(target, 0o700); err != nil {
				t.Fatal(err)
			}
			forgeWorktree(t, repo, target, "evil")
			if list := gitIn(t, repo)("worktree", "list", "--porcelain"); !strings.Contains(list, "refs/heads/evil") {
				t.Fatalf("git does not list the forged worktree, so this proves nothing:\n%s", list)
			}
			svc := &Service{}

			checkouts, err := svc.ListCheckouts(t.Context(), api.PathOptions{Path: repo})
			if err != nil {
				t.Fatal(err)
			}
			if len(checkouts) != 1 || checkouts[0].Path != repo {
				t.Errorf("ListCheckouts = %+v, want the project alone", checkouts)
			}
			branches, err := svc.ListBranches(t.Context(), api.PathOptions{Path: repo})
			if err != nil {
				t.Fatal(err)
			}
			if len(branches.Worktrees) != 0 {
				t.Errorf("ListBranches offers %+v, want no worktree", branches.Worktrees)
			}
			for _, asked := range []string{"evil", "Evil"} {
				_, err = svc.CreateWorktree(t.Context(), api.CreateWorktreeOptions{ProjectPath: repo, ProjectID: "proj", Name: asked, Base: "main"})
				if err == nil || !strings.Contains(err.Error(), "not a worktree of this repository") {
					t.Errorf("CreateWorktree(%q) = %v, want it refused", asked, err)
				}
				if branchExists(repo, asked) {
					t.Errorf("the refused name became a branch: %s", asked)
				}
			}
		})
	}
}

func TestALinkedWorktreeIsACheckout(t *testing.T) {
	outside := func(t *testing.T) string { return filepath.Join(t.TempDir(), "wt") }
	for name, arrange := range map[string]func(t *testing.T) (project, worktree string){
		"added by hand": func(t *testing.T) (string, string) {
			repo, git := initRepo(t)
			wt := outside(t)
			git("worktree", "add", "-b", "feature", wt)
			return repo, wt
		},
		"inside the project": func(t *testing.T) (string, string) {
			repo, git := initRepo(t)
			wt := filepath.Join(repo, ".claude", "worktrees", "wt")
			git("worktree", "add", "-b", "feature", wt)
			return repo, wt
		},
		"beside a project that is a linked worktree": func(t *testing.T) (string, string) {
			_, git := initRepo(t)
			project, wt := outside(t), outside(t)
			git("worktree", "add", "-b", "own", project)
			git("worktree", "add", "-b", "feature", wt)
			return project, wt
		},
		"of a bare repository": func(t *testing.T) (string, string) {
			repo, git := initRepo(t)
			bare, wt := filepath.Join(t.TempDir(), "bare.git"), outside(t)
			git("clone", "-q", "--bare", repo, bare)
			gitIn(t, bare)("worktree", "add", "-b", "feature", wt)
			return bare, wt
		},
		"of a repository whose metadata is elsewhere": func(t *testing.T) (string, string) {
			repo, git := initRepo(t)
			wt := outside(t)
			git("init", "-q", "--separate-git-dir", filepath.Join(t.TempDir(), "meta"))
			git("worktree", "add", "-b", "feature", wt)
			return repo, wt
		},
		"reached through a symlink": func(t *testing.T) (string, string) {
			repo, git := initRepo(t)
			link := filepath.Join(t.TempDir(), "link")
			if err := os.Symlink(t.TempDir(), link); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			wt := filepath.Join(link, "wt")
			git("worktree", "add", "-b", "feature", wt)
			return repo, wt
		},
		"linked by relative paths": func(t *testing.T) (string, string) {
			repo, git := initRepo(t)
			if _, ok := gitQuiet(repo, "worktree", "add", "--relative-paths", "-b", "probe", filepath.Join(repo, "probe")); !ok {
				t.Skip("this git links worktrees by absolute paths only")
			}
			wt := filepath.Join(repo, "wt")
			git("worktree", "add", "--relative-paths", "-b", "feature", wt)
			return repo, wt
		},
	} {
		t.Run(name, func(t *testing.T) {
			project, wt := arrange(t)
			want := Worktree{Name: "feature", Path: canonicalPath(wt)}
			svc := &Service{}
			checkouts, err := svc.ListCheckouts(t.Context(), api.PathOptions{Path: project})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(checkouts, want) {
				t.Errorf("ListCheckouts = %+v, want %+v in it", checkouts, want)
			}
			branches, err := svc.ListBranches(t.Context(), api.PathOptions{Path: project})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(branches.Worktrees, want) {
				t.Errorf("ListBranches offers %+v, want %+v in it", branches.Worktrees, want)
			}
		})
	}
}

// A worktree whose directory is gone is no forgery: its name is free again.
func TestAWorktreeWhoseDirectoryIsGoneIsCreatedAgain(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo, git := initRepo(t)
	gone := filepath.Join(t.TempDir(), "gone")
	git("worktree", "add", "-b", "feature", gone)
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	wt, err := (&Service{}).CreateWorktree(t.Context(), api.CreateWorktreeOptions{ProjectPath: repo, ProjectID: "proj", Name: "feature", Base: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if wt.Path == gone || wt.Name != "feature" {
		t.Errorf("created %+v, want feature at a new path", wt)
	}
}
