package bots

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// providerKinds is every provider, for the tables below.
func providerKinds() []string {
	var kinds []string
	for _, p := range providers.Registry {
		kinds = append(kinds, p.ID)
	}
	return kinds
}

// A routine with a model of its own runs in a session of its own, born on it
// and reused run after run; its run is the bot's, with where and on what it
// ran. A provider that is born on no model refuses one.
func TestRoutineWithItsOwnModelRunsApart(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newRigOf(t, kind, "atlas")
			r.bot(t, "atlas")
			rt := api.Routine{SessionID: "atlas", Name: "triage", Every: 30, Prompt: "look around", Model: "small"}
			if providers.TakesEffort(kind) {
				rt.Effort = "low"
			}
			_, err := r.SaveRoutine(t.Context(), api.SaveRoutineOptions{Routine: rt})
			if !providers.TakesModel(kind) {
				if err == nil {
					t.Fatal("a model was saved for a provider born on none")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			r.advance(30 * time.Minute)
			on := r.sp.list(func(sp *seats) []string { return sp.opened })
			if len(r.sp.on) != 1 || r.sp.on[0].Model != "small" || r.sp.on[0].Effort != rt.Effort || len(on) != 0 {
				t.Fatalf("opened %+v, want one session on the routine's model and effort", r.sp.on)
			}
			chat := "atlas-on-1"
			if !r.db.SessionLean(chat) {
				t.Error("the routine's session was born with the person's MCP servers and memory, want lich's alone")
			}
			if sent := r.f.sent(chat); len(sent) != 1 || !strings.Contains(sent[0], "look around") {
				t.Fatalf("routine's session got %q, want its notice", sent)
			}
			if sent := r.f.sent("atlas"); slices.ContainsFunc(sent, func(s string) bool { return strings.Contains(s, "look around") }) {
				t.Fatal("the bot's own session got the routine's notice")
			}
			r.turn(chat, "Three PRs wait.\n\n- #1\n- #2", stateDone)
			runs := r.runs(t, "atlas")
			if len(runs) != 1 || runs[0].Chat != chat || runs[0].Model != "small" || runs[0].Effort != rt.Effort ||
				runs[0].Outcome != api.RunReported || runs[0].Summary != "Three PRs wait.\n\n- #1\n- #2" {
				t.Fatalf("runs = %+v, want one reported from the routine's session, whole report kept", runs)
			}
			r.advance(30 * time.Minute)
			if len(r.sp.on) != 1 || len(r.f.sent(chat)) != 2 {
				t.Fatalf("second run opened %d sessions, delivered %d; want the same session again", len(r.sp.on), len(r.f.sent(chat)))
			}
		})
	}
}

// Moving a bot to another provider gives it a new session under its name,
// with its role, routines, history and home; the chat it leaves stays open
// under its provider's name, its seats close, and routines lose the models of
// the provider they named.
func TestSetRuntimeMovesTheBot(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newRig(t, "atlas")
			r.bot(t, "atlas")
			r.routine(t, "atlas", api.Routine{Every: 30, Model: "opus"})
			r.advance(30 * time.Minute)
			r.turn("atlas-on-1", "done", stateDone)
			before, _, _ := r.db.Bot("atlas")

			if _, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: "atlas", Kind: kind}); err != nil {
				t.Fatal(err)
			}
			if kind == "claude" {
				if len(r.sp.on) != 1 {
					t.Fatalf("the same runtime opened %d sessions, want none", len(r.sp.on)-1)
				}
				return
			}
			moved := "atlas-on-2"
			if r.db.SessionLean(moved) {
				t.Error("the bot's moved chat was born lean, want the person's own MCP servers and memory")
			}
			bot, ok, err := r.db.Bot(moved)
			if err != nil || !ok || bot.Former != "atlas" || bot.Home != before.Home || bot.Role != before.Role {
				t.Fatalf("bot = %+v, %v, %v; want the bot in its new session, Former atlas, same home", bot, ok, err)
			}
			if _, still, _ := r.db.Bot("atlas"); still {
				t.Fatal("the chat it left is still the bot")
			}
			if r.db.SessionLabel(moved) != "atlas" || r.db.SessionKind(moved) != kind {
				t.Fatalf("new session %q on %q, want atlas on %s", r.db.SessionLabel(moved), r.db.SessionKind(moved), kind)
			}
			if got := r.db.SessionLabel("atlas"); got != "atlas (Claude Code)" {
				t.Fatalf("left chat named %q, want its provider beside the name", got)
			}
			routines, _ := r.db.Routines()
			if len(routines) != 1 || routines[0].SessionID != moved || routines[0].Model != "" || routines[0].Seat != "" {
				t.Fatalf("routines = %+v, want moved, without the old provider's model or session", routines)
			}
			if !slices.Contains(r.sp.list(func(sp *seats) []string { return sp.closed }), "atlas-on-1") {
				t.Fatal("the routine's session on the old provider stays open")
			}
			if runs := r.runs(t, moved); len(runs) != 1 {
				t.Fatalf("history = %+v, want the run before the move", runs)
			}
			eventually(t, "the new session told it is a bot", func() bool { return len(r.f.sent(moved)) > 0 })
			if sent := r.f.sent(moved); len(sent) != 1 || !strings.Contains(sent[0], "You are now a bot") {
				t.Fatalf("new session got %q, want the bot notice", sent)
			}
		})
	}
}

// The chat a bot left writes it a handoff note when the person asks; no other
// session can be asked.
func TestHandOverAsksTheChatTheBotLeft(t *testing.T) {
	r := newRig(t, "atlas", "other")
	r.bot(t, "atlas")
	if _, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: "atlas", Kind: "codex", Model: "gpt"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.HandOver(t.Context(), api.SessionIDOptions{ID: "atlas"}); err != nil {
		t.Fatal(err)
	}
	sent := r.f.sent("atlas")
	if last := sent[len(sent)-1]; !strings.Contains(last, "atlas now runs in a new session on Codex") || !strings.Contains(last, "send_to_session") {
		t.Fatalf("left chat got %q, want the handoff ask", last)
	}
	if _, err := r.HandOver(t.Context(), api.SessionIDOptions{ID: "other"}); err == nil {
		t.Fatal("a session no bot left was asked for a handoff")
	}
}

// The session a routine runs in on a model of its own is its bot's to act
// for: a routine or a role it sets is the bot's, and it may not drop the role,
// which would close it mid-turn. A provider born on no model has no such
// session.
func TestRoutineSessionActsForItsBot(t *testing.T) {
	for _, kind := range providerKinds() {
		if !providers.TakesModel(kind) {
			continue
		}
		t.Run(kind, func(t *testing.T) {
			r := newRigOf(t, kind, "atlas")
			r.bot(t, "atlas")
			own, err := r.SaveOwnRoutine(t.Context(), api.SaveOwnRoutineOptions{From: "atlas", Routine: api.Routine{Name: "triage", Every: 30, Prompt: "look around", Model: "small"}})
			if err != nil {
				t.Fatal(err)
			}
			r.advance(30 * time.Minute)
			chat := "atlas-on-1"
			if len(r.f.sent(chat)) != 1 {
				t.Fatalf("routine's session got %q, want its notice", r.f.sent(chat))
			}
			saved, err := r.SaveOwnRoutine(t.Context(), api.SaveOwnRoutineOptions{From: chat, Routine: api.Routine{Name: "standup", Clock: "09:00", Prompt: "p"}})
			if err != nil || saved.SessionID != "atlas" {
				t.Fatalf("saved %+v, %v; want a routine of atlas", saved, err)
			}
			for name, call := range map[string]func() error{
				"delete": func() error {
					_, err := r.DeleteOwnRoutine(t.Context(), api.OwnRoutineIDOptions{From: chat, ID: own.ID})
					return err
				},
				"change its model": func() error {
					edit := own
					edit.Model = "big"
					_, err := r.SaveOwnRoutine(t.Context(), api.SaveOwnRoutineOptions{From: chat, Routine: edit})
					return err
				},
			} {
				if err := call(); !errors.Is(err, errFromRoutineSeat) {
					t.Fatalf("%s from the routine's own session: %v, want it refused", name, err)
				}
			}
			if closed := r.sp.list(func(sp *seats) []string { return sp.closed }); len(closed) != 0 {
				t.Fatalf("closed %v after a refusal", closed)
			}
			if _, err := r.SetOwnRole(t.Context(), api.SetOwnRoleOptions{From: chat, Role: "Scout"}); err != nil {
				t.Fatal(err)
			}
			if _, err := r.SetOwnRole(t.Context(), api.SetOwnRoleOptions{From: chat, Role: ""}); err == nil {
				t.Fatal("a routine's session dropped its bot's role")
			}
			bots, err := r.List(t.Context(), api.None{})
			if err != nil || len(bots) != 1 || bots[0].SessionID != "atlas" || bots[0].Role != "Scout" || len(bots[0].Routines) != 2 {
				t.Fatalf("bots = %+v %v, want atlas alone, as Scout, with both routines", bots, err)
			}
		})
	}
}
