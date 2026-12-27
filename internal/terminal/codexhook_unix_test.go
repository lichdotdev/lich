//go:build !windows

package terminal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/testexec"
)

// The first report of a run is the one told, and only when Codex skips the
// hook; a chat and a terminal session racing to report tell the window once.
func TestReportCodexHookTellsTheWindowOnce(t *testing.T) {
	for _, c := range []struct {
		trust string
		want  int
	}{{"", 0}, {api.HookModified, 1}} {
		hub := events.New()
		var mu sync.Mutex
		told := 0
		hub.Observe(func(name string, _ any) {
			if name == api.CodexHookUntrustedEvent.Name {
				mu.Lock()
				told++
				mu.Unlock()
			}
		})
		svc := New(stubBins{}, nil, hub)
		svc.ReportCodexHook("s1", c.trust)
		svc.ReportCodexHook("s2", api.HookUntrusted)
		if !svc.CodexHookChecked() || told != c.want {
			t.Errorf("first trust %q: checked %v, told %d, want %d", c.trust, svc.CodexHookChecked(), told, c.want)
		}
	}
}

// hungCodex starts Codex terminal sessions on a fake whose app-server never
// answers and leaves a child holding its stdout, and whose TUI exits on the
// first line typed. check waits for the next app-server and returns its pid.
func hungCodex(t *testing.T) (svc *Service, start func(), check func() int) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	bin, pids := filepath.Join(dir, "codex"), filepath.Join(dir, "pids")
	script := fmt.Sprintf("#!/bin/sh\nfor a; do last=$a; done\nif [ \"$last\" = app-server ]; then sleep 600 & echo \"$$ $!\" > '%s.tmp' && mv '%s.tmp' '%s'; wait; fi\nread line\n", pids, pids, pids)
	if err := testexec.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	svc = New(stubBins{bin: bin}, nil, events.New())
	cwd := t.TempDir()
	start = func() {
		t.Helper()
		if _, err := svc.Start(t.Context(), api.StartOptions{ID: "s1", Cwd: cwd, Kind: providers.Codex, Cols: 80, Rows: 24}); err != nil {
			t.Fatalf("Start: %v", err)
		}
		t.Cleanup(func() { _, _ = svc.Close(context.Background(), api.SessionIDOptions{ID: "s1"}) })
	}
	check = func() (server int) {
		t.Helper()
		var child int
		waitFor(t, func() bool {
			body, err := os.ReadFile(pids)
			if err != nil {
				return false
			}
			f := strings.Fields(string(body))
			server, _ = strconv.Atoi(f[0])
			child, _ = strconv.Atoi(f[1])
			return os.Remove(pids) == nil
		}, "the hook check's app-server")
		t.Cleanup(func() { _ = syscall.Kill(child, syscall.SIGKILL) })
		return server
	}
	return svc, start, check
}

func running(pid int) bool { return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }

// Close ends the hook check it outlived before, without waiting out the
// app-server's limit, and a check it cancelled leaves the next session to check.
func TestCloseEndsTheCodexHookCheck(t *testing.T) {
	svc, start, check := hungCodex(t)
	for range 2 {
		start()
		server := check()
		began := time.Now()
		if _, err := svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if took := time.Since(began); took > 5*time.Second {
			t.Errorf("Close took %v", took)
		}
		if running(server) {
			t.Errorf("app-server %d outlived Close", server)
		}
		if svc.CodexHookChecked() {
			t.Error("a cancelled check marked the hook as checked")
		}
	}
}

func TestExitedCodexSessionEndsItsHookCheck(t *testing.T) {
	svc, start, check := hungCodex(t)
	start()
	server := check()
	if err := svc.writeBytes("s1", []byte("\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	waitFor(t, func() bool { return !running(server) }, "the app-server to end with its session")
}
