//go:build !windows

package chat

import (
	"slices"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// Only a conversation of this agent, profile and folder that still resumes is
// offered: one from another worktree would open on the wrong files.
func TestRecentListsOnlyWhatResumesHere(t *testing.T) {
	r := newRig(t, providers.Claude)
	park := func(session, kind, path, conversation string) {
		t.Helper()
		ctx := t.Context()
		if _, err := r.db.AddSession(ctx, api.AddSessionOptions{ProjectID: "p1", SessionID: session, Label: "label " + session, Kind: kind, Path: path, NextSeq: 3}); err != nil {
			t.Fatalf("AddSession: %v", err)
		}
		if err := r.db.SetProviderSession(session, conversation); err != nil {
			t.Fatalf("SetProviderSession: %v", err)
		}
		if _, err := r.db.CloseSession(ctx, api.ParkSessionOptions{ProjectID: "p1", SessionID: session}); err != nil {
			t.Fatalf("CloseSession: %v", err)
		}
	}
	for _, id := range []string{"here", "elsewhere", "other-agent", "open-elsewhere"} {
		r.writeClaudeTranscript(id, `{"type":"user","message":{"content":"hi"},"timestamp":"2026-12-02T13:26:20Z"}`)
	}
	park("a", providers.Claude, "", "here")
	park("b", providers.Claude, t.TempDir(), "elsewhere")
	park("c", providers.Codex, "", "other-agent")
	park("d", providers.Claude, "", "pruned")
	park("e", providers.Claude, "", "open-elsewhere")
	if _, err := r.db.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "f", Label: "F", Kind: providers.Claude, NextSeq: 4}); err != nil {
		t.Fatal(err)
	}
	if err := r.db.SetProviderSession("f", "open-elsewhere"); err != nil {
		t.Fatal(err)
	}

	got, err := r.svc.Recent(t.Context(), api.ChatRecentOptions{ID: "s1"})
	if err != nil {
		t.Fatalf("Recent: %v", err)
	}
	if len(got) != 1 || got[0].Conversation != "here" || got[0].Label != "label a" || got[0].ClosedAt == 0 {
		t.Errorf("Recent = %+v, want the one conversation of this folder", got)
	}
}

// Sessions a bot or another agent opened in the folder would push the
// person's own out of the three rows. The person's fork names the session it
// came from too, and stays.
func TestRecentLeavesOutWhatAnotherSessionOpened(t *testing.T) {
	r := newRig(t, providers.Claude)
	ctx := t.Context()
	park := func(session, origin string, forked bool) {
		t.Helper()
		r.writeClaudeTranscript("conv-"+session, `{"type":"user","message":{"content":"hi"},"timestamp":"2026-12-02T13:26:20Z"}`)
		if _, err := r.db.AddSessionFrom(ctx, api.AddSessionFromOptions{ProjectID: "p1", SessionID: session, Label: session, Kind: providers.Claude, NextSeq: 3, OriginID: origin}); err != nil {
			t.Fatalf("AddSessionFrom: %v", err)
		}
		if forked {
			if _, err := r.db.MarkForked(ctx, api.SessionIDOptions{ID: session}); err != nil {
				t.Fatalf("MarkForked: %v", err)
			}
		}
		if err := r.db.SetProviderSession(session, "conv-"+session); err != nil {
			t.Fatalf("SetProviderSession: %v", err)
		}
		if _, err := r.db.CloseSession(ctx, api.ParkSessionOptions{ProjectID: "p1", SessionID: session}); err != nil {
			t.Fatalf("CloseSession: %v", err)
		}
	}
	park("mine", "", false)
	park("my-fork", "s1", true)
	// closed last, and enough of them to fill the whole list
	for _, id := range []string{"worker-1", "worker-2", "worker-3"} {
		park(id, "s1", false)
	}

	got, err := r.svc.Recent(ctx, api.ChatRecentOptions{ID: "s1"})
	if err != nil {
		t.Fatalf("Recent: %v", err)
	}
	var labels []string
	for _, c := range got {
		labels = append(labels, c.Label)
	}
	slices.Sort(labels)
	if !slices.Equal(labels, []string{"mine", "my-fork"}) {
		t.Errorf("Recent = %q, want the person's own", labels)
	}
}

// A project with no session asks by project and agent, and is told which
// parked card holds each conversation, to open that card.
func TestRecentForAProjectWithNoSession(t *testing.T) {
	r := newRig(t, providers.Claude)
	ctx := t.Context()
	r.writeClaudeTranscript("here", `{"type":"user","message":{"content":"hi"},"timestamp":"2026-12-02T13:26:20Z"}`)
	if _, err := r.db.AddSession(ctx, api.AddSessionOptions{ProjectID: "p1", SessionID: "a", Label: "label a", Kind: providers.Claude, NextSeq: 3}); err != nil {
		t.Fatal(err)
	}
	if err := r.db.SetProviderSession("a", "here"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.CloseSession(ctx, api.ParkSessionOptions{ProjectID: "p1", SessionID: "a"}); err != nil {
		t.Fatal(err)
	}
	got, err := r.svc.Recent(ctx, api.ChatRecentOptions{ProjectID: "p1", Kind: providers.Claude})
	if err != nil {
		t.Fatalf("Recent: %v", err)
	}
	if len(got) != 1 || got[0].SessionID != "a" || got[0].Conversation != "here" {
		t.Errorf("Recent = %+v, want the parked card a", got)
	}
	if other, err := r.svc.Recent(ctx, api.ChatRecentOptions{ProjectID: "p1", Kind: providers.Codex}); err != nil || len(other) != 0 {
		t.Errorf("Codex's Recent = %+v, %v", other, err)
	}
}
