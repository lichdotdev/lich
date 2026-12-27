//go:build linux || darwin

package terminal

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/project"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/sandbox"
	"github.com/lichdotdev/lich/testexec"
)

// withSandbox puts a stand-in for bubblewrap on a machine that has none: it
// runs the command and confines nothing, which is enough to tell a spawn that
// was refused from one that was not.
func withSandbox(t *testing.T) {
	t.Helper()
	if sandbox.Available() {
		return
	}
	dir := t.TempDir()
	// After the separator come lich's check of the sandbox, which there is
	// none of here, and then the command.
	script := "#!/bin/sh\nwhile [ \"$1\" != -- ]; do shift; done\nshift 4\nexec \"$@\"\n"
	if err := testexec.WriteFile(filepath.Join(dir, "bwrap"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if !sandbox.Available() {
		t.Skip("no sandbox backend on this machine")
	}
}

// checkouts is a home with lich's directories and a repository whose branches
// each have a checkout, by branch name.
func checkouts(t *testing.T) map[string]string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	logins := filepath.Join(home, ".config", "lich", "browser")
	repo := filepath.Join(home, "src", "repo")
	for _, dir := range []string{logins, repo} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=a", "-c", "user.email=a@example.com"}, args...)...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "x")
	git("worktree", "add", "-q", "-b", "ordinary", filepath.Join(home, ".local", "share", "lich", "worktrees", "p1", "ordinary"))
	git("worktree", "add", "-q", "-b", "moved", filepath.Join(home, "src", "moved"))
	if err := os.WriteFile(filepath.Join(repo, ".git", "worktrees", "moved", "gitdir"), []byte(filepath.Join(logins, ".git")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(repo, "linked")
	if err := os.Symlink(logins, linked); err != nil {
		t.Fatal(err)
	}
	found, err := project.New(nil).ListCheckouts(t.Context(), api.PathOptions{Path: repo})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{"linked": linked}
	for _, wt := range found {
		out[wt.Name] = wt.Path
	}
	if out["moved"] != "" || out["ordinary"] == "" {
		t.Fatalf("checkouts = %v", out)
	}
	// The listing leaves it out, and a session row may still name it.
	out["moved"] = logins
	return out
}

// Every way a confined session starts, opened, resumed, restarted, in its
// terminal or as a chat, comes through one of these two.
func TestAConfinedSessionIsRefusedInsideLichsConfigDirectory(t *testing.T) {
	withSandbox(t)
	dirs := checkouts(t)
	bin := chatEchoBin(t)
	for _, provider := range providers.Registry {
		for branch, refused := range map[string]bool{"moved": true, "linked": true, "ordinary": false} {
			for _, mode := range []string{api.ViewChat, api.ViewTerminal} {
				for _, confined := range []bool{true, false} {
					if !confined && !refused {
						continue
					}
					name := provider.ID + "/" + branch + "/" + mode
					if !confined {
						name += "/unconfined"
					}
					t.Run(name, func(t *testing.T) {
						svc := New(stubBins{bin: bin, sandboxOn: confined}, nil, events.New())
						opts := api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: dirs[branch], Kind: provider.ID, Cols: 80, Rows: 24}
						var err error
						if mode == api.ViewChat {
							var p *ChatProcess
							if p, err = svc.StartChat(t.Context(), opts, ChatLaunch{}); err == nil {
								p.Close()
							}
						} else if _, err = svc.Start(t.Context(), opts); err == nil {
							_, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"})
						}
						if refused && confined {
							if !errors.Is(err, sandbox.ErrLichDir) {
								t.Fatalf("err = %v, want the session refused", err)
							}
							return
						}
						if err != nil {
							t.Fatal(err)
						}
					})
				}
			}
		}
	}
}

func TestAConfinedSessionIsRefusedAnotherRepositorysGitDirectory(t *testing.T) {
	withSandbox(t)
	home, repo, other := t.TempDir(), t.TempDir(), t.TempDir()
	for _, dir := range []string{repo, other} {
		if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
			t.Fatalf("git init: %v\n%s", err, out)
		}
	}
	for _, provider := range providers.Registry {
		spec := ptySpec{bin: "/bin/sh", dir: repo}
		if _, _, err := wrapSandbox(spec, provider.ID, home, nil, nil, "", true, sandboxCreds{}); err != nil {
			t.Fatalf("%s: its own repository was refused: %v", provider.ID, err)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "commondir"), []byte(filepath.Join(other, ".git")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, provider := range providers.Registry {
		spec := ptySpec{bin: "/bin/sh", dir: repo}
		got, _, err := wrapSandbox(spec, provider.ID, home, nil, nil, "", true, sandboxCreds{})
		if err == nil {
			t.Errorf("%s: started as %v, want it refused", provider.ID, got.args)
		}
	}
}
