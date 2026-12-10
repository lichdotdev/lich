package store

import (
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
