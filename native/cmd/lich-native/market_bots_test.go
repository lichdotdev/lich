package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

func TestBotsSearchFindsByNameRoleAndLine(t *testing.T) {
	bots := []api.BotTemplate{
		{ID: "a", Name: "Merlin", Role: "Reviewer", Line: "Says what to fix", Category: "Code"},
		{ID: "b", Name: "Lyric", Role: "Writer", Line: "Release notes", Category: "Writing"},
		{ID: "c", Name: "Forge", Role: "Builder", Line: "Opens the pull request", Category: "Code"},
	}
	for query, want := range map[string][]string{
		"": {"a", "b", "c"}, " merl ": {"a"}, "writer": {"b"}, "PULL": {"c"}, "Code": nil,
	} {
		var got []string
		for _, b := range botsMatching(bots, query) {
			got = append(got, b.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q finds %v, want %v", query, got, want)
		}
	}
	if got := botCategories(bots); !slices.Equal(got, []string{"Code", "Writing"}) {
		t.Errorf("categories %v", got)
	}
}

func TestTemplateRoutinesAreSaidFromTheRoutine(t *testing.T) {
	week := []int{1, 2, 3, 4, 5}
	for _, c := range []struct {
		name, short, full string
		r                 api.TemplateRoutine
	}{
		{"pull request", "On a pull request", "On a pull request", api.TemplateRoutine{Event: api.EventPROpened}},
		{"labeled issue", "On a new issue", "On a new issue, label ready",
			api.TemplateRoutine{Event: api.EventIssueOpened, Filter: api.RoutineFilter{Label: "ready"}}},
		{"failed run", "On a failed run", "On a failed run, default branch",
			api.TemplateRoutine{Event: api.EventRunFinished, Filter: api.RoutineFilter{Base: api.BranchDefault, Failed: true}}},
		{"another event", eventTitle(api.EventPRMerged), eventTitle(api.EventPRMerged) + ", into dev",
			api.TemplateRoutine{Event: api.EventPRMerged, Filter: api.RoutineFilter{Base: "dev"}}},
		{"weekdays", "Every weekday", "Every weekday, 9:00", api.TemplateRoutine{Clock: "09:00", Days: week}},
		{"one day", "Every Monday", "Every Monday, 16:00", api.TemplateRoutine{Clock: "16:00", Days: []int{1}}},
		{"every day", "Every day", "Every day, 9:30", api.TemplateRoutine{Clock: "09:30"}},
		{"interval", "Every 2h", "Every 2h", api.TemplateRoutine{Every: 120}},
	} {
		if got := templateWhen(c.r); got != c.short {
			t.Errorf("%s: %q, want %q", c.name, got, c.short)
		}
		if got := templateWhenFull(c.r); got != c.full {
			t.Errorf("%s, in full: %q, want %q", c.name, got, c.full)
		}
	}
}

// Create makes the bot whole: set up with its instructions, then each routine
// left on; one refused is named and neither the bot nor the rest is lost.
func TestCreateFromATemplateSavesWhatIsLeftOn(t *testing.T) {
	var mu sync.Mutex
	var order, saved []string
	var setUp api.SetUpBotOptions
	stub := &rpcStub{answer: func(method string, args []json.RawMessage) (any, int) {
		mu.Lock()
		defer mu.Unlock()
		order = append(order, method)
		switch method {
		case "bots.SetUp":
			_ = json.Unmarshal(args[0], &setUp)
		case "bots.SaveRoutine":
			var o api.SaveRoutineOptions
			_ = json.Unmarshal(args[0], &o)
			if o.Routine.Name == "Refused" {
				return failing("no such event")
			}
			saved = append(saved, o.Routine.Name)
		}
		return nil, http.StatusOK
	}}
	u := keysWindow()
	u.ctx, u.client = t.Context(), stub.client(t)
	u.model = newTestModel(u.client)
	d := &u.newBot
	d.show("p", nil, "mage")
	d.template = &api.BotTemplate{Instructions: "Look for bugs.", Routines: []api.TemplateRoutine{
		{Name: "Refused", Event: api.EventPROpened}, {Name: "Off", Clock: "09:00"}, {Name: "Kept", Clock: "09:00"},
	}}
	d.switches = make([]ui.SwitchState, 3)
	d.switches[0].Value, d.switches[2].Value = true, true
	d.created = "s1"
	u.createBot("Merlin", "Reviewer", "claude", "mage")
	waitFor(t, "the bot", func() bool {
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.done == "s1"
	})
	mu.Lock()
	defer mu.Unlock()
	want := api.SetUpBotOptions{SessionID: "s1", Role: "Reviewer", Look: "mage", Instructions: "Look for bugs."}
	if setUp != want || !slices.Equal(saved, []string{"Kept"}) || order[0] != "bots.SetUp" {
		t.Errorf("set up %+v, saved %v, order %v", setUp, saved, order)
	}
	if !u.toaster.Live("bots.routine:s1Refused") {
		t.Error("the refused routine is not named")
	}
}
