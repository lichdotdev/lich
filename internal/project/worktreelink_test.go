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

func TestAProjectRedirectedToAnotherRepositoryIsRefused(t *testing.T) {
	write := func(t *testing.T, path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	replaceGit := func(t *testing.T, repo string) string {
		t.Helper()
		link := filepath.Join(repo, ".git")
		if err := os.RemoveAll(link); err != nil {
			t.Fatal(err)
		}
		return link
	}
	for name, redirect := range map[string]func(t *testing.T, repo, other, linked string){
		"by its common directory": func(t *testing.T, repo, other, _ string) {
			write(t, filepath.Join(repo, ".git", "commondir"), filepath.Join(other, ".git"))
		},
		"by a git file": func(t *testing.T, repo, other, _ string) {
			write(t, replaceGit(t, repo), "gitdir: "+filepath.ToSlash(filepath.Join(other, ".git")))
		},
		"by a symlink": func(t *testing.T, repo, other, _ string) {
			if err := os.Symlink(filepath.Join(other, ".git"), replaceGit(t, repo)); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
		},
		"to a worktree's entry": func(t *testing.T, repo, _, linked string) {
			content, err := os.ReadFile(filepath.Join(linked, ".git"))
			if err != nil {
				t.Fatal(err)
			}
			write(t, replaceGit(t, repo), strings.TrimSpace(string(content)))
		},
		"by a symlink to a worktree's git file": func(t *testing.T, repo, _, linked string) {
			if err := os.Symlink(filepath.Join(linked, ".git"), replaceGit(t, repo)); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			repo, _ := initRepo(t)
			other, git := initRepo(t)
			linked := filepath.Join(t.TempDir(), "theirs")
			git("worktree", "add", "-b", "theirs", linked)
			redirect(t, repo, other, linked)
			if list := gitIn(t, repo)("worktree", "list", "--porcelain"); !strings.Contains(list, "refs/heads/theirs") {
				t.Fatalf("git does not follow the redirection, so this proves nothing:\n%s", list)
			}
			svc := &Service{}
			refused := func(what string, err error) {
				t.Helper()
				if err == nil || !strings.Contains(err.Error(), "does not name it as a checkout") {
					t.Errorf("%s = %v, want it refused", what, err)
				}
			}
			checkouts, err := svc.ListCheckouts(t.Context(), api.PathOptions{Path: repo})
			refused("ListCheckouts", err)
			if len(checkouts) != 0 {
				t.Errorf("ListCheckouts = %+v, want none", checkouts)
			}
			branches, err := svc.ListBranches(t.Context(), api.PathOptions{Path: repo})
			refused("ListBranches", err)
			if len(branches.Worktrees) != 0 {
				t.Errorf("ListBranches offers %+v, want none", branches.Worktrees)
			}
			_, err = svc.CreateWorktree(t.Context(), api.CreateWorktreeOptions{ProjectPath: repo, ProjectID: "proj", Name: "fresh", Base: "main"})
			refused("CreateWorktree", err)
			if branchExists(other, "fresh") {
				t.Error("the refused worktree left a branch in the other repository")
			}
			if common, err := OwnCommonDir(repo); err == nil {
				t.Errorf("OwnCommonDir = %q, want it refused", common)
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
		"of a submodule": func(t *testing.T) (string, string) {
			_, git := initRepo(t)
			source, _ := initRepo(t)
			wt := outside(t)
			git("-c", "protocol.file.allow=always", "submodule", "add", "-q", source, "sub")
			sub := filepath.Join(strings.TrimSpace(git("rev-parse", "--show-toplevel")), "sub")
			gitIn(t, sub)("worktree", "add", "-b", "feature", wt)
			return sub, wt
		},
		"of a project in a directory of the repository": func(t *testing.T) (string, string) {
			repo, git := initRepo(t)
			project, wt := filepath.Join(repo, "packages", "app"), outside(t)
			if err := os.MkdirAll(project, 0o755); err != nil {
				t.Fatal(err)
			}
			git("worktree", "add", "-b", "feature", wt)
			return project, wt
		},
		"of a project linked by relative paths": func(t *testing.T) (string, string) {
			repo, git := initRepo(t)
			project := filepath.Join(repo, "project")
			if _, ok := gitQuiet(repo, "worktree", "add", "--relative-paths", "-b", "own", project); !ok {
				t.Skip("this git links worktrees by absolute paths only")
			}
			wt := outside(t)
			git("worktree", "add", "-b", "feature", wt)
			return project, wt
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
