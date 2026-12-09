//go:build !windows

package terminal

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
)

func TestAntigravityContextUsageAndReportedCost(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "transcript.jsonl")
	body := `{"step_index":0,"type":"USER_INPUT","content":"hi"}` + "\n" +
		`{"step_index":1,"type":"PLANNER_RESPONSE","model":"gemini-4-hydrogen-high","input_tokens":3301,"cache_read_tokens":27331,"output_tokens":306}` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	u, ok, supported := contextUsageFor(usageSource{kind: providers.Antigravity, path: path, id: "agy-conv"})
	if !ok || !supported {
		t.Fatalf("contextUsageFor = (%+v, %v, %v), want ok and supported", u, ok, supported)
	}
	if u.tokens != 30632 || u.window != 1_000_000 || u.percent != 3 || u.model != "gemini-4-hydrogen-high" {
		t.Fatalf("usage = %+v", u)
	}
	if u.cache == nil || u.cache.Read != 27331 || u.cache.Uncached != 3301 {
		t.Fatalf("cache = %+v", u.cache)
	}

	svc := New(newCostStore("agy-conv"), nil, events.New())
	svc.prices = testRate
	cost := 0.4213
	svc.onAntigravityStatus(antigravityStatusRequest{
		SessionID:      "s1",
		ConversationID: "agy-conv",
		Window:         1048576,
		CostUSD:        &cost,
	})
	got, ok := svc.usageFrom("s1", usageSource{kind: providers.Antigravity, path: path, id: "agy-conv"})
	if !ok {
		t.Fatal("usageFrom = false")
	}
	if got.Window != 1048576 || got.Tokens != 30632 {
		t.Fatalf("usageFrom = %+v, want reported window 1048576", got)
	}
	if got.CostUSD == nil || *got.CostUSD != 0.4213 {
		t.Fatalf("CostUSD = %v, want 0.4213", got.CostUSD)
	}
}

func TestAntigravityStatusLineSettingsAndForwarding(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	args := antigravityStatusLineArgs(providers.Antigravity, "/usr/local/bin/lich", "")
	if len(args) != 2 || args[0] != "--settings" {
		t.Fatalf("antigravityStatusLineArgs = %v", args)
	}
	var doc map[string]map[string]any
	if err := json.Unmarshal([]byte(args[1]), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["statusLine"]["stack_with_default"] != true {
		t.Fatalf("statusLine = %+v, want stack_with_default=true", doc["statusLine"])
	}
	cmd, _ := doc["statusLine"]["command"].(string)
	if !strings.Contains(cmd, "/usr/local/bin/lich") || !strings.Contains(cmd, "antigravity-statusline") {
		t.Fatalf("statusLine.command = %q, want absolute lichBin path", cmd)
	}
	if strings.Contains(cmd, "LICH_BIN") {
		t.Fatalf("statusLine.command = %q, must not rely on shell env expansion", cmd)
	}
	if env := antigravityStatusLineEnv(nil, providers.Antigravity, "/usr/local/bin/lich", ""); len(env) != 0 {
		t.Fatalf("env without user statusLine = %v, want empty", env)
	}

	// Preserve user's configured statusLine command when present.
	cfgDir := filepath.Join(home, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "settings.json"),
		[]byte(`{"statusLine":{"type":"command","command":"echo custom","padding":1,"stack_with_default":false}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	args = antigravityStatusLineArgs(providers.Antigravity, "/usr/local/bin/lich", "")
	if err := json.Unmarshal([]byte(args[1]), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["statusLine"]["stack_with_default"] != false || doc["statusLine"]["padding"] != float64(1) {
		t.Fatalf("preserved statusLine = %+v", doc["statusLine"])
	}
	env := antigravityStatusLineEnv(nil, providers.Antigravity, "/usr/local/bin/lich", "")
	if !slices.Contains(env, "LICH_AGY_USER_STATUSLINE=echo custom") {
		t.Fatalf("env = %v, want LICH_AGY_USER_STATUSLINE", env)
	}
}

func TestAntigravityStatusTransportRejectsCrossSessionScopedToken(t *testing.T) {
	t.Parallel()
	var got antigravityStatusRequest
	tr, err := newTransport(nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.close()
	tr.setAntigravityStatus(func(req antigravityStatusRequest) { got = req })
	tok, err := tr.mintScoped("s1")
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/antigravity-status", bytes.NewBufferString(`{"session_id":"s2","conversation_id":"c1","window":1000}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	tr.antigravityStatusPost(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-session status = %d, want 403", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/antigravity-status", bytes.NewBufferString(`{"session_id":"s1","conversation_id":"c1","window":1000}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	tr.antigravityStatusPost(rec, req)
	if rec.Code != http.StatusNoContent || got.ConversationID != "c1" || got.Window != 1000 {
		t.Fatalf("own-session = %d (%+v)", rec.Code, got)
	}
}

func TestAntigravityForkCancelsLingeringProcess(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-agy")
	body := `#!/bin/sh
read _
echo '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1}}'
read _
echo '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"forked-123"}}'
sleep 30
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	got, err := antigravityFork(script, dir, "parent-1", os.Environ())
	if err != nil {
		t.Fatalf("antigravityFork: %v", err)
	}
	if got != "forked-123" {
		t.Fatalf("sessionId = %q, want forked-123", got)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("antigravityFork waited %v for lingering child", elapsed)
	}
}
