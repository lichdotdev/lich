// Reuses stubBins from the Unix-tagged terminal_test.go, so it carries the same
// tag. Nothing here is platform-specific.
//go:build !windows

package terminal

import (
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/quota"
)

func reportOf(conversation string, window int) ChatUsage {
	return ChatUsage{Conversation: conversation, Window: window}
}

// TestAReportedCostReplacesTheTranscriptScan is the point of the contract: the
// scan undercounts (requests no transcript records), so a conversation Claude
// Code has priced itself is shown at its own figure, sub-agents included, and a
// second read neither adds the scan back nor the sub-agents twice.
func TestAReportedCostReplacesTheTranscriptScan(t *testing.T) {
	writeTranscript(t, "uuid-cost", costLineJSON("m1", modelOpus, 100, 0, 0, 0)+"\n")
	writeSubagentTranscript(t, "uuid-cost", "agent-one", costLineJSON("m2", modelOpus, 300, 0, 0, 0)+"\n")
	store := newCostStore("uuid-cost")
	svc := New(store, nil, events.New())
	svc.prices = testRate
	if _, ok := svc.sessionUsage("s1"); !ok {
		t.Fatal("sessionUsage before the report: want ok")
	}

	report := reportOf("uuid-cost", 200_000)
	report.CostUSD = new(2.5)
	svc.usageReports.set("s1", report)

	for range 2 {
		got, ok := svc.sessionUsage("s1")
		if !ok {
			t.Fatal("sessionUsage: want ok")
		}
		if got.CostUSD == nil || !nearly(*got.CostUSD, 2.5) {
			t.Errorf("CostUSD = %v, want the reported 2.5 alone", got.CostUSD)
		}
	}
}

// TestAReportAboutAnotherConversationIsNotApplied pins the conversation match: a
// report raced by a /clear names the conversation that just ended, and its cost
// and window belong to that one, not to the one now running.
func TestAReportAboutAnotherConversationIsNotApplied(t *testing.T) {
	writeTranscript(t, "uuid-cost", costLineJSON("m1", modelOpus, 100, 0, 0, 0)+"\n")
	svc := New(newCostStore("uuid-cost"), nil, events.New())
	svc.prices = testRate
	report := reportOf("uuid-before-clear", 200_000)
	report.CostUSD = new(float64(9))
	svc.usageReports.set("s1", report)

	got, ok := svc.sessionUsage("s1")

	if !ok {
		t.Fatal("sessionUsage: want ok")
	}
	if got.CostUSD == nil || !nearly(*got.CostUSD, 0.1) {
		t.Errorf("CostUSD = %v, want the scan's 0.1", got.CostUSD)
	}
	if got.Window != 1_000_000 {
		t.Errorf("Window = %d, want the transcript's 1000000", got.Window)
	}
}

// TestTheReportedWindowReplacesTheGuess is the ceiling a report closes: the
// transcript names the model but not its window, and an Opus run at 200k read
// as 1M.
func TestTheReportedWindowReplacesTheGuess(t *testing.T) {
	writeTranscript(t, "uuid-abc", assistantLine(modelOpus, 2, 43590, 0)+"\n")
	svc := New(stubBins{providerSession: "uuid-abc"}, nil, events.New())
	svc.usageReports.set("s1", reportOf("uuid-abc", 200_000))

	got, ok := svc.sessionUsage("s1")

	if !ok {
		t.Fatal("sessionUsage: want ok")
	}
	if got.Window != 200_000 || got.Tokens != 43592 || got.Percent != 21 {
		t.Errorf("usage = %d/%d at %d%%, want 43592/200000 at 21%%", got.Tokens, got.Window, got.Percent)
	}
}

// A report that names no window, a model whose stream-json said none, leaves
// the transcript's reading as it was.
func TestAReportWithNoWindowKeepsTheTranscripts(t *testing.T) {
	writeTranscript(t, "uuid-abc", assistantLine(modelOpus, 2, 43590, 0)+"\n")
	svc := New(stubBins{providerSession: "uuid-abc"}, nil, events.New())
	svc.usageReports.set("s1", reportOf("uuid-abc", 0))

	got, _ := svc.sessionUsage("s1")

	if got.Window != 1_000_000 {
		t.Errorf("Window = %d, want the transcript's 1000000", got.Window)
	}
}

// TestTranscriptTokensNewerThanTheReportKeepMoving covers the turn between two
// reports: the transcript has grown past what the last report counted, so its
// tokens are read against the reported window rather than frozen at the report.
func TestTranscriptTokensNewerThanTheReportKeepMoving(t *testing.T) {
	writeTranscript(t, "uuid-abc", assistantLine(modelOpus, 2, 99998, 0)+"\n")
	svc := New(stubBins{providerSession: "uuid-abc"}, nil, events.New())
	svc.usageReports.set("s1", reportOf("uuid-abc", 200_000))

	got, _ := svc.sessionUsage("s1")

	if got.Tokens != 100_000 || got.Percent != 50 {
		t.Errorf("usage = %d at %d%%, want the transcript's 100000 at 50%%", got.Tokens, got.Percent)
	}
}

// TestAChatsReportReachesTheGaugeAndTheReadout drives ReportChatUsage: the
// figures are kept for the session's conversation and its rate limits reach
// the plan gauge's reader; a report of rate limits alone keeps the figures.
func TestAChatsReportReachesTheGaugeAndTheReadout(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())
	got := make(chan []quota.ReportedLimit, 1)
	svc.SetRateLimitReports(func(sessionID string, limits []quota.ReportedLimit) {
		if sessionID == "s1" {
			got <- limits
		}
	})
	svc.ReportChatUsage("s1", ChatUsage{Conversation: "c1", Window: 200_000, CostUSD: new(0.5)})
	limits := []quota.ReportedLimit{{Kind: "five_hour", PercentUsed: 42, ResetsAt: "2026-11-23T10:30:00Z"}}
	svc.ReportChatUsage("s1", ChatUsage{RateLimits: limits})

	select {
	case reported := <-got:
		if len(reported) != 1 || reported[0] != limits[0] {
			t.Errorf("limits = %+v, want %+v", reported, limits)
		}
	case <-time.After(time.Second):
		t.Fatal("the gauge's reader never got the rate limits")
	}
	if r, ok := svc.usageReports.of("s1", "c1"); !ok || r.Window != 200_000 {
		t.Errorf("report = %+v, %v; want the figures kept past a report of rate limits alone", r, ok)
	}
}

// TestAClosedSessionDropsItsReport keeps a closed card's report from outliving
// it: the id is never reused, and the map would only grow.
func TestAClosedSessionDropsItsReport(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())
	svc.usageReports.set("s1", reportOf("c1", 200_000))

	if _, err := svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
		t.Fatal(err)
	}

	if _, ok := svc.usageReports.of("s1", "c1"); ok {
		t.Error("the report outlived its session")
	}
}

// TestAHooksWindowReplacesTheGuess covers a Claude Code session in its
// terminal: the window its hooks measured is the one the percent is read
// against, for the conversation and the model it was measured on and no other.
func TestAHooksWindowReplacesTheGuess(t *testing.T) {
	const conversation = "uuid-abc"
	report := func(conversation, model string, window int) hookRequest {
		return hookRequest{SessionID: "s1", State: statusBusy, ProviderSessionID: conversation, Model: model, Window: window}
	}
	tests := []struct {
		name       string
		transcript string
		reports    []hookRequest
		want       int
	}{
		{"a 1M Haiku the name says is 200k", "claude-haiku-5-5",
			[]hookRequest{report(conversation, "claude-haiku-5-5", 1_000_000)}, 1_000_000},
		{"a 200k Opus the name says is 1M", modelOpus,
			[]hookRequest{report(conversation, modelOpus, 200_000)}, 200_000},
		{"the transcript dates the model", "claude-sonnet-4-5-20250929",
			[]hookRequest{report(conversation, "claude-sonnet-4-5", 200_000)}, 200_000},
		{"the hook marks the 1M variant", "claude-haiku-4-5-20251001",
			[]hookRequest{report(conversation, "claude-haiku-4-5[1m]", 1_000_000)}, 1_000_000},
		{"the model changed since", modelOpus,
			[]hookRequest{report(conversation, "claude-haiku-4-5", 200_000)}, 1_000_000},
		{"a model whose name only starts the same", "claude-opus-4-8",
			[]hookRequest{report(conversation, "claude-opus-4", 200_000)}, 1_000_000},
		{"a model change reported", modelOpus,
			[]hookRequest{report(conversation, "claude-haiku-4-5", 200_000), report(conversation, modelOpus, 500_000)}, 500_000},
		{"the conversation before a /clear", modelOpus,
			[]hookRequest{report("uuid-before-clear", modelOpus, 200_000)}, 1_000_000},
		{"no window reported", modelHaiku,
			[]hookRequest{report(conversation, "", 0)}, 200_000},
		{"a report with no window keeps the last one", modelOpus,
			[]hookRequest{report(conversation, modelOpus, 200_000), report(conversation, "", 0)}, 200_000},
		{"no conversation named", modelOpus,
			[]hookRequest{report("", modelOpus, 200_000)}, 1_000_000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			writeTranscript(t, conversation, assistantLine(tt.transcript, 0, 100_000, 0)+"\n")
			svc := New(stubBins{providerSession: conversation}, nil, events.New())
			for _, r := range tt.reports {
				svc.onHookState(r)
			}

			got, ok := svc.sessionUsage("s1")

			if !ok {
				t.Fatal("sessionUsage: want ok")
			}
			if got.Window != tt.want || got.Percent != 100_000*100/tt.want {
				t.Errorf("usage = %d%% of %d, want %d%% of %d", got.Percent, got.Window, 100_000*100/tt.want, tt.want)
			}
		})
	}
}

// TestAHooksWindowKeepsTheChatsCost covers a chat switched to its terminal: the
// hooks measure the window and not the spend, and dropping the reported cost
// would count the conversation's transcript again.
func TestAHooksWindowKeepsTheChatsCost(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{providerSession: "c1"}, nil, events.New())
	svc.usageReports.set("s1", ChatUsage{Conversation: "c1", Window: 1_000_000, CostUSD: new(2.5)})

	svc.onHookState(hookRequest{SessionID: "s1", State: statusBusy, ProviderSessionID: "c1", Model: modelOpus, Window: 200_000})

	r, ok := svc.usageReports.of("s1", "c1")
	if !ok || r.Window != 200_000 || r.CostUSD == nil || *r.CostUSD != 2.5 {
		t.Errorf("report = %+v, %v; want the hook's window over the chat's cost", r, ok)
	}
}

// TestAWindowSmallerThanTheContextIsNotApplied covers a switch to the 1M variant
// of the same model, which the transcript names no differently: until the next
// report, the 200k measured before it cannot be what holds 230k tokens.
func TestAWindowSmallerThanTheContextIsNotApplied(t *testing.T) {
	const model = "claude-sonnet-4-6"
	writeTranscript(t, "uuid-abc", assistantLine(model, 0, 230_000, 0)+"\n")
	svc := New(stubBins{providerSession: "uuid-abc"}, nil, events.New())
	svc.usageReports.setWindow("s1", "uuid-abc", model, 200_000)

	got, ok := svc.sessionUsage("s1")

	if !ok || got.Window != 1_000_000 || got.Percent != 23 {
		t.Errorf("usage = %d%% of %d, %v; want 23%% of 1000000", got.Percent, got.Window, ok)
	}
}

// TestAChatsCostStaysWithItsConversation covers the same chat after a /clear in
// its terminal: the new conversation's first hook must not file the old one's
// cost under it, which would also stop its transcript from being counted.
func TestAChatsCostStaysWithItsConversation(t *testing.T) {
	writeTranscript(t, "after-clear", costLineJSON("m1", modelOpus, 100, 0, 0, 0)+"\n")
	svc := New(newCostStore("after-clear"), nil, events.New())
	svc.prices = testRate
	svc.usageReports.set("s1", ChatUsage{Conversation: "before-clear", Window: 1_000_000, CostUSD: new(2.5)})

	svc.usageReports.setWindow("s1", "after-clear", modelOpus, 200_000)

	got, ok := svc.sessionUsage("s1")
	if !ok || got.CostUSD == nil || !nearly(*got.CostUSD, 0.1) {
		t.Errorf("CostUSD = %v, %v; want the new conversation's own 0.1", got.CostUSD, ok)
	}
	if got.Window != 200_000 {
		t.Errorf("Window = %d, want the hook's 200000", got.Window)
	}
}

// TestAHookFiredByTheClosingProcessLeavesNoReport covers the hooks a CLI still
// runs while its terminal is being closed.
func TestAHookFiredByTheClosingProcessLeavesNoReport(t *testing.T) {
	t.Parallel()
	svc := New(stubBins{}, nil, events.New())
	svc.sessions["s1"] = &session{done: make(chan struct{}), pty: &closingPTY{onClose: func() {
		svc.usageReports.setWindow("s1", "c1", modelOpus, 200_000)
	}}}

	if _, err := svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
		t.Fatal(err)
	}

	if _, ok := svc.usageReports.of("s1", "c1"); ok {
		t.Error("a hook fired while closing left a report for a closed session")
	}
}

type closingPTY struct {
	shortWritePTY
	onClose func()
}

func (p *closingPTY) Close() error {
	p.onClose()
	return nil
}
