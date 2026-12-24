package spawn

import (
	"errors"
	"slices"
	"testing"
)

// A seat is a handoff successor that also keeps its member's files, written
// before the agent starts so its sandbox can reach them.
func TestOpenSeatSharesTheMembersFiles(t *testing.T) {
	svc, sessions, _, term, _ := newService(t)
	sessions.filesKeys = map[string]string{"s1": "files-of-s1"}
	sessions.projects[0].Sessions[0].Path = "/wt/bot"

	opened, err := svc.OpenSeat(t.Context(), "s1", "Forge #launch")
	if err != nil {
		t.Fatalf("OpenSeat: %v", err)
	}
	if sessions.filesKeys[opened.ID] != "files-of-s1" {
		t.Errorf("files key %q, want the member's", sessions.filesKeys[opened.ID])
	}
	if opened.Label != "Forge #launch" {
		t.Errorf("label %q, want the seat named at birth", opened.Label)
	}
	if got := sessions.projects[0].Sessions[len(sessions.projects[0].Sessions)-1]; got.ID == opened.ID && got.Label != "Forge #launch" {
		t.Errorf("stored label %q, want the seat's", got.Label)
	}
	if !sessions.lean[opened.ID] {
		t.Error("the seat was not marked lean, want it born with lich's MCP servers alone")
	}
	if len(term.spawns) != 1 || term.spawns[0].cwd != "/wt/bot" || opened.Kind != "codex" {
		t.Errorf("spawns %+v, kind %q; want one start in the member's checkout on its provider", term.spawns, opened.Kind)
	}
}

// A session serves the bot it is opened for while its agent starts and no
// longer, a start that fails included; one that only works for it never does.
func TestASeatServesItsBotOnlyWhileItOpens(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		open func(svc *Service) error
		want bool
	}{
		{"a seat", nil, func(svc *Service) error { _, err := svc.OpenSeat(t.Context(), "s1", "seat"); return err }, true},
		{"a seat that fails to start", errors.New("no pty"), func(svc *Service) error { _, err := svc.OpenSeat(t.Context(), "s1", "seat"); return err }, true},
		{"a bot's new session", nil, func(svc *Service) error {
			_, err := svc.OpenSeatOn(t.Context(), SeatOptions{Member: "s1", Label: "moved"})
			return err
		}, true},
		{"a new bot", nil, func(svc *Service) error {
			_, err := svc.OpenBot(t.Context(), SeatOptions{Member: "s1", Label: "new"})
			return err
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, sessions, _, term, _ := newService(t)
			term.err = tc.err
			var during []string
			term.starting = func() { during = slices.Clone(sessions.opening) }
			if err := tc.open(svc); (err != nil) != (tc.err != nil) {
				t.Fatalf("open: %v", err)
			}
			if !tc.want {
				if len(sessions.opening) != 0 {
					t.Errorf("marked %v", sessions.opening)
				}
				return
			}
			id := term.spawns[0].id
			if !slices.Equal(during, []string{id + " for s1"}) || !slices.Equal(sessions.opening, []string{id + " for s1", id + " opened"}) {
				t.Errorf("during the start %v, after it %v", during, sessions.opening)
			}
		})
	}
}

// A restart resumes the conversation the provider still holds, and starts an
// empty one when it pruned it.
func TestRestartResumesWhileTheProviderHoldsTheConversation(t *testing.T) {
	svc, sessions, _, term, _ := newService(t)
	sessions.projects[0].Sessions[0].ProviderSessionID = "conv-1"

	if err := svc.Restart(t.Context(), "s1"); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	term.gone = map[string]bool{"conv-1": true}
	if err := svc.Restart(t.Context(), "s1"); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if len(term.spawns) != 2 || term.spawns[0].resume != "conv-1" || term.spawns[1].resume != "" || term.spawns[0].cwd != "/src/lich" {
		t.Fatalf("spawns %+v, want a resume of conv-1 in the project, then an empty start", term.spawns)
	}
	if err := svc.Restart(t.Context(), "nope"); err == nil {
		t.Fatal("a session nobody holds was restarted")
	}
}

// A seat born on its own provider, model and effort keeps its member's files
// and checkout: a bot moved to another provider, or a routine's own session.
func TestOpenSeatOnIsBornOnWhatItNames(t *testing.T) {
	svc, sessions, _, _, _ := newService(t)
	sessions.filesKeys = map[string]string{"s1": "files-of-s1"}

	opened, err := svc.OpenSeatOn(t.Context(), SeatOptions{Member: "s1", Label: "Atlas", Kind: "claude", Model: "opus", Effort: "high"})
	if err != nil {
		t.Fatalf("OpenSeatOn: %v", err)
	}
	if opened.Kind != "claude" || opened.Label != "Atlas" {
		t.Errorf("kind %q, label %q; want claude, Atlas", opened.Kind, opened.Label)
	}
	if sessions.models[opened.ID] != "opus" || sessions.efforts[opened.ID] != "high" {
		t.Errorf("model %q, effort %q; want opus, high", sessions.models[opened.ID], sessions.efforts[opened.ID])
	}
	if sessions.filesKeys[opened.ID] != "files-of-s1" {
		t.Errorf("files key %q, want the member's", sessions.filesKeys[opened.ID])
	}
	if sessions.lean[opened.ID] {
		t.Error("a bot's moved chat was marked lean, want it born as the person's own session")
	}
	routine, err := svc.OpenLeanSeat(t.Context(), SeatOptions{Member: "s1", Label: "Atlas triage", Model: "haiku"})
	if err != nil {
		t.Fatalf("OpenLeanSeat: %v", err)
	}
	if !sessions.lean[routine.ID] || sessions.models[routine.ID] != "haiku" || sessions.filesKeys[routine.ID] != "files-of-s1" {
		t.Errorf("lean %v, model %q, files key %q; want a lean seat on haiku sharing the member's files",
			sessions.lean[routine.ID], sessions.models[routine.ID], sessions.filesKeys[routine.ID])
	}
}

// A seat is born in the profile it names, on its member's own provider or on
// another: a bot moved to a login of its own. Naming none keeps the member's.
func TestOpenSeatOnIsBornInTheProfileItNames(t *testing.T) {
	for _, tc := range []struct{ name, kind, profile, want string }{
		{"member's own", "", "", "work"},
		{"named, same provider", "claude", "play", "play"},
		{"named, other provider", "opencode", "play", "play"},
		{"other provider, none named", "opencode", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, sessions, _, _, _ := newService(t)
			sessions.profiles = map[string]string{"s1": "work"}
			opened, err := svc.OpenSeatOn(t.Context(), SeatOptions{Member: "s1", Kind: tc.kind, Profile: tc.profile})
			if err != nil {
				t.Fatalf("OpenSeatOn: %v", err)
			}
			if got := sessions.profiles[opened.ID]; got != tc.want {
				t.Errorf("profile %q, want %q", got, tc.want)
			}
		})
	}
}
