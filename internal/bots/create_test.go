package bots

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// A session creates a separate bot: a session of its own born on what it
// names, with its role, look and instructions, and a home that is not the
// caller's. A provider born on no model or effort refuses one it is given.
func TestCreateOwnOpensABot(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newRigOf(t, kind, "maker")
			o := api.CreateBotOptions{From: "maker", Name: "Scout", Role: "Triage", Look: api.Looks[1], Instructions: "Read the inbox."}
			if providers.TakesModel(kind) {
				o.Model = "small"
			}
			if providers.TakesEffort(kind) {
				o.Effort = "low"
			}
			made, err := r.CreateOwn(t.Context(), o)
			if err != nil {
				t.Fatal(err)
			}
			if made.Label != "Scout" || len(r.sp.born) != 1 || r.sp.born[0].Model != o.Model || r.sp.born[0].Effort != o.Effort {
				t.Fatalf("made %+v, born %+v; want Scout on %q/%q", made, r.sp.born, o.Model, o.Effort)
			}
			bot, ok, err := r.db.Bot(made.ID)
			if err != nil || !ok || bot.Role != "Triage" || bot.Look != api.Looks[1] {
				t.Fatalf("bot %+v ok=%v err=%v; want role Triage and the look asked", bot, ok, err)
			}
			text, err := os.ReadFile(filepath.Join(r.homeOf(made.ID), instructionsFile))
			if err != nil || !strings.Contains(string(text), "# Triage") || !strings.Contains(string(text), "Read the inbox.") {
				t.Fatalf("instructions %q, %v; want the role heading and the text", text, err)
			}
			if _, isBot, _ := r.db.Bot("maker"); isBot {
				t.Fatal("the caller became a bot")
			}
		})
	}
}

func TestCreateOwnRefuses(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind string
		o    api.CreateBotOptions
	}{
		{"no name", "claude", api.CreateBotOptions{Role: "Triage"}},
		{"no role", "claude", api.CreateBotOptions{Name: "Scout"}},
		{"role too long", "claude", api.CreateBotOptions{Name: "Scout", Role: strings.Repeat("x", roleLimit+1)}},
		{"bad look", "claude", api.CreateBotOptions{Name: "Scout", Role: "Triage", Look: "nobody"}},
		{"no such caller", "claude", api.CreateBotOptions{From: "ghost", Name: "Scout", Role: "Triage"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRigOf(t, tc.kind, "maker")
			if tc.o.From == "" {
				tc.o.From = "maker"
			}
			if _, err := r.CreateOwn(t.Context(), tc.o); err == nil {
				t.Fatal("a bot was created")
			}
			if len(r.sp.born) != 0 {
				t.Fatalf("a session was opened for a refused bot: %+v", r.sp.born)
			}
		})
	}
	for _, kind := range providerKinds() {
		if providers.TakesModel(kind) && providers.TakesEffort(kind) {
			continue
		}
		t.Run("model the agent cannot take/"+kind, func(t *testing.T) {
			r := newRigOf(t, kind, "maker")
			o := api.CreateBotOptions{From: "maker", Name: "Scout", Role: "Triage", Model: "small", Effort: "low"}
			if _, err := r.CreateOwn(t.Context(), o); err == nil || len(r.sp.born) != 0 {
				t.Fatalf("err %v, born %+v; want a refusal before any session opens", err, r.sp.born)
			}
		})
	}
}
