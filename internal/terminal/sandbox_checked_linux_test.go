//go:build linux

package terminal

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/testexec"
)

// bwrapAfter puts a bubblewrap first on PATH that runs change before the real
// one starts, which is after lich checked the checkout. Where there is none
// it runs lich's own check with nothing mounted: the command after it runs or
// not by the checkout alone. What it starts has inSandbox set, which the
// commands lich asks an agent's CLI outside the sandbox do not.
func bwrapAfter(t *testing.T, change string) {
	t.Helper()
	run := "while [ \"$2\" != /.lich-sandbox ] || [ \"$3\" != -- ]; do shift; done\nself=$1\nshift 4\nexec \"$self\" \"$@\"\n"
	if path, err := exec.LookPath("bwrap"); err == nil {
		run = fmt.Sprintf("exec %q \"$@\"\n", path)
	}
	dir := t.TempDir()
	if err := testexec.WriteFile(filepath.Join(dir, "bwrap"), []byte("#!/bin/sh\nexport "+inSandbox+"=1\n"+change+"\n"+run), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

const inSandbox = "LICH_TEST_IN_SANDBOX"

// startAndWait runs one session to its end, in its terminal or as a chat.
func startAndWait(t *testing.T, kind, mode, bin, cwd string) {
	t.Helper()
	svc := New(stubBins{bin: bin, sandboxOn: true}, nil, events.New())
	opts := api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: cwd, Kind: kind, Cols: 80, Rows: 24}
	if mode == api.ViewChat {
		p, err := svc.StartChat(t.Context(), opts, ChatLaunch{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Close)
		select {
		case <-p.Done():
		case <-time.After(10 * time.Second):
			t.Fatal("the chat did not end")
		}
		return
	}
	if _, err := svc.Start(t.Context(), opts); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })
	waitFor(t, func() bool { return svc.kindOf("s1") == "" }, "the session to end")
}

func TestASessionRunsOnlyInTheCheckoutLichChecked(t *testing.T) {
	for _, tc := range []struct {
		name, checkout string
		// moved is replaced by to once lich checked the checkout, "" for none.
		moved, to string
		runs      bool
	}{
		{name: "an ordinary checkout", checkout: "src/repo", runs: true},
		{name: "a worktree of lich's", checkout: ".local/share/lich/worktrees/p1/wt", runs: true},
		{name: "another checkout", checkout: "src/wt", moved: "src/wt", to: "src/other"},
		{name: "another common git directory", checkout: "src/wt", moved: "src/repo/.git", to: "src/other/.git"},
		{name: "lich's directory", checkout: "src/wt", moved: "src/wt", to: ".config/lich/browser"},
		{name: "lich's directory, for the common git one", checkout: "src/wt", moved: "src/repo/.git", to: ".config/lich/browser"},
	} {
		for _, provider := range providers.Registry {
			for _, mode := range []string{api.ViewTerminal, api.ViewChat} {
				t.Run(tc.name+"/"+provider.ID+"/"+mode, func(t *testing.T) {
					home := checkoutHome(t)
					at := func(path string) string { return filepath.Join(home, path) }
					if _, err := exec.LookPath("bwrap"); err == nil || !tc.runs {
						// With no mounts nothing hides it, and nothing would run.
						if err := os.MkdirAll(at(".config/lich/browser"), 0o700); err != nil {
							t.Fatal(err)
						}
					}
					change := ""
					if tc.moved != "" {
						change = fmt.Sprintf("mv %q %q && ln -s %q %q", at(tc.moved), at(tc.moved)+".was", at(tc.to), at(tc.moved))
					}
					bwrapAfter(t, change)
					ran := at(".cache/ran")
					agent := filepath.Join(t.TempDir(), "agent")
					if err := testexec.WriteFile(agent, []byte(fmt.Sprintf("#!/bin/sh\n[ -z \"$%s\" ] || echo ran > %q\n", inSandbox, ran)), 0o755); err != nil {
						t.Fatal(err)
					}
					startAndWait(t, provider.ID, mode, agent, at(tc.checkout))
					if _, err := os.Stat(ran); (err == nil) != tc.runs {
						t.Fatalf("the agent ran: %v, want %v", err == nil, tc.runs)
					}
				})
			}
		}
	}
}

// checkoutHome is a home with two repositories, a worktree of the first
// beside it and one where lich puts its own.
func checkoutHome(t *testing.T) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	for _, dir := range []string{".cache", "src/repo", "src/other"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"-C", "src/other", "init", "-q"},
		{"-C", "src/repo", "init", "-q"},
		{"-C", "src/repo", "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-q", "--allow-empty", "-m", "x"},
		{"-C", "src/repo", "worktree", "add", "-q", "-b", "one", filepath.Join(home, "src/wt")},
		{"-C", "src/repo", "worktree", "add", "-q", "-b", "two", filepath.Join(home, ".local/share/lich/worktrees/p1/wt")},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = home
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return home
}
