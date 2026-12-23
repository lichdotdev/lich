package spawn

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/internal/project"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/scope"
	"github.com/lichdotdev/lich/internal/store"
)

func TestAConfinedSessionOpensNoForgedWorktree(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo, private := t.TempDir(), t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=a", "-c", "user.email=a@example.com"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "x")
	linked := filepath.Join(t.TempDir(), "linked")
	git("worktree", "add", "-q", "-b", "linked", linked)
	git("worktree", "add", "-q", "-b", "tmp", filepath.Join(t.TempDir(), "tmp"))
	entry := filepath.Join(repo, ".git", "worktrees", "tmp")
	for name, content := range map[string]string{"gitdir": filepath.ToSlash(filepath.Join(private, ".git")), "HEAD": "ref: refs/heads/evil"} {
		if err := os.WriteFile(filepath.Join(entry, name), []byte(content+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for _, p := range providers.Registry {
		sessions := &fakeSessions{projects: []store.Project{{
			ID: "p1", Name: "proj", Path: repo, Sessions: []store.Session{{ID: "s1", Label: "S", Kind: p.ID}},
		}}}
		term := &fakeTerminal{}
		svc := New(sessions, project.New(nil), term, &fakeEvents{})
		ctx := scope.With(t.Context(), "s1")
		for way, open := range map[string]func(worktree string) (Session, error){
			"open": func(wt string) (Session, error) { return svc.Open(ctx, OpenOptions{From: "s1", Worktree: wt}) },
			"subagent": func(wt string) (Session, error) {
				return svc.OpenSubagent(ctx, OpenSubagentOptions{From: "s1", Worktree: wt})
			},
		} {
			t.Run(p.ID+"/"+way, func(t *testing.T) {
				term.spawns = nil
				if _, err := open("evil"); err == nil || !strings.Contains(err.Error(), "not a worktree of this repository") {
					t.Errorf("err = %v, want the forged worktree refused", err)
				}
				if len(term.spawns) != 0 {
					t.Fatalf("a session started in %s", term.spawns[0].cwd)
				}
				if out := git("branch", "--list", "evil"); out != "" {
					t.Errorf("the refused name became a branch: %s", out)
				}
				if _, err := open("linked"); err != nil {
					t.Fatalf("the linked worktree was refused: %v", err)
				}
				if got, _ := os.Stat(term.spawns[0].cwd); !sameDir(t, got, linked) {
					t.Errorf("opened %s, want %s", term.spawns[0].cwd, linked)
				}
			})
		}
		listed, err := svc.Worktrees(ctx, WorktreesOptions{From: "s1"})
		if err != nil {
			t.Fatal(err)
		}
		if len(listed) != 1 || listed[0].Name != "linked" {
			t.Errorf("%s: Worktrees = %+v, want the linked one alone", p.ID, listed)
		}
	}
}

func sameDir(t *testing.T, got os.FileInfo, path string) bool {
	t.Helper()
	want, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return os.SameFile(got, want)
}

func TestAConfinedSessionOpensNoCheckoutOfARedirectedProject(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	repo, other := t.TempDir(), t.TempDir()
	for dir, branch := range map[string]string{repo: "main", other: "theirs"} {
		for _, args := range [][]string{
			{"init", "-q", "-b", branch},
			{"-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-q", "--allow-empty", "-m", "x"},
		} {
			if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "commondir"), []byte(filepath.Join(other, ".git")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range providers.Registry {
		sessions := &fakeSessions{projects: []store.Project{{
			ID: "p1", Name: "proj", Path: repo, Sessions: []store.Session{{ID: "s1", Label: "S", Kind: p.ID}},
		}}}
		term := &fakeTerminal{}
		svc := New(sessions, project.New(nil), term, &fakeEvents{})
		ctx := scope.With(t.Context(), "s1")
		_, opened := svc.Open(ctx, OpenOptions{From: "s1", Worktree: "theirs"})
		_, subagent := svc.OpenSubagent(ctx, OpenSubagentOptions{From: "s1", Worktree: "theirs"})
		for way, err := range map[string]error{"open": opened, "subagent": subagent} {
			if err == nil || !strings.Contains(err.Error(), "does not name it as a checkout") {
				t.Errorf("%s/%s: err = %v, want the project refused", p.ID, way, err)
			}
		}
		if len(term.spawns) != 0 {
			t.Errorf("%s: a session started in %s", p.ID, term.spawns[0].cwd)
		}
	}
}
