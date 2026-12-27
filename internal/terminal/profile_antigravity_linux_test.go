package terminal

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/xdgprofile"
	"github.com/lichdotdev/lich/testexec"
)

func TestAntigravityProfilesOwnConversationsTrustAndEnv(t *testing.T) {
	home := xdgMachine(t)
	work, err := xdgprofile.Antigravity.Create("Work")
	if err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	wt := filepath.Join(t.TempDir(), "wt")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	resolvedRepo := resolved(t, repo)
	writeAntigravitySettings(t, home, map[string]any{antigravityTrustKey: []string{resolvedRepo}})

	// Plant a conversation in Personal and one in the Work profile.
	plantDB(t, filepath.Join(home, ".gemini", "antigravity-cli", "conversation_summaries.db"),
		`CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, preview TEXT, workspace_uris TEXT, parent_conversation_id TEXT)`,
		fmt.Sprintf(`INSERT INTO conversation_summaries VALUES ('p1', 'Personal', '', '["file://%s"]', '')`, repo))
	plant(t, filepath.Join(home, ".gemini", "antigravity-cli", "conversations", "p1.db"), "db")

	workState := filepath.Join(work.Dir, ".gemini", "antigravity-cli")
	plantDB(t, filepath.Join(workState, "conversation_summaries.db"),
		`CREATE TABLE conversation_summaries (conversation_id TEXT, title TEXT, preview TEXT, workspace_uris TEXT, parent_conversation_id TEXT)`,
		fmt.Sprintf(`INSERT INTO conversation_summaries VALUES ('w1', 'Work', '', '["file://%s"]', '')`, repo))
	plant(t, filepath.Join(workState, "conversations", "w1.db"), "db")
	plant(t, filepath.Join(workState, "brain", "w1", ".system_generated", "logs", "transcript.jsonl"), "{}\n")

	if _, ok := antigravityConversationPath("w1"); !ok {
		t.Fatal("antigravityConversationPath did not find conversation in profile")
	}
	if _, ok := antigravityTranscriptPath("w1"); !ok {
		t.Fatal("antigravityTranscriptPath did not find transcript in profile")
	}

	got := map[string]string{}
	for _, c := range antigravityConversations() {
		got[c.ID] = c.Profile
	}
	if len(got) != 2 || got["p1"] != "" || got["w1"] != work.Slug {
		t.Fatalf("antigravityConversations = %v", got)
	}

	inheritAntigravityTrust(providers.Antigravity, repo, work.Dir, false)
	doc := readAntigravityDoc(t, work.Dir)
	if len(doc.TrustedWorkspaces) != 1 || doc.TrustedWorkspaces[0] != resolvedRepo {
		t.Fatalf("profile trustedWorkspaces = %v, want %q", doc.TrustedWorkspaces, resolvedRepo)
	}

	log := filepath.Join(t.TempDir(), "spawns")
	bin := filepath.Join(t.TempDir(), "fake-agy")
	script := fmt.Sprintf("#!/bin/sh\necho \"$HOME|${AGY_CLI_FORCE_FILE_TOKEN_STORAGE:-}|${GEMINI_API_KEY:-}\" >> %q\nsleep 30\n", log)
	if err := testexec.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	svc := New(stubBins{bin: bin, profile: work.Slug, movedProfiles: map[string]string{}},
		[]string{"GEMINI_API_KEY=leak"}, events.New())
	t.Cleanup(func() { _, _ = svc.Close(t.Context(), api.SessionIDOptions{ID: "s1"}) })
	if _, err := svc.Start(t.Context(), api.StartOptions{
		ID: "s1", ProjectID: "p1", Cwd: repo, Kind: providers.Antigravity, Cols: 80, Rows: 24,
	}); err != nil {
		t.Fatalf("Start = %v", err)
	}
	waitFor(t, func() bool { return len(spawnLines(t, log)) == 1 }, "the Antigravity spawn")
	want := work.Dir + "|1|"
	if got := spawnLines(t, log)[0]; got != want {
		t.Fatalf("spawn env = %q, want %q", got, want)
	}
}
