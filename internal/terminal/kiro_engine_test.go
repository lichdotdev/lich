//go:build !windows

package terminal

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/testexec"
)

// fakeVersionedBin is a provider CLI that runs version for --version and, for
// anything else, writes its argv one per line to the returned path.
func fakeVersionedBin(t *testing.T, version string) (bin, argv string) {
	t.Helper()
	dir := t.TempDir()
	bin, argv = filepath.Join(dir, "fake-cli"), filepath.Join(dir, "argv")
	script := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = --version ]; then %s; exit; fi\nprintf '%%s\\n' \"$@\" > '%s.tmp' && mv '%s.tmp' '%s'\n",
		version, argv, argv, argv)
	if err := testexec.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, argv
}

func spawnedArgv(t *testing.T, path string) []string {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if body, err := os.ReadFile(path); err == nil {
			return strings.Split(strings.TrimSuffix(string(body), "\n"), "\n")
		}
	}
	t.Fatal("the provider was never spawned")
	return nil
}

func spawnAs(t *testing.T, svc *Service, chat bool, opts api.StartOptions) {
	t.Helper()
	if chat {
		p, err := svc.StartChat(t.Context(), opts, ChatLaunch{})
		if err != nil {
			t.Fatalf("StartChat: %v", err)
		}
		t.Cleanup(p.Close)
		return
	}
	if _, err := svc.Start(t.Context(), opts); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _, _ = svc.Close(context.Background(), api.SessionIDOptions{ID: opts.ID}) })
}

// TestKiro3StaysOnTheV2Engine: 3.x opens on its V3 engine unless the spawn
// names another, and lich reads only the V2 engine's conversations. A version
// below 3.0, or one that cannot be told, keeps the argv it always had.
func TestKiro3StaysOnTheV2Engine(t *testing.T) {
	home := t.TempDir()
	t.Setenv("KIRO_HOME", home)
	if err := os.Mkdir(filepath.Join(home, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "agents", "lich.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	versions := []struct {
		name, version string
		pinned        bool
	}{
		{"2.21.0", "echo 'kiro-cli 2.21.0'", false},
		{"3.0.0", "echo 'kiro-cli 3.0.0'", true},
		{"3.10.2", "echo 'kiro-cli 3.10.2'", true},
		{"unreadable", "echo 'kiro-cli nightly'", false},
		{"refused", "exit 1", false},
	}
	modes := []struct {
		name, resume string
		chat         bool
		subcommand   string
		pin, rest    []string
	}{
		{"terminal new", "", false, "chat", []string{"--v2"},
			[]string{"--agent", "lich", "--trust-all-tools", "--model", "m1", "--effort", "high"}},
		{"terminal resumed", "conv-1", false, "chat", []string{"--v2"},
			[]string{"--agent", "lich", "--resume-id", "conv-1", "--trust-all-tools"}},
		{"chat new", "", true, "acp", []string{"--agent-engine", "v2"},
			[]string{"--agent", "lich", "--trust-all-tools", "--model", "m1", "--effort", "high"}},
		{"chat resumed", "conv-1", true, "acp", []string{"--agent-engine", "v2"},
			[]string{"--agent", "lich", "--trust-all-tools"}},
	}
	for _, v := range versions {
		for _, m := range modes {
			t.Run(v.name+"/"+m.name, func(t *testing.T) {
				bin, argv := fakeVersionedBin(t, v.version)
				svc := New(stubBins{bin: bin, model: "m1", effort: "high", skipPerms: true}, nil, events.New())
				spawnAs(t, svc, m.chat, api.StartOptions{ID: "s1", Cwd: t.TempDir(), Kind: providers.Kiro, Resume: m.resume, Cols: 80, Rows: 24})
				want := []string{m.subcommand}
				if v.pinned {
					want = append(want, m.pin...)
				}
				want = append(want, m.rest...)
				if got := spawnedArgv(t, argv); !slices.Equal(got, want) {
					t.Errorf("argv = %v, want %v", got, want)
				}
			})
		}
	}
}

// TestOnlyKiroIsPinnedToAnEngine: the flags would kill any other provider's
// spawn, whatever version it is on.
func TestOnlyKiroIsPinnedToAnEngine(t *testing.T) {
	for _, p := range providers.Registry {
		if p.ID == providers.Kiro {
			continue
		}
		for _, chat := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/chat=%v", p.ID, chat), func(t *testing.T) {
				home := t.TempDir()
				t.Setenv("HOME", home)
				t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
				t.Setenv("CODEX_HOME", filepath.Join(home, "codex"))
				bin, argv := fakeVersionedBin(t, "echo 3.10.2")
				svc := New(stubBins{bin: bin}, nil, events.New())
				// Already checked, so a Codex terminal's hook check does not run
				// this binary too and leave its own argv in place of the session's.
				svc.ReportCodexHook("s0", "")
				spawnAs(t, svc, chat, api.StartOptions{ID: "s1", Cwd: t.TempDir(), Kind: p.ID, Cols: 80, Rows: 24})
				got := spawnedArgv(t, argv)
				if slices.Contains(got, "--v2") || slices.Contains(got, "--agent-engine") {
					t.Errorf("argv = %v, want no engine flag", got)
				}
			})
		}
	}
}
