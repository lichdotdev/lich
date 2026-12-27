// Fake agy binaries are shell scripts.
//go:build !windows

package terminal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/testexec"
)

func fakeAgy(t *testing.T, forkReply string) (bin, argvFile string) {
	t.Helper()
	dir := t.TempDir()
	bin, argvFile = filepath.Join(dir, "agy"), filepath.Join(dir, "argv")
	script := `#!/bin/sh
if [ "$1" = "acp" ]; then
  while IFS= read -r line; do
    case "$line" in
      *'"method":"initialize"'*)
        printf '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1}}\n'
        ;;
      *'"method":"session/fork"'*)
        printf '%s\n' "$line" > '` + argvFile + `.fork'
        printf '%s\n' '` + forkReply + `'
        ;;
    esac
  done
  exit 0
fi
printf '%s\n' "$*" > '` + argvFile + `.tmp'
mv '` + argvFile + `.tmp' '` + argvFile + `'
sleep 30
`
	if err := testexec.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, argvFile
}

func TestAntigravityForkSpawnsConversationViaACP(t *testing.T) {
	bin, argvFile := fakeAgy(t, `{"jsonrpc":"2.0","id":2,"result":{"sessionId":"agy-fork-2"}}`)
	svc := New(stubBins{bin: bin}, nil, events.New())
	t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })
	cwd := t.TempDir()
	if _, err := svc.Start(t.Context(), api.StartOptions{
		ID: "s1", ProjectID: "p1", Kind: providers.Antigravity, Cwd: cwd,
		Resume: "agy-parent-1", Fork: true, Cols: 80, Rows: 24,
	}); err != nil {
		t.Fatalf("Start = %v", err)
	}
	argv, _ := readSpawn(t, argvFile)
	if !strings.Contains(argv, "--conversation agy-fork-2") {
		t.Errorf("argv = %q, want --conversation agy-fork-2", argv)
	}
	forkCall, err := os.ReadFile(argvFile + ".fork")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(forkCall), `"sessionId":"agy-parent-1"`) {
		t.Errorf("fork RPC = %s, want parent sessionId", forkCall)
	}
}

func TestAntigravityForkFailureStopsSpawn(t *testing.T) {
	bin, _ := fakeAgy(t, `{"jsonrpc":"2.0","id":2,"error":{"code":-32002,"message":"Session not found"}}`)
	svc := New(stubBins{bin: bin}, nil, events.New())
	_, err := svc.Start(t.Context(), api.StartOptions{
		ID: "s1", ProjectID: "p1", Kind: providers.Antigravity, Cwd: t.TempDir(),
		Resume: "missing", Fork: true, Cols: 80, Rows: 24,
	})
	if err == nil || !strings.Contains(err.Error(), "Session not found") {
		t.Fatalf("err = %v, want Session not found", err)
	}
}
