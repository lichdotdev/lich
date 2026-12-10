//go:build !windows

package terminal

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lichdotdev/lich/internal/claudeprofile"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
)

func TestPrintCommand(t *testing.T) {
	profileMachine(t)
	p, err := claudeprofile.Create("Work")
	if err != nil {
		t.Fatal(err)
	}
	bin, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	env := []string{"LICH_PORT=1", "LICH_TOKEN=secret", "LICH_SESSION_ID=s0", "KEEP=1"}
	svc := New(stubBins{bin: bin, profile: p.Slug}, env, events.New())
	cwd := t.TempDir()
	for _, tc := range []struct {
		name, session string
		wantProfile   bool
	}{
		{"no session runs on Personal", "", false},
		{"a session's profile", "s1", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd, err := svc.PrintCommand(context.Background(), tc.session, providers.Claude, "", cwd, "-p")
			if err != nil {
				t.Fatal(err)
			}
			if cmd.WaitDelay != printWaitDelay {
				t.Errorf("WaitDelay = %s, want %s: a killed call would wait on its children's pipes", cmd.WaitDelay, printWaitDelay)
			}
			if cmd.Dir != cwd || cmd.Args[len(cmd.Args)-1] != "-p" {
				t.Errorf("dir %q, args %q", cmd.Dir, cmd.Args)
			}
			if !slices.Contains(cmd.Env, "KEEP=1") {
				t.Errorf("env lost the base: %q", cmd.Env)
			}
			if slices.ContainsFunc(cmd.Env, hookVariable) {
				t.Errorf("env keeps what a hook reads: %q", cmd.Env)
			}
			if got := slices.Contains(cmd.Env, "CLAUDE_CONFIG_DIR="+p.Dir); got != tc.wantProfile {
				t.Errorf("on the profile = %v, want %v: %q", got, tc.wantProfile, cmd.Env)
			}
		})
	}
}

func TestPrintCommandWithNoBinary(t *testing.T) {
	svc := New(stubBins{bin: filepath.Join(t.TempDir(), "missing")}, nil, events.New())
	if _, err := svc.PrintCommand(context.Background(), "", providers.Claude, "", t.TempDir()); err == nil {
		t.Error("a missing binary made a command")
	}
}
