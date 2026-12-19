package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/godemirror/lsp"
)

func TestStartLSPEmptyCommand(t *testing.T) {
	c, p, err := startLSP(context.Background(), lsp.Config{})
	if err == nil || c != nil || p != nil {
		t.Fatalf("startLSP(empty) = (%v, %v, %v), want (nil, nil, error)", c, p, err)
	}
	if !strings.Contains(err.Error(), "no command") {
		t.Fatalf("err = %q, want 'no command'", err)
	}
}

func TestStartLSPStartFailure(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing-lsp")
	c, p, err := startLSP(context.Background(), lsp.Config{
		Command: []string{missing},
		RootDir: t.TempDir(),
	})
	if err == nil || c != nil || p != nil {
		t.Fatalf("startLSP(missing) = (%v, %v, %v), want (nil, nil, error)", c, p, err)
	}
	if !strings.Contains(err.Error(), "lsp: starting") {
		t.Fatalf("err = %q, want 'lsp: starting'", err)
	}
}

func TestStartLSPConnectFailureCleansUpPromptly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	c, p, err := startLSP(ctx, lsp.Config{
		Command: []string{os.Args[0], "-test.run=^TestPipeProcessHelper$"},
		RootDir: t.TempDir(),
		Env:     []string{pipeHelperEnv + "=lsp-hang"},
	})
	elapsed := time.Since(start)
	if err == nil || c != nil || p != nil {
		if c != nil {
			_ = c.Close()
		}
		if p != nil {
			_ = p.close(50 * time.Millisecond)
		}
		t.Fatalf("startLSP(lsp-hang) = (%v, %v, %v), want (nil, nil, error)", c, p, err)
	}
	// Failed Connect must kill promptly instead of waiting lspShutdownWait (2s).
	if elapsed >= lspShutdownWait {
		t.Fatalf("startLSP(lsp-hang) took %v, expected prompt cleanup below %v", elapsed, lspShutdownWait)
	}
}
