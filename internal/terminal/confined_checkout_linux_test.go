//go:build linux

package terminal

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/sandbox"
	"github.com/lichdotdev/lich/testexec"
)

// A confined session keeps the directory it was started in, not only its path,
// so what lich writes there for it lands in no other.
func TestAConfinedSessionRemembersTheDirectoryItStartedIn(t *testing.T) {
	for _, provider := range providers.Registry {
		for _, mode := range []string{api.ViewTerminal, api.ViewChat} {
			for _, confined := range []bool{true, false} {
				name := provider.ID + "/" + mode
				if !confined {
					name += "/unconfined"
				}
				t.Run(name, func(t *testing.T) {
					home := checkoutHome(t)
					cwd := filepath.Join(home, "opened")
					if err := os.Symlink(filepath.Join(home, "src", "wt"), cwd); err != nil {
						t.Fatal(err)
					}
					bin := filepath.Join(t.TempDir(), "agent")
					if err := testexec.WriteFile(bin, []byte("#!/bin/sh\nexec sleep 30\n"), 0o755); err != nil {
						t.Fatal(err)
					}
					svc := New(stubBins{bin: bin, sandboxOn: confined}, nil, events.New())
					opts := api.StartOptions{ID: "s1", ProjectID: "p1", Cwd: cwd, Kind: provider.ID, Cols: 80, Rows: 24}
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

					dir, born := svc.ConfinedCheckout("s1")
					if !confined {
						if born != nil {
							t.Errorf("an unconfined session kept %v", born)
						}
						return
					}
					if dir != cwd || born == nil {
						t.Fatalf("ConfinedCheckout = %q, %v, want %q and its directory", dir, born, cwd)
					}
					root, err := sandbox.OpenSame(dir, born)
					if err != nil {
						t.Fatalf("the checkout it was opened by a link: %v", err)
					}
					_ = root.Close()
					if err := os.Remove(cwd); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(filepath.Join(home, "src", "other"), cwd); err != nil {
						t.Fatal(err)
					}
					if _, err := sandbox.OpenSame(dir, born); !errors.Is(err, sandbox.ErrOtherDir) {
						t.Errorf("err = %v, want another directory refused", err)
					}
				})
			}
		}
	}
}
