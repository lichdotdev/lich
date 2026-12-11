package store

import (
	"github.com/lichdotdev/lich/api"
	"testing"
)

// newCostSession opens a store with one project and one session to bill.
func newCostSession(t *testing.T) *Service {
	t.Helper()
	svc := newTestStore(t)
	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"}); err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", NextSeq: 2}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	return svc
}

// TestAnUncountedTranscriptStartsAtZero pins the starting point every session
// begins from: no row yet means offset 0, so the first scan reads the whole
// transcript instead of erroring.
func TestAnUncountedTranscriptStartsAtZero(t *testing.T) {
	svc := newCostSession(t)

	ledger, err := svc.CostLedger("s1", "uuid-a")
	offset, lastMessage, cost := ledger.Offset, ledger.LastMessage, ledger.CostUSD

	if err != nil {
		t.Fatalf("CostLedger: %v", err)
	}
	if offset != 0 || lastMessage != "" || cost != 0 {
		t.Errorf("ledger = (%d, %q, %v), want the zero starting point", offset, lastMessage, cost)
	}
}

// TestTheLedgerRoundTrips proves a saved position comes back intact — it is
// what makes the next scan resume rather than recount.
func TestTheLedgerRoundTrips(t *testing.T) {
	svc := newCostSession(t)

	if err := svc.SaveCostLedger("s1", "uuid-a", Ledger{Offset: 512, LastMessage: "msg-7", CostUSD: 0.25}); err != nil {
		t.Fatalf("SaveCostLedger: %v", err)
	}
	if err := svc.SaveCostLedger("s1", "uuid-a", Ledger{Offset: 1024, LastMessage: "msg-9", CostUSD: 0.5}); err != nil {
		t.Fatalf("SaveCostLedger (update): %v", err)
	}

	ledger, err := svc.CostLedger("s1", "uuid-a")
	offset, lastMessage, cost := ledger.Offset, ledger.LastMessage, ledger.CostUSD
	if err != nil {
		t.Fatalf("CostLedger: %v", err)
	}
	if offset != 1024 || lastMessage != "msg-9" || cost != 0.5 {
		t.Errorf("ledger = (%d, %q, %v), want the second save", offset, lastMessage, cost)
	}
}

// TestSessionCostSumsEveryConversation is the `/clear` contract at the storage
// layer: each conversation keeps its own row, and the session's number is all
// of them.
func TestSessionCostSumsEveryConversation(t *testing.T) {
	svc := newCostSession(t)
	if err := svc.SaveCostLedger("s1", "uuid-a", Ledger{Offset: 100, LastMessage: "m1", CostUSD: 0.25}); err != nil {
		t.Fatalf("SaveCostLedger: %v", err)
	}
	if err := svc.SaveCostLedger("s1", "uuid-b", Ledger{Offset: 100, LastMessage: "m2", CostUSD: 0.75}); err != nil {
		t.Fatalf("SaveCostLedger: %v", err)
	}

	cost, err := svc.SessionCost("s1")

	if err != nil {
		t.Fatalf("SessionCost: %v", err)
	}
	if cost != 1.0 {
		t.Errorf("SessionCost = %v, want 1.0", cost)
	}
}

// TestASessionWithNothingCountedCostsZero pins the empty read: SUM over no rows
// is NULL in SQLite, and a NULL that reached the caller as an error would take
// the readout down for every session's first turn.
func TestASessionWithNothingCountedCostsZero(t *testing.T) {
	svc := newCostSession(t)

	cost, err := svc.SessionCost("s1")

	if err != nil {
		t.Fatalf("SessionCost: %v", err)
	}
	if cost != 0 {
		t.Errorf("SessionCost = %v, want 0", cost)
	}
}

// TestClosingASessionForgetsItsCost proves the ledgers go with the session
// they belong to — the workspace never accumulates rows for sessions that are
// gone.
func TestClosingASessionForgetsItsCost(t *testing.T) {
	svc := newCostSession(t)
	if err := svc.SaveCostLedger("s1", "uuid-a", Ledger{Offset: 100, LastMessage: "m1", CostUSD: 0.25}); err != nil {
		t.Fatalf("SaveCostLedger: %v", err)
	}

	if err := svc.DeleteSession("p1", "s1", ""); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}

	cost, err := svc.SessionCost("s1")
	if err != nil {
		t.Fatalf("SessionCost: %v", err)
	}
	if cost != 0 {
		t.Errorf("SessionCost = %v, want 0 after the session was deleted", cost)
	}
}

// TestALedgerForAMissingSessionIsDropped pins the race a turn can lose: the
// session is closed while its last turn is still being counted. The write finds
// nothing to attach to and says nothing, rather than failing the readout.
func TestALedgerForAMissingSessionIsDropped(t *testing.T) {
	svc := newCostSession(t)

	if err := svc.SaveCostLedger("gone", "uuid-a", Ledger{Offset: 100, LastMessage: "m1", CostUSD: 0.25}); err != nil {
		t.Fatalf("SaveCostLedger: %v", err)
	}

	cost, err := svc.SessionCost("gone")
	if err != nil {
		t.Fatalf("SessionCost: %v", err)
	}
	if cost != 0 {
		t.Errorf("SessionCost = %v, want 0 — nothing should have been written", cost)
	}
}

// TestAResumedSessionKeepsWhatItSpent covers the park-and-reopen path, which
// re-keys the session under a fresh id. The conversation continues, so its
// total must too.
func TestAResumedSessionKeepsWhatItSpent(t *testing.T) {
	svc := newTestStore(t)
	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"}); err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", Kind: "claude", Path: "/tmp/alpha-wt", NextSeq: 2}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	if err := svc.SaveCostLedger("s1", "uuid-a", Ledger{Offset: 100, LastMessage: "m1", CostUSD: 0.4}); err != nil {
		t.Fatalf("SaveCostLedger: %v", err)
	}
	if _, err := svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "s1"}); err != nil {
		t.Fatalf("CloseSession: %v", err)
	}

	restored, err := svc.ReopenWorktreeSession(t.Context(), api.ReopenWorktreeSessionOptions{ProjectID: "p1", Path: "/tmp/alpha-wt", NewSessionID: "s2"})
	if err != nil {
		t.Fatalf("ReopenWorktreeSession: %v", err)
	}
	if restored == nil {
		t.Fatal("ReopenWorktreeSession: want the parked session back")
	}

	cost, err := svc.SessionCost("s2")
	if err != nil {
		t.Fatalf("SessionCost: %v", err)
	}
	if cost != 0.4 {
		t.Errorf("SessionCost = %v, want 0.4 carried onto the resumed session", cost)
	}
}

// TestABilledResponseIsElsewhereOnlyForAnotherTranscript is what lets a branch
// made inside a session's terminal skip the history it copied: a response one
// transcript billed is a copy to every other transcript of the session, and
// never to the one that billed it, nor to another session.
func TestABilledResponseIsElsewhereOnlyForAnotherTranscript(t *testing.T) {
	svc := newCostSession(t)
	if err := svc.SaveCostResponses("s1", "uuid-parent", []string{"m1", "m2"}); err != nil {
		t.Fatalf("SaveCostResponses: %v", err)
	}
	// The branch billing the same response later does not take it over.
	if err := svc.SaveCostResponses("s1", "uuid-branch", []string{"m2", "m3"}); err != nil {
		t.Fatalf("SaveCostResponses (branch): %v", err)
	}

	for _, tc := range []struct {
		session, transcript, response string
		want                          bool
	}{
		{"s1", "uuid-branch", "m1", true},
		{"s1", "uuid-branch", "m2", true},
		{"s1", "uuid-parent", "m2", false},
		{"s1", "uuid-parent", "m3", true},
		{"s1", "uuid-branch", "m3", false},
		{"s2", "uuid-branch", "m1", false},
	} {
		got, err := svc.CountedElsewhere(tc.session, tc.transcript, tc.response)
		if err != nil {
			t.Fatalf("CountedElsewhere: %v", err)
		}
		if got != tc.want {
			t.Errorf("CountedElsewhere(%s, %s, %s) = %v, want %v",
				tc.session, tc.transcript, tc.response, got, tc.want)
		}
	}
}

// TestBilledResponsesOfAGoneSessionAreNotWritten: a session closed while its
// last turn was being counted is the race SaveCostLedger shrugs off, not a
// foreign-key failure.
func TestBilledResponsesOfAGoneSessionAreNotWritten(t *testing.T) {
	svc := newCostSession(t)

	if err := svc.SaveCostResponses("gone", "uuid-a", []string{"m1"}); err != nil {
		t.Fatalf("SaveCostResponses: %v", err)
	}

	var rows int
	if err := svc.db.QueryRow(`SELECT COUNT(*) FROM session_cost_responses`).Scan(&rows); err != nil {
		t.Fatalf("count: %v", err)
	}
	if rows != 0 {
		t.Errorf("rows = %d, want nothing written for a session with no row", rows)
	}
}

// TestAResumedSessionKeepsWhatItBilled: a parked session's resume re-keys it,
// and a branch made after the resume must still find the responses its parent
// billed before the park.
func TestAResumedSessionKeepsWhatItBilled(t *testing.T) {
	svc := newTestStore(t)
	if _, err := svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"}); err != nil {
		t.Fatalf("AddProject: %v", err)
	}
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "Session 1", Kind: "claude", Path: "/tmp/alpha-wt", NextSeq: 2}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	if err := svc.SaveCostResponses("s1", "uuid-a", []string{"m1"}); err != nil {
		t.Fatalf("SaveCostResponses: %v", err)
	}
	if _, err := svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "s1"}); err != nil {
		t.Fatalf("CloseSession: %v", err)
	}
	if _, err := svc.ReopenWorktreeSession(t.Context(), api.ReopenWorktreeSessionOptions{ProjectID: "p1", Path: "/tmp/alpha-wt", NewSessionID: "s2"}); err != nil {
		t.Fatalf("ReopenWorktreeSession: %v", err)
	}

	copied, err := svc.CountedElsewhere("s2", "uuid-b", "m1")
	if err != nil {
		t.Fatalf("CountedElsewhere: %v", err)
	}
	if !copied {
		t.Error("CountedElsewhere = false, want the response billed before the park carried onto the resumed session")
	}
}

// TestCostReadoutIsOffUntilAskedFor is the feature's premise at the setting
// layer: the number only means something on API billing, so it is off for
// everyone who never turned it on, and anything but "true" reads as off.
func TestCostReadoutIsOffUntilAskedFor(t *testing.T) {
	svc := newTestStore(t)

	if svc.CostReadout() {
		t.Error("CostReadout = true on a fresh workspace, want off")
	}

	for _, value := range []string{"1", "yes", "", "TRUE"} {
		if _, err := svc.SetSetting(t.Context(), api.SetSettingOptions{Key: "usage.cost", Value: value}); err != nil {
			t.Fatalf("SetSetting: %v", err)
		}
		if svc.CostReadout() {
			t.Errorf("CostReadout = true for %q, want off", value)
		}
	}

	if _, err := svc.SetSetting(t.Context(), api.SetSettingOptions{Key: "usage.cost", Value: "true"}); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if !svc.CostReadout() {
		t.Error("CostReadout = false after it was turned on")
	}
}

// TestAForkIsNotBilledForTheHistoryItInherits is the whole point of the offset:
// the copy's own transcript carries the parent's turns, so the ledger counts
// them again and the session readout takes them back off. The parent is left
// alone — it spent that money once and still reports it.
func TestAForkIsNotBilledForTheHistoryItInherits(t *testing.T) {
	svc := newCostSession(t)
	if err := svc.SaveCostLedger("s1", "uuid-a", Ledger{Offset: 100, LastMessage: "m1", CostUSD: 1.25}); err != nil {
		t.Fatalf("SaveCostLedger: %v", err)
	}
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Session 2", NextSeq: 3}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	if err := svc.SaveForkCostOffset("s2", "uuid-a"); err != nil {
		t.Fatalf("SaveForkCostOffset: %v", err)
	}
	// The fork's own transcript: the parent's 1.25 of history, plus 0.5 of its
	// own.
	if err := svc.SaveCostLedger("s2", "uuid-b", Ledger{Offset: 200, LastMessage: "m2", CostUSD: 1.75}); err != nil {
		t.Fatalf("SaveCostLedger: %v", err)
	}

	fork, err := svc.SessionCost("s2")
	if err != nil {
		t.Fatalf("SessionCost: %v", err)
	}
	parent, err := svc.SessionCost("s1")
	if err != nil {
		t.Fatalf("SessionCost: %v", err)
	}

	if fork != 0.5 {
		t.Errorf("fork cost = %v, want the 0.5 it spent itself", fork)
	}
	if parent != 1.25 {
		t.Errorf("parent cost = %v, want its own 1.25 untouched", parent)
	}
}

// TestAForkOfAForkOffsetsItsOwnParent: the offset is the parent's raw ledger
// row, history included, and never its netted readout — which is what keeps a
// chain of forks adding up to one conversation's spend instead of subtracting
// the same history twice.
func TestAForkOfAForkOffsetsItsOwnParent(t *testing.T) {
	svc := newCostSession(t)
	if err := svc.SaveCostLedger("s1", "uuid-a", Ledger{Offset: 100, LastMessage: "m1", CostUSD: 1.25}); err != nil {
		t.Fatalf("SaveCostLedger: %v", err)
	}
	for _, id := range []string{"s2", "s3"} {
		if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: id, Label: id, NextSeq: 3}); err != nil {
			t.Fatalf("AddSession: %v", err)
		}
	}
	// s2 forks s1's conversation and spends 0.5 of its own on top of it.
	if err := svc.SaveForkCostOffset("s2", "uuid-a"); err != nil {
		t.Fatalf("SaveForkCostOffset: %v", err)
	}
	if err := svc.SaveCostLedger("s2", "uuid-b", Ledger{Offset: 200, LastMessage: "m2", CostUSD: 1.75}); err != nil {
		t.Fatalf("SaveCostLedger: %v", err)
	}
	// s3 forks s2's, and spends 0.25.
	if err := svc.SaveForkCostOffset("s3", "uuid-b"); err != nil {
		t.Fatalf("SaveForkCostOffset: %v", err)
	}
	if err := svc.SaveCostLedger("s3", "uuid-c", Ledger{Offset: 300, LastMessage: "m3", CostUSD: 2.0}); err != nil {
		t.Fatalf("SaveCostLedger: %v", err)
	}

	cost, err := svc.SessionCost("s3")

	if err != nil {
		t.Fatalf("SessionCost: %v", err)
	}
	if cost != 0.25 {
		t.Errorf("fork of a fork = %v, want the 0.25 it spent itself", cost)
	}
}

// TestAForkNeverReportsMoneyBack: the offset is a snapshot of a conversation the
// fork's own ledger has not caught up with yet, and a negative dollar figure on
// a card is worse than a low one.
func TestAForkNeverReportsMoneyBack(t *testing.T) {
	svc := newCostSession(t)
	if err := svc.SaveCostLedger("s1", "uuid-a", Ledger{Offset: 100, LastMessage: "m1", CostUSD: 1.25}); err != nil {
		t.Fatalf("SaveCostLedger: %v", err)
	}
	if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s2", Label: "Session 2", NextSeq: 3}); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	if err := svc.SaveForkCostOffset("s2", "uuid-a"); err != nil {
		t.Fatalf("SaveForkCostOffset: %v", err)
	}

	cost, err := svc.SessionCost("s2")

	if err != nil {
		t.Fatalf("SessionCost: %v", err)
	}
	if cost != 0 {
		t.Errorf("SessionCost = %v, want 0 rather than a negative total", cost)
	}
}

// TestForkingAnUncountedConversationOffsetsNothing: a conversation lich never
// priced — the readout off while it ran, a model with no rate — has no money to
// give back, and inventing one would bill the fork below what it spent.
func TestForkingAnUncountedConversationOffsetsNothing(t *testing.T) {
	svc := newCostSession(t)
	if err := svc.SaveForkCostOffset("s1", "uuid-never-counted"); err != nil {
		t.Fatalf("SaveForkCostOffset: %v", err)
	}
	if err := svc.SaveCostLedger("s1", "uuid-b", Ledger{Offset: 200, LastMessage: "m2", CostUSD: 0.75}); err != nil {
		t.Fatalf("SaveCostLedger: %v", err)
	}

	cost, err := svc.SessionCost("s1")

	if err != nil {
		t.Fatalf("SessionCost: %v", err)
	}
	if cost != 0.75 {
		t.Errorf("SessionCost = %v, want the whole 0.75 counted", cost)
	}
}

// TestAReportedCostReplacesTheConversationsScan pins what a reported figure
// overwrites: the conversation's own row and every sub-agent row beneath it,
// since the report counts them already, and nothing of another conversation.
func TestAReportedCostReplacesTheConversationsScan(t *testing.T) {
	svc := newCostSession(t)
	for _, row := range []struct {
		transcript string
		cost       float64
	}{
		{"uuid-a", 0.25},
		{"uuid-a/agent-one.jsonl", 0.5},
		{"uuid-ab", 1},
		{"uuid-b/agent-two.jsonl", 2},
	} {
		if err := svc.SaveCostLedger("s1", row.transcript, Ledger{Offset: 512, LastMessage: "msg", CostUSD: row.cost}); err != nil {
			t.Fatalf("SaveCostLedger %s: %v", row.transcript, err)
		}
	}

	if err := svc.ReplaceConversationCost("s1", "uuid-a", Ledger{CostUSD: 0.9}); err != nil {
		t.Fatalf("ReplaceConversationCost: %v", err)
	}

	total, err := svc.SessionCost("s1")
	if err != nil {
		t.Fatalf("SessionCost: %v", err)
	}
	if want := 0.9 + 1 + 2; total != want {
		t.Errorf("SessionCost = %v, want %v: uuid-a reported, its sub-agent dropped, the rest kept", total, want)
	}
	ledger, err := svc.CostLedger("s1", "uuid-a")
	offset, lastMessage, cost := ledger.Offset, ledger.LastMessage, ledger.CostUSD
	if err != nil {
		t.Fatalf("CostLedger: %v", err)
	}
	if offset != 0 || lastMessage != "" || cost != 0.9 {
		t.Errorf("ledger = (%d, %q, %v), want (0, \"\", 0.9): nothing for a scan to resume from", offset, lastMessage, cost)
	}
}

// TestAReportedCostForAMissingSessionIsDropped mirrors SaveCostLedger's race: a
// report landing after its card was closed writes nothing.
func TestAReportedCostForAMissingSessionIsDropped(t *testing.T) {
	svc := newCostSession(t)

	if err := svc.ReplaceConversationCost("gone", "uuid-a", Ledger{CostUSD: 0.9}); err != nil {
		t.Fatalf("ReplaceConversationCost: %v", err)
	}

	if total, err := svc.SessionCost("gone"); err != nil || total != 0 {
		t.Errorf("SessionCost = %v, %v, want 0 and no row", total, err)
	}
}
