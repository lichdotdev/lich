//go:build !windows

package terminal

import (
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
)

// claudeLoggedOutLine is what Claude Code 2.1.334 writes for a turn refused for
// want of a login.
const claudeLoggedOutLine = `{"type":"assistant","message":{"id":"m1","model":"<synthetic>","content":[{"type":"text","text":"Not logged in · Please run /login"}]},"apiError":"no_credential","error":"authentication_failed","isApiErrorMessage":true}`

func TestClaudeFaultIsReadOffTheTurnsLastLine(t *testing.T) {
	t.Parallel()
	const (
		prompt   = `{"type":"user","message":{"content":"look around"}}`
		answer   = `{"type":"assistant","message":{"content":[{"type":"text","text":"All green."}]}}`
		toolCall = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash"}]}}`
		result   = `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`
		subagent = `{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"text","text":"sub"}]}}`
		meta     = `{"type":"user","isMeta":true,"message":{"content":"a note"}}`
	)
	limit := TurnFault{Failed: true, Reason: "You've hit your session limit · resets 9:10pm (America/Sao_Paulo)", ResetsAt: 1788653400}
	for _, tc := range []struct {
		name    string
		lines   []string
		want    TurnFault
		settled bool
	}{
		{"a usage limit", []string{prompt, claudeLimitLine}, limit, true},
		{"a missing login", []string{prompt, claudeLoggedOutLine}, TurnFault{Failed: true, Reason: "Not logged in · Please run /login", Login: true}, true},
		{"another API error", []string{prompt, strings.NewReplacer(`"rate_limit"`, `"overloaded"`, "You've hit your session limit · resets 9:10pm (America/Sao_Paulo)", "API Error: 529").Replace(claudeLimitLine)}, TurnFault{Failed: true, Reason: "API Error: 529"}, true},
		{"an error with no words", []string{prompt, `{"type":"assistant","message":{"content":[]},"error":"unknown"}`}, TurnFault{Failed: true}, true},
		{"lines after the error that are not the turn's", []string{prompt, claudeLimitLine, subagent, meta}, limit, true},
		{"an answer", []string{prompt, toolCall, result, answer}, TurnFault{}, true},
		{"an answer after a limited turn", []string{prompt, claudeLimitLine, prompt, answer}, TurnFault{}, true},
		{"an end not written yet, after a limited turn", []string{prompt, claudeLimitLine, prompt}, TurnFault{}, false},
		{"an end not written yet, after a tool", []string{prompt, toolCall, result}, TurnFault{}, false},
		{"a tool call alone", []string{prompt, toolCall}, TurnFault{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, settled := claudeFault([]byte(strings.Join(tc.lines, "\n") + "\n"))
			if got != tc.want || settled != tc.settled {
				t.Fatalf("claudeFault = %+v, %v; want %+v, %v", got, settled, tc.want, tc.settled)
			}
		})
	}
}

// In a terminal the fault comes off the conversation's own record.
func TestTurnFaultInATerminal(t *testing.T) {
	for name, tc := range map[string]struct {
		plant    func(t *testing.T)
		failed   bool
		login    bool
		resetsAt int64
		reason   string
	}{
		"Claude Code, no login": {func(t *testing.T) { writeTranscript(t, "conv", claudeLoggedOutLine+"\n") }, true, true, 0, "Not logged in"},
		"Claude Code, a limit":  {func(t *testing.T) { writeTranscript(t, "conv", claudeLimitLine+"\n") }, true, false, 1788653400, "session limit"},
		"Codex, a limit": {func(t *testing.T) {
			plantCodexRollout(t, "conv", strings.Join([]string{codexTaskStarted, codexUserMessage, codexLimitTokens, codexSilentFinish}, "\n")+"\n")
		}, true, false, 1791432079, ""},
		"Codex, an answer": {func(t *testing.T) {
			plantCodexRollout(t, "conv", strings.Join([]string{codexTaskStarted, codexLimitTokens, codexSpokenFinish}, "\n")+"\n")
		}, false, false, 0, ""},
		"no transcript": {func(*testing.T) {}, false, false, 0, ""},
	} {
		t.Run(name, func(t *testing.T) {
			tc.plant(t)
			svc := New(stubBins{providerSession: "conv"}, nil, nil)
			got, settled := svc.TurnFault("s1")
			if !settled || got.Failed != tc.failed || got.Login != tc.login || got.ResetsAt != tc.resetsAt || !strings.Contains(got.Reason, tc.reason) || (tc.reason == "") != (got.Reason == "") {
				t.Fatalf("TurnFault = %+v, %v", got, settled)
			}
		})
	}
}

// In a chat the driver says how the turn failed, and the transcript when the
// limit that ended it lifts.
func TestTurnFaultInAChat(t *testing.T) {
	writeTranscript(t, "conv", claudeLimitLine+"\n")
	svc := New(stubBins{providerSession: "conv", views: map[string]string{"s1": api.ViewChat}}, nil, events.New())
	sink := &wakeSink{}
	svc.SetChat(sink)
	for _, tc := range []struct{ fault, want TurnFault }{
		{TurnFault{}, TurnFault{}},
		{TurnFault{Failed: true, Reason: "You've hit your session limit"}, TurnFault{Failed: true, Reason: "You've hit your session limit", ResetsAt: 1788653400}},
		{TurnFault{Failed: true, Reason: "The agent's process exited.", Cut: true}, TurnFault{Failed: true, Reason: "The agent's process exited.", Cut: true}},
	} {
		sink.fault = tc.fault
		if got, settled := svc.TurnFault("s1"); got != tc.want || !settled {
			t.Errorf("TurnFault with %+v = %+v, %v; want %+v", tc.fault, got, settled, tc.want)
		}
	}
}
