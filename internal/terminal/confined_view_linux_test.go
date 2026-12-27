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
	"github.com/lichdotdev/lich/internal/project"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/scope"
	"github.com/lichdotdev/lich/testexec"
)

// A session in the sandbox whose checkout is the home: what the sandbox hides
// there stays hidden from it in what lich reads for it, whatever it renames.
func TestAConfinedSessionSeesNothingHiddenThroughLich(t *testing.T) {
	for _, provider := range providers.Registry {
		for _, mode := range []string{api.ViewTerminal, api.ViewChat} {
			t.Run(provider.ID+"/"+mode, func(t *testing.T) {
				home := checkoutHome(t)
				note := filepath.Join(home, ".config", "lich", "note.txt")
				open := filepath.Join(home, ".config", "open.txt")
				if err := os.MkdirAll(filepath.Dir(note), 0o700); err != nil {
					t.Fatal(err)
				}
				for _, path := range []string{note, open} {
					if err := os.WriteFile(path, []byte("invented\n"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				bin := filepath.Join(t.TempDir(), "agent")
				if err := testexec.WriteFile(bin, []byte("#!/bin/sh\n[ \"$1\" = --version ] || : > \"$HOME/up\"\nexec sleep 30\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				svc := New(stubBins{bin: bin, sandboxOn: true}, nil, events.New())
				if _, ok, err := svc.ConfinedView(home); ok || err != nil {
					t.Fatalf("with no session: ok = %v, err = %v", ok, err)
				}
				opts := api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: home, Kind: provider.ID, Cols: 80, Rows: 24}
				if mode == api.ViewChat {
					p, err := svc.StartChat(t.Context(), opts, ChatLaunch{})
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(p.Close)
				} else {
					if _, err := svc.Start(t.Context(), opts); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })
				}
				// Written by the agent alone: some providers are asked their
				// --version before the spawn, outside the sandbox.
				waitFor(t, func() bool {
					_, err := os.Stat(filepath.Join(home, "up"))
					return err == nil
				}, "the agent never started")
				proj := project.New(nil)
				proj.SetSessionCheckout(func(string) string { return home })
				proj.SetConfinedView(svc.ConfinedView)
				show := func(rel string, line int) error {
					_, err := proj.ShowCode(scope.With(t.Context(), "s1"), api.ShowCodeOptions{ID: "s1", Path: rel, Line: line})
					return err
				}

				config := ".config"
				for range 2 {
					view, ok, err := svc.ConfinedView(home)
					if err != nil || !ok {
						t.Fatalf("ConfinedView: ok = %v, err = %v", ok, err)
					}
					if _, err := view.Open(config + "/lich/note.txt"); !errors.Is(err, fs.ErrNotExist) {
						t.Errorf("%s/lich/note.txt: err = %v, want it missing", config, err)
					}
					if text, err := fs.ReadFile(view, config+"/open.txt"); err != nil || string(text) != "invented\n" {
						t.Errorf("%s/open.txt = %q, %v", config, text, err)
					}
					_ = view.Close()
					for _, name := range []string{"note.txt", "absent"} {
						for _, line := range []int{1, 99} {
							rel := config + "/lich/" + name
							if err := show(rel, line); err == nil || err.Error() != "no such file in this checkout: "+rel {
								t.Errorf("ShowCode(%s, %d): err = %v, want it missing", rel, line, err)
							}
						}
					}
					if err := show(config+"/open.txt", 1); err != nil {
						t.Errorf("ShowCode beside the hidden folder: %v", err)
					}
					if !svc.HoldsHidden("s1") {
						t.Error("the checkout no longer holds what the sandbox hides")
					}
					if config == ".config" {
						if err := os.Rename(filepath.Join(home, config), filepath.Join(home, "moved")); err != nil {
							t.Fatal(err)
						}
					}
					config = "moved"
				}
				if _, ok, err := svc.ConfinedView(filepath.Join(home, "src")); !ok || !errors.Is(err, errOtherCheckout) {
					t.Errorf("a folder no session was started in: ok = %v, err = %v", ok, err)
				}
			})
		}
	}
}
