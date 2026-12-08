package main

import (
	"slices"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

func TestParseRoutineWhen(t *testing.T) {
	cases := []struct {
		in    string
		every int
		clock string
		ok    bool
	}{
		{"30m", 30, "", true},
		{"2h", 120, "", true},
		{"1h30", 90, "", true},
		{" 1H30M ", 90, "", true},
		{"09:00", 0, "09:00", true},
		{"9:05", 0, "09:05", true},
		{"30", 0, "", false},
		{"30s", 0, "", false},
		{"25:00", 0, "", false},
		{"", 0, "", false},
	}
	for _, c := range cases {
		every, clock, ok := parseRoutineWhen(c.in)
		if every != c.every || clock != c.clock || ok != c.ok {
			t.Errorf("parseRoutineWhen(%q) = %d, %q, %v; want %d, %q, %v", c.in, every, clock, ok, c.every, c.clock, c.ok)
		}
	}
}

func TestRoutineFromForm(t *testing.T) {
	r, ok := routineFromForm("s1", "r1", " Triage ", "1h", "Mon, wednesday", "09:00 - 18:00", " look at issues ", "")
	if !ok {
		t.Fatal("a complete form must make a routine")
	}
	want := api.Routine{ID: "r1", SessionID: "s1", Name: "Triage", Every: 60, Days: []int{1, 3}, ActiveFrom: "09:00", ActiveTo: "18:00", Prompt: "look at issues"}
	if r.ID != want.ID || r.SessionID != want.SessionID || r.Name != want.Name || r.Every != want.Every ||
		!slices.Equal(r.Days, want.Days) || r.ActiveFrom != want.ActiveFrom || r.ActiveTo != want.ActiveTo || r.Prompt != want.Prompt {
		t.Fatalf("routine = %+v, want %+v", r, want)
	}
	for name, form := range map[string][]string{
		"no name":   {"", "1h", "", "", "p"},
		"no prompt": {"n", "1h", "", "", " "},
		"bad when":  {"n", "soon", "", "", "p"},
		"bad day":   {"n", "1h", "funday", "", "p"},
		"bad hours": {"n", "1h", "", "09:00", "p"},
	} {
		if _, ok := routineFromForm("s1", "", form[0], form[1], form[2], form[3], form[4], ""); ok {
			t.Errorf("%s: form made a routine", name)
		}
	}
	if got := daysText([]int{0, 6}); got != "sun,sat" {
		t.Errorf("daysText = %q", got)
	}
}

func TestBotsStoreHoldsTurnUntilOutcome(t *testing.T) {
	var s botsStore
	if hold, _ := s.holdTurn("a", false); hold {
		t.Fatal("a turn with no run is not held")
	}
	if hold, quiet := s.holdTurn("a", true); !hold || quiet {
		t.Fatalf("running turn: hold=%v quiet=%v, want held and undecided", hold, quiet)
	}
	if !s.runEnded("a", api.RunQuiet) {
		t.Fatal("the outcome must find the held turn")
	}
	if s.runEnded("a", api.RunReported) {
		t.Fatal("a turn is released once")
	}
}

func TestBotsStoreOutcomeBeforeReport(t *testing.T) {
	for outcome, wantQuiet := range map[string]bool{api.RunQuiet: true, api.RunStopped: true, api.RunReported: false, api.RunFailed: false} {
		var s botsStore
		s.runEnded("a", outcome)
		if hold, quiet := s.holdTurn("a", false); !hold || quiet != wantQuiet {
			t.Errorf("%s: hold=%v quiet=%v, want held, quiet=%v", outcome, hold, quiet, wantQuiet)
		}
		if hold, _ := s.holdTurn("a", false); hold {
			t.Errorf("%s: an outcome is read once", outcome)
		}
	}
	var s botsStore
	s.runEnded("a", api.RunQuiet)
	s.ended["a"] = endedRun{api.RunQuiet, time.Now().Add(-endedRecently)}
	if hold, _ := s.holdTurn("a", false); hold {
		t.Fatal("a stale outcome must not hold a later turn")
	}
}

func TestBotDialogShownReadiesRoutineRows(t *testing.T) {
	var d botDialog
	d.show(sessionView{ID: "s1"}, api.Bot{SessionID: "s1", Routines: []api.Routine{{ID: "r1"}}}, true)
	for _, m := range []map[string]*ui.Clickable{d.runs, d.dels, d.edits} {
		if clickable(m, "r1") == nil {
			t.Fatal("no clickable for a routine row")
		}
	}
}
