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
	"github.com/lichdotdev/lich/testexec"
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

// TestAntigravityPercentIsTheOneTheCLIShows drives the figures measured on agy
// 1.5.30, whose percent is over its 512k auto-compaction limit, through the
// door its statusLine posts to.
func TestAntigravityPercentIsTheOneTheCLIShows(t *testing.T) {
	t.Parallel()
	const (
		line      = `{"type":"PLANNER_RESPONSE","model":"gemini-4-hydrogen-high","input_tokens":16213,"cache_read_tokens":41391}` + "\n"
		newer     = `{"type":"PLANNER_RESPONSE","model":"gemini-4-hydrogen-high","input_tokens":90000,"cache_read_tokens":57600}` + "\n"
		compacted = `{"type":"CHECKPOINT","input_tokens":59312,"cache_read_tokens":0,"output_tokens":804}` + "\n"
		afterward = `{"type":"PLANNER_RESPONSE","model":"gemini-4-hydrogen-low","input_tokens":11603,"cache_read_tokens":0}` + "\n"
		over      = `{"type":"PLANNER_RESPONSE","model":"gemini-4-hydrogen-high","input_tokens":10000,"cache_read_tokens":240000}` + "\n"
		window    = `"window":1048576`
		smaller   = `"window":200000,"context":{"percent":125,"tokens":250000,"limit":200000}`
		reported  = window + `,"context":{"percent":11.6318359375,"tokens":57604,"limit":512000}`
	)
	tests := []struct {
		name, transcript, conversation, report string
		percent, tokens                        int
	}{
		{"reported", line, "agy-conv", reported, 12, 57604},
		{"not reported", line, "agy-conv", window, 5, 57604},
		{"past the limit", line, "agy-conv", window + `,"context":{"percent":113.672,"tokens":57604,"limit":50676}`, 100, 57604},
		{"a limit of zero", line, "agy-conv", window + `,"context":{"percent":12,"tokens":1,"limit":0}`, 5, 57604},
		{"measured before the newest answer", line + newer, "agy-conv", reported, 29, 147600},
		{"measured before a compaction", line + compacted, "agy-conv", reported, 5, 57604},
		{"compacted and answered since", line + compacted + afterward, "agy-conv", reported, 2, 11603},
		{"another conversation", line, "agy-other", reported, 5, 57604},
		{"past a smaller model's window", over, "agy-conv", smaller, 100, 250000},
		{"past a smaller model's window, then compacted", over + compacted, "agy-conv", smaller, 100, 250000},
		{"past the window with no percent", over, "agy-conv", `"window":200000`, 25, 250000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "transcript.jsonl")
			if err := os.WriteFile(path, []byte(tt.transcript), 0o600); err != nil {
				t.Fatal(err)
			}
			req, err := parseAntigravityStatus([]byte(`{"session_id":"s1","conversation_id":"` + tt.conversation + `",` + tt.report + `}`))
			if err != nil {
				t.Fatal(err)
			}
			svc := New(newCostStore(tt.conversation), nil, events.New())
			svc.onAntigravityStatus(req)
			got, ok := svc.usageFrom("s1", usageSource{kind: providers.Antigravity, path: path, id: "agy-conv"})
			if !ok || got.Percent != tt.percent || got.Tokens != tt.tokens {
				t.Fatalf("usageFrom = (%d%%, %d tokens, %v), want (%d%%, %d tokens)", got.Percent, got.Tokens, ok, tt.percent, tt.tokens)
			}
		})
	}
}

// TestAntigravityNamesTheLimitItCompactsAt: the limit goes out, with the CLI's
// own total, only beside the percent that is over it.
func TestAntigravityNamesTheLimitItCompactsAt(t *testing.T) {
	t.Parallel()
	const (
		line      = `{"type":"PLANNER_RESPONSE","model":"gemini-4-hydrogen-high","input_tokens":16213,"cache_read_tokens":41391}` + "\n"
		newer     = `{"type":"PLANNER_RESPONSE","model":"gemini-4-hydrogen-high","input_tokens":90000,"cache_read_tokens":57600}` + "\n"
		compacted = `{"type":"CHECKPOINT","input_tokens":59312,"cache_read_tokens":0,"output_tokens":804}` + "\n"
	)
	measured := reportedContext{Percent: 11.6318359375, Tokens: 57604, Total: 59555, Limit: 512000}
	wholeWindow := reportedContext{Percent: 29.7775, Tokens: 57604, Total: 59555, Limit: 200000}
	noTotal := reportedContext{Percent: 11.6318359375, Tokens: 57604, Limit: 512000}
	tests := []struct {
		name, transcript, conversation string
		window                         int
		context                        *reportedContext
		percent, tokens, compactsAt    int
	}{
		{"reported", line, "agy-conv", 1048576, &measured, 12, 59555, 512000},
		{"an answer newer than the report", line + newer, "agy-conv", 1048576, &measured, 29, 147600, 512000},
		{"a report with no total", line, "agy-conv", 1048576, &noTotal, 12, 57604, 512000},
		{"a limit that is the window", line, "agy-conv", 200000, &wholeWindow, 30, 57604, 0},
		{"after a compaction", line + compacted, "agy-conv", 1048576, &measured, 5, 57604, 0},
		{"a chat or an older agy", line, "agy-conv", 1048576, nil, 5, 57604, 0},
		{"no report for this conversation", line, "agy-other", 1048576, &measured, 5, 57604, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "transcript.jsonl")
			if err := os.WriteFile(path, []byte(tt.transcript), 0o600); err != nil {
				t.Fatal(err)
			}
			svc := New(newCostStore("agy-conv"), nil, events.New())
			svc.onAntigravityStatus(antigravityStatusRequest{
				SessionID: "s1", ConversationID: tt.conversation, Window: tt.window, Context: tt.context,
			})
			got, ok := svc.usageFrom("s1", usageSource{kind: providers.Antigravity, path: path, id: "agy-conv"})
			if !ok || got.Percent != tt.percent || got.Tokens != tt.tokens || got.CompactsAt != tt.compactsAt {
				t.Fatalf("usageFrom = (%d%%, %d tokens, compacts at %d, %v), want (%d%%, %d, %d)",
					got.Percent, got.Tokens, got.CompactsAt, ok, tt.percent, tt.tokens, tt.compactsAt)
			}
		})
	}
}

// TestNoOtherProviderNamesACompactionLimit: Claude Code and Codex go out as
// tokens over the window, reported or not.
func TestNoOtherProviderNamesACompactionLimit(t *testing.T) {
	t.Parallel()
	u := contextUsage{tokens: 420_000, percent: 42, window: 1_000_000}
	for name, report := range map[string]ChatUsage{
		"claude chat or codex":    {Window: 1_000_000},
		"claude terminal's hooks": {Model: "claude-opus-5-5", Window: 1_000_000},
		"no window":               {},
	} {
		u.model = report.Model
		if got := reportedContextUsage(u, report); got != u {
			t.Errorf("%s: %+v, want %+v", name, got, u)
		}
	}
}

// TestAntigravityPercentIsReplacedByTheNextReport: a model switch posts again
// with the new model's limit and no new turn, and a chat's report names none.
func TestAntigravityPercentIsReplacedByTheNextReport(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	line := `{"type":"PLANNER_RESPONSE","model":"gemini-4-hydrogen-high","input_tokens":2279,"cache_read_tokens":9554}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := New(newCostStore("agy-conv"), nil, events.New())
	percent := func() int {
		t.Helper()
		got, ok := svc.usageFrom("s1", usageSource{kind: providers.Antigravity, path: path, id: "agy-conv"})
		if !ok {
			t.Fatal("usageFrom = false")
		}
		return got.Percent
	}
	report := func(c *reportedContext) {
		svc.onAntigravityStatus(antigravityStatusRequest{SessionID: "s1", ConversationID: "agy-conv", Window: 1048576, Context: c})
	}
	report(&reportedContext{Percent: 3.2490234375, Tokens: 11833, Limit: 512000})
	if got := percent(); got != 3 {
		t.Fatalf("percent = %d, want 3", got)
	}
	report(&reportedContext{Percent: 41.5875, Tokens: 11833, Limit: 40000})
	if got := percent(); got != 42 {
		t.Fatalf("percent under the new limit = %d, want 42", got)
	}
	svc.ReportChatUsage("s1", ChatUsage{Conversation: "agy-conv", Window: 1048576})
	if got := percent(); got != 1 {
		t.Fatalf("percent after a report with none = %d, want 1", got)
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
	if err := testexec.WriteFile(script, []byte(body), 0o755); err != nil {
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
