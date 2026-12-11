package store

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func TestSessionLeanRoundTrips(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "seat", Label: "Atlas #launch", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "chat", Label: "Atlas", Kind: "claude", NextSeq: 3})

	if err := svc.SetSessionLean("seat"); err != nil {
		t.Fatalf("SetSessionLean: %v", err)
	}
	if !svc.SessionLean("seat") {
		t.Error("SessionLean(seat) = false, want true")
	}
	if svc.SessionLean("chat") {
		t.Error("SessionLean(chat) = true, want false for a session never marked")
	}
	if svc.SessionLean("ghost") {
		t.Error("SessionLean(ghost) = true, want false")
	}
}

// A resumed seat is still a seat (moveBotRows moves its channel row): the
// reinsert keeps the mark.
func TestReopenWorktreeSessionCarriesLean(t *testing.T) {
	svc := newTestStore(t)
	_, _ = svc.AddProject(t.Context(), api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "base", Label: "Session 1", Kind: "claude", NextSeq: 2})
	_, _ = svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "wt1", Label: "seat", Kind: "claude", Path: "/wt/foo", NextSeq: 3})
	_ = svc.SetSessionLean("wt1")
	_, _ = svc.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: "wt1", ActiveID: "base"})

	if _, err := svc.ReopenWorktreeSession(t.Context(), api.ReopenWorktreeSessionOptions{ProjectID: "p1", Path: "/wt/foo", NewSessionID: "wt2"}); err != nil {
		t.Fatalf("ReopenWorktreeSession: %v", err)
	}
	if !svc.SessionLean("wt2") {
		t.Error("resumed session lost its lean mark")
	}
}

// A database from before the lean column marks the channel seats and routine
// sessions it already holds, which a restart reopens on their own row, and
// nothing else.
func TestOpenMarksTheSeatsAlreadyRecordedLean(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lich.db")
	svc, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = svc.Close()
	seedDB(t, path, `
DROP TABLE usage_daily; DROP TABLE usage_fork_pending; DROP TABLE usage_owed; ALTER TABLE session_costs DROP COLUMN input_tokens; ALTER TABLE session_costs DROP COLUMN output_tokens; ALTER TABLE session_costs DROP COLUMN cache_read_tokens; ALTER TABLE session_costs DROP COLUMN cache_write_tokens; ALTER TABLE session_costs DROP COLUMN priced; ALTER TABLE session_costs DROP COLUMN tokens_untracked;
ALTER TABLE sessions DROP COLUMN lean;
INSERT INTO projects (id, name, path) VALUES ('p1', 'alpha', '/src/alpha');
INSERT INTO sessions (id, project_id, label) VALUES ('atlas', 'p1', 'Atlas'), ('seat', 'p1', 'Atlas #launch'),
    ('triage', 'p1', 'Atlas triage'), ('plain', 'p1', 'Other');
INSERT INTO channels (id, project_id, name) VALUES ('c1', 'p1', 'launch');
INSERT INTO channel_members (channel_id, session_id, seat) VALUES ('c1', 'atlas', 'seat'), ('c1', 'plain', '');
INSERT INTO routines (id, session_id, name, prompt, anchor, seat) VALUES ('r1', 'atlas', 'triage', 'look', 0, 'triage');
PRAGMA user_version = `+strconv.Itoa(versionBefore(t, addSessionLean)))
	svc, err = open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	for id, want := range map[string]bool{"seat": true, "triage": true, "atlas": false, "plain": false} {
		if got := svc.SessionLean(id); got != want {
			t.Errorf("SessionLean(%s) = %v, want %v", id, got, want)
		}
	}
}
