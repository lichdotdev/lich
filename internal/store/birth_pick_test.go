package store

import (
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// A model and effort picked before the session exists are its birth values,
// over the preference, which stays as it was. A terminal takes neither.
func TestAPickedModelAndEffortAreTheBirthValues(t *testing.T) {
	for _, kind := range []string{providers.Claude, providers.Codex, providers.OpenCode, providers.OMP, providers.Antigravity, providers.Kiro, providers.Cursor, providers.Crush} {
		t.Run(kind, func(t *testing.T) {
			svc := newTestStore(t)
			chat := true
			svc.SetChatKinds(func(string, string) bool { return chat })
			ctx := t.Context()
			if _, err := svc.AddProject(ctx, api.AddProjectOptions{ID: "p1", Name: "alpha", Path: "/tmp/alpha"}); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.SetSetting(ctx, api.SetSettingOptions{Key: modelKey(kind), Value: "preferred"}); err != nil {
				t.Fatal(err)
			}
			add := func(id, model, effort string) {
				t.Helper()
				if _, err := svc.AddSessionInFolder(ctx, api.AddSessionInFolderOptions{ProjectID: "p1", SessionID: id, Label: id, Kind: kind, NextSeq: 2, Model: model, Effort: effort}); err != nil {
					t.Fatal(err)
				}
			}
			add("picked", "mine", "high")
			add("default", "", "")
			chat = false
			add("terminal", "mine", "high")
			for id, want := range map[string][2]string{"picked": {"mine", "high"}, "default": {"preferred", ""}, "terminal": {"", ""}} {
				if got := [2]string{svc.SessionModel(id), svc.SessionEffort(id)}; got != want {
					t.Errorf("%s born on %v, want %v", id, got, want)
				}
			}
		})
	}
}
