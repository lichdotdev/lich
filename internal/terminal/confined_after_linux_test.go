//go:build linux

package terminal

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/sandbox"
	"github.com/lichdotdev/lich/testexec"
)

// viewRig is a service whose agents do nothing, on a home that holds a file of
// lich's own and no worktrees folder yet.
func viewRig(t *testing.T) (svc *Service, home string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	writeInvented(t, filepath.Join(home, ".config", "lich", "note.txt"))
	bin := filepath.Join(t.TempDir(), "agent")
	if err := testexec.WriteFile(bin, []byte("#!/bin/sh\nexec cat >/dev/null\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return New(stubBins{bin: bin, sandboxOn: true}, nil, events.New()), home
}

func writeInvented(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("invented\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// startIn starts session s1 in dir and returns what ends its process.
func startIn(t *testing.T, svc *Service, kind, mode, dir string) (stop func()) {
	t.Helper()
	opts := api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: dir, Kind: kind, Cols: 80, Rows: 24}
	if mode == api.ViewChat {
		p, err := svc.StartChat(t.Context(), opts, ChatLaunch{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Close)
		return p.Close
	}
	if _, err := svc.Start(t.Context(), opts); err != nil {
		t.Fatal(err)
	}
	stop = func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) }
	t.Cleanup(stop)
	return stop
}

func wantMissing(t *testing.T, svc *Service, dir, name string) {
	t.Helper()
	view, ok, err := svc.ConfinedView(dir)
	if err != nil || !ok {
		t.Errorf("ConfinedView: ok = %v, err = %v, want the checkout without what is hidden", ok, err)
		return
	}
	defer func() { _ = view.Close() }()
	if _, err := view.Open(name); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s: err = %v, want it missing", name, err)
	}
}

func TestWhatWasHiddenStaysHiddenOnceTheSessionEnds(t *testing.T) {
	for _, provider := range providers.Registry {
		for _, mode := range []string{api.ViewTerminal, api.ViewChat} {
			t.Run(provider.ID+"/"+mode, func(t *testing.T) {
				svc, home := viewRig(t)
				stop := startIn(t, svc, provider.ID, mode, home)
				wantMissing(t, svc, home, ".config/lich/note.txt")
				stop()
				waitFor(t, func() bool { return svc.spawnOf("s1").kind == "" }, "the session never ended")
				wantMissing(t, svc, home, ".config/lich/note.txt")
				if err := os.Rename(filepath.Join(home, ".config"), filepath.Join(home, "moved")); err != nil {
					t.Fatal(err)
				}
				wantMissing(t, svc, home, "moved/lich/note.txt")
			})
		}
	}
}

func TestAFolderMadeAfterTheSessionStartedIsHiddenToo(t *testing.T) {
	svc, home := viewRig(t)
	startIn(t, svc, providers.Claude, api.ViewTerminal, home)
	writeInvented(t, filepath.Join(home, ".local", "share", "lich", "worktrees", "p", "wt", "note.txt"))
	wantMissing(t, svc, home, ".local/share/lich/worktrees/p/wt/note.txt")
	if err := os.Rename(filepath.Join(home, ".local"), filepath.Join(home, "moved")); err != nil {
		t.Fatal(err)
	}
	wantMissing(t, svc, home, "moved/share/lich/worktrees/p/wt/note.txt")
}

func TestAHiddenFolderThatCannotBeReadRefusesTheView(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	svc, home := viewRig(t)
	startIn(t, svc, providers.Claude, api.ViewTerminal, home)
	trees := filepath.Join(home, ".local", "share", "lich", "worktrees")
	writeInvented(t, filepath.Join(trees, "p", "wt", "note.txt"))
	if err := os.Chmod(trees, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(trees, 0o700) })
	if view, ok, err := svc.ConfinedView(home); !ok || err == nil {
		t.Errorf("ConfinedView = %v, %v, %v, want a refusal", view, ok, err)
	}
}

// A session set to run confined opens unconfined where the machine has no
// sandbox, and hides nothing from anybody.
func TestASessionOpenedWithoutASandboxHidesNothing(t *testing.T) {
	for _, provider := range providers.Registry {
		for _, mode := range []string{api.ViewTerminal, api.ViewChat} {
			t.Run(provider.ID+"/"+mode, func(t *testing.T) {
				svc, home := viewRig(t)
				path := t.TempDir()
				for _, tool := range []string{"sh", "cat", "git"} {
					if err := os.Symlink(filepath.Join("/usr/bin", tool), filepath.Join(path, tool)); err != nil {
						t.Fatal(err)
					}
				}
				t.Setenv("PATH", path)
				if sandbox.Available() {
					t.Fatal("the rig still finds a sandbox")
				}
				startIn(t, svc, provider.ID, mode, home)
				if view, ok, err := svc.ConfinedView(home); ok || err != nil {
					t.Errorf("ConfinedView = %v, %v, %v, want no session confined", view, ok, err)
				}
				if dir, born := svc.ConfinedCheckout("s1"); dir != home || born == nil {
					t.Errorf("ConfinedCheckout = %q, %v, want its checkout still known", dir, born)
				}
			})
		}
	}
}
