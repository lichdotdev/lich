package terminal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/internal/pricing"
)

// Transcript fixtures and test rates the usage suites share, on every OS.

// codexTestRate prices the one model the Codex cost tests use, with a
// distinct rate per counter so a total billed at the wrong one is visible.
var codexTestRate = fixedRates{
	"gpt-5.1-codex": {Input: 0.001, Output: 0.01, CacheRead: 0.0005, CacheWrite: 0.002},
}

// codexTokenLineJSON renders the token_count record a Codex rollout writes:
// the cumulative total the whole conversation stands at so far, not a delta.
// last_token_usage and model_context_window ride along beside it in a real
// rollout, so sessionUsage's context-window read (which needs those two) is
// satisfied by the same line the cost tests use.
func codexTokenLineJSON(input, cached, cacheWrite, output int) string {
	total := input + output
	return `{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{` +
		`"input_tokens":` + itoa(input) +
		`,"cached_input_tokens":` + itoa(cached) +
		`,"cache_write_input_tokens":` + itoa(cacheWrite) +
		`,"output_tokens":` + itoa(output) +
		`,"reasoning_output_tokens":0,"total_tokens":` + itoa(total) + `}` +
		`,"last_token_usage":{"total_tokens":` + itoa(total) + `}` +
		`,"model_context_window":258400}}}`
}

func codexTurnContextJSON(model string) string {
	return `{"type":"turn_context","payload":{"model":"` + model + `"}}`
}

// costLine renders an assistant transcript line with an explicit message id and
// the four counters the bill is built from.
func costLineJSON(id, model string, input, output, cacheRead, cacheCreate int) string {
	return `{"type":"assistant","message":{"id":"` + id + `","model":"` + model +
		`","usage":{"input_tokens":` + itoa(input) +
		`,"output_tokens":` + itoa(output) +
		`,"cache_read_input_tokens":` + itoa(cacheRead) +
		`,"cache_creation_input_tokens":` + itoa(cacheCreate) + `}}}`
}

// fixedRates prices only what it was given, so a test states its own economy
// and an unpriced model is a deliberate case rather than a table lookup.
type fixedRates map[string]pricing.Rate

func (f fixedRates) Rate(model string) (pricing.Rate, bool) {
	rate, ok := f[model]
	return rate, ok
}

// nearly compares two dollar amounts built from float multiplications, where
// the last bits of a sum are not worth asserting on.
func nearly(got, want float64) bool {
	diff := got - want
	return diff < 1e-9 && diff > -1e-9
}

// testRate is round enough to read totals off by eye: 1 unit of anything is
// $0.001, except output at $0.01 and the hour-long cache write at $0.002 — the
// two cache writes are deliberately different, so a total billed at one rate for
// both is visible in the number.
var testRate = fixedRates{
	modelOpus: {Input: 0.001, Output: 0.01, CacheRead: 0.001, CacheWrite: 0.001, CacheWrite1h: 0.002},
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for ; n > 0; n /= 10 {
		digits = string(rune('0'+n%10)) + digits
	}
	return digits
}

// ompAssistant is one oh-my-pi assistant line: the shape the reader looks for,
// with the provider's own USD total on it.
func ompAssistant(id, model string, cost float64) string {
	return fmt.Sprintf(
		`{"type":"message","id":%q,"message":{"role":"assistant","provider":"rig","model":%q,`+
			`"usage":{"input":1000,"output":500,"cost":{"input":0,"output":0,"total":%v}}}}`,
		id, model, cost,
	)
}

// writeOMPSession plants an oh-my-pi conversation under a throwaway agent
// directory, in the sessions/<encoded-cwd>/<timestamp>_<id>.jsonl layout
// ompTranscriptPath globs for.
func writeOMPSession(t *testing.T, providerSessionID string, lines ...string) {
	t.Helper()
	blankTranscriptDirs(t)
	base := t.TempDir()
	dir := filepath.Join(base, "sessions", "-home-user-repo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := ""
	if len(lines) > 0 {
		body = strings.Join(lines, "\n") + "\n"
	}
	path := filepath.Join(dir, "2026-09-03T12-00-00-000Z_"+providerSessionID+".jsonl")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	// OMP_PROFILE wins outright over the override (see ompAgentDir), so a
	// profile set on the machine running the suite would send the glob elsewhere.
	t.Setenv("OMP_PROFILE", "")
	t.Setenv("PI_CODING_AGENT_DIR", base)
}

// blankTranscriptDirs points the two transcript readers at empty directories, so
// a test for one of the token-only providers proves the probe reached it rather
// than tripping over a real ~/.claude on the machine running the suite.
func blankTranscriptDirs(t *testing.T) {
	t.Helper()
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("CODEX_HOME", t.TempDir())
}

// writeCodexTranscript plants a rollout under CODEX_HOME and keeps the Claude
// lookup empty, proving sessionUsage falls through to the Codex reader.
func writeCodexTranscript(t *testing.T, providerSessionID, body string) {
	t.Helper()
	dir := t.TempDir()
	sessions := filepath.Join(dir, "sessions", "2026", "08", "18")
	if err := os.MkdirAll(sessions, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessions, "rollout-now-"+providerSessionID+".jsonl")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", dir)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}

// writeTranscript plants a Claude transcript for providerSessionID under a
// throwaway CLAUDE_CONFIG_DIR, the way claudeTranscriptPath expects to find one.
func writeTranscript(t *testing.T, providerSessionID, body string) {
	t.Helper()
	dir := t.TempDir()
	projects := filepath.Join(dir, "projects", "-home-user-repo")
	if err := os.MkdirAll(projects, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(projects, providerSessionID+".jsonl")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
}
