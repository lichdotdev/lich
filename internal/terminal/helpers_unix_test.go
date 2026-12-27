//go:build !windows

package terminal

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/testexec"
)

// Close leaves nothing lich ran beside the session behind, the binary under an
// npm shim included: it is a child of the process lich started, it outlasts its
// stdin a moment, and a kill of the shim alone orphans it.
func TestCloseEndsWhatRanBesideTheSession(t *testing.T) {
	for _, p := range providers.Registry {
		t.Run(p.ID, func(t *testing.T) {
			home, dir := t.TempDir(), t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
			t.Setenv("CODEX_HOME", filepath.Join(home, "codex"))
			bin, tui := filepath.Join(dir, "shim"), filepath.Join(dir, "tui")
			script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = --version ]; then echo 1.0.0; exit; fi
if [ -t 0 ]; then : > '%s'; exec cat; fi
sh -c 'echo $$ > "$0.tmp"; mv "$0.tmp" "$0.pid"; cat >/dev/null; sleep 0.3' '%s'/$$
exit
`, tui, dir)
			if err := testexec.WriteFile(bin, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			svc := New(stubBins{bin: bin}, nil, events.New())
			spawnAs(t, svc, false, api.StartOptions{ID: "s1", Cwd: t.TempDir(), Kind: p.ID, Cols: 80, Rows: 24})
			beside := func() []string {
				found, err := filepath.Glob(filepath.Join(dir, "*.pid"))
				if err != nil {
					t.Fatal(err)
				}
				return found
			}
			waitFor(t, func() bool {
				_, err := os.Stat(tui)
				return err == nil && (p.ID != providers.Codex || len(beside()) == 1)
			}, "the session and what runs beside it")
			if _, err := svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
				t.Fatalf("Close: %v", err)
			}
			for _, file := range beside() {
				body, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				pid, err := strconv.Atoi(strings.TrimSpace(string(body)))
				if err != nil {
					t.Fatal(err)
				}
				if running(pid) {
					t.Errorf("process %d outlived Close", pid)
				}
			}
		})
	}
}
