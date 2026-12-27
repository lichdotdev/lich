//go:build !windows

package chat

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/testexec"
)

// crushBin is a Crush that answers --version with version and refuses acp, as
// 0.100.0 does.
func crushBin(t *testing.T, version string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "crush")
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo \"crush version v" + version + "\"; exit; fi\necho 'Unknown command \"acp\" for \"crush\".' >&2\nexit 1\n"
	if err := testexec.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestCrushHasAChatFromItsVersionOn: the window is offered Crush's chat, and a
// project's sessions are drawn as one, only on a Crush that has `crush acp`,
// each by the binary it runs.
func TestCrushHasAChatFromItsVersionOn(t *testing.T) {
	r := newRig(t, providers.Crush)
	offered := func() bool {
		kinds, err := r.svc.Kinds(t.Context(), api.None{})
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(kinds, providers.Crush)
	}
	if !offered() || r.svc.Offers(providers.Crush, "p1") != nil {
		t.Error("Crush 1.2.1 is offered no chat")
	}
	project := api.SetSettingOptions{Key: "provider.crush.bin", ProjectID: "p1", Value: crushBin(t, "0.100.0")}
	if _, err := r.db.SetSetting(t.Context(), project); err != nil {
		t.Fatal(err)
	}
	if !offered() || r.svc.Offers(providers.Crush, "p1") == nil {
		t.Error("a project on an older Crush is offered Global's chat")
	}
	if _, err := r.db.SetSetting(t.Context(), api.SetSettingOptions{Key: "provider.crush.bin", Value: crushBin(t, "1.1.0")}); err != nil {
		t.Fatal(err)
	}
	if offered() {
		t.Error("Crush 1.1.0 is offered a chat")
	}
}

// TestAChatOnADowngradedCrushSaysWhy: a session left on its chat under a Crush
// that no longer has one names the version instead of a process that died, and
// goes back to its terminal.
func TestAChatOnADowngradedCrushSaysWhy(t *testing.T) {
	r := newRig(t, providers.Crush)
	_ = r.db.SetSessionView("s1", api.ViewChat)
	_, _ = r.db.SetSetting(t.Context(), api.SetSettingOptions{Key: "provider.crush.bin", Value: crushBin(t, "0.100.0")})
	if _, err := r.svc.History(t.Context(), api.SessionIDOptions{ID: "s1"}); err == nil || !strings.Contains(err.Error(), providers.CrushACPVersion) {
		t.Errorf("History = %v, want the version its chat takes", err)
	}
	if err := r.setView(api.ViewTerminal); err != nil {
		t.Errorf("SetView(terminal): %v", err)
	}
	if view := r.db.SessionView("s1"); view != api.ViewTerminal {
		t.Errorf("view = %q, want the terminal", view)
	}
}

// TestCrushSaysWhyInData: Crush's error message is its code's name, and the
// reason is in data.
func TestCrushSaysWhyInData(t *testing.T) {
	r := newChat(t, providers.Crush)
	r.prompt("quota")
	r.turnEnd(0)
	if it := r.mustItem(api.ItemNotice, "quota exhausted"); strings.Contains(it.Text, "Internal error") {
		t.Errorf("notice = %q", it.Text)
	}
}

// TestCrushQuestions: Crush's questions come in required's order with their
// context ahead of them, a yes or no as its two options, and go back as the
// form's own types, the person's words standing in the question's own field.
func TestCrushQuestions(t *testing.T) {
	r := newChat(t, providers.Crush)
	r.prompt("question-crush")
	q := r.waitingQuestion()
	asks := q.Question.Questions
	if len(asks) != 4 || asks[0].Text != "The logo needs one.\n\nWhich color?" || asks[0].Header != "" || asks[0].Options[0].Description != "warm" ||
		asks[1].Text != "Proceed?" || !asks[1].YesNo || len(asks[1].Options) != 2 || asks[2].Text != "Which sizes?" || asks[3].Text != "Which shape?" {
		t.Fatalf("question = %+v", asks)
	}
	answers := []api.ChatAskAnswer{{Picked: []string{"Blue"}}, {Picked: []string{api.OfferNo}}, {Picked: []string{"Large"}, Other: "tiny"}, {Other: "a star"}}
	if err := r.reply(q.ID, api.ChatQReplied{Answers: answers}); err != nil {
		t.Fatalf("Reply: %v", err)
	}
	r.turnEnd(0)
	r.mustItem(api.ItemAgent, `elicit:{"action":"accept","content":{"a1":["l","tiny"],"b2":"a star","c8":false,"f5":"b"}}`)
}

// TestCrushsModesThatNeverAskAreMarked: the modes Crush asks nothing in carry
// the mark that keeps Shift+Tab out of them, and the others do not.
func TestCrushsModesThatNeverAskAreMarked(t *testing.T) {
	t.Setenv(fakeLegacyEnv, "1")
	r := newChat(t, providers.Crush)
	mode, _ := r.option(api.OptionMode)
	var marked []string
	for _, c := range mode.Choices {
		if c.Danger {
			marked = append(marked, c.ID)
		}
	}
	if len(mode.Choices) != 4 || !slices.Equal(marked, crushNeverAsks) {
		t.Errorf("modes = %+v, want yolo and sysadmin marked", mode.Choices)
	}
}
