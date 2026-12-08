package main

import (
	"encoding/json"
	"image"
	"testing"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// runtimeBook is a provider book where every provider is enabled and its last
// chat offered a model and an effort, born on what kind takes.
func runtimeBook(t *testing.T, takes map[string][2]bool) *providerBook {
	t.Helper()
	b := newProviderBook(nil, func() {})
	b.machine = providersMachine{loaded: true, globals: map[string]string{}}
	raw, err := json.Marshal([]api.ChatChoice{{ID: "big", Label: "Big"}, {ID: "small", Label: "Small"}})
	if err != nil {
		t.Fatal(err)
	}
	for kind, take := range takes {
		b.machine.list = append(b.machine.list, providerInfo{id: kind, name: kind, installed: true, enabled: true,
			takesModel: take[0], takesEffort: take[1]})
		b.machine.globals[providerChoicesKey(kind, api.OptionModel)] = string(raw)
		b.machine.globals[providerChoicesKey(kind, api.OptionEffort)] = string(raw)
	}
	return b
}

// The picker offers a provider's model and effort only where its sessions are
// born on them; the providers column is the bot's alone.
func TestRuntimePickerOffersWhatEachProviderIsBornOn(t *testing.T) {
	takes := map[string][2]bool{
		"claude": {true, true}, "codex": {true, true}, "antigravity": {true, true}, "opencode": {true, false},
		"omp": {true, true}, "crush": {false, false}, "cursor": {true, false}, "kiro": {true, true},
	}
	book := runtimeBook(t, takes)
	for kind, take := range takes {
		pk := runtimePick{held: botRuntime{kind: kind}}
		want := 1
		for _, on := range take {
			if on {
				want++
			}
		}
		if got := len(pk.columns(C{}, nil, book, true)); got != want {
			t.Errorf("%s: %d columns, want %d", kind, got, want)
		}
		if got := len(pk.columns(C{}, nil, book, false)); got != want-1 {
			t.Errorf("%s, a routine's: %d columns, want %d", kind, got, want-1)
		}
	}
}

// The chip names the model and effort by what the provider's chat calls them,
// and a runtime with neither by the provider's default.
func TestRuntimeLabel(t *testing.T) {
	book := runtimeBook(t, map[string][2]bool{"claude": {true, true}})
	if got := runtimeLabel(book, botRuntime{kind: "claude", model: "big", effort: "small"}); got != "Big · Small" {
		t.Errorf("label %q", got)
	}
	if got := runtimeLabel(book, botRuntime{kind: "claude"}); got != "claude's default" {
		t.Errorf("default label %q", got)
	}
}

// A run in Today opens under its row on a click, with the way to the session
// it ran in; a second click folds it.
func TestTodayRunOpensItsReport(t *testing.T) {
	var opened []string
	tab := &botTab{md: markdown.Cache{}, link: func(string) {},
		session: func(id string) (sessionView, bool) {
			return sessionView{ID: id, projectID: "p1"}, true
		},
		open: func(_, id string) { opened = append(opened, id) },
	}
	run := api.RoutineRun{ID: 7, RoutineName: "triage", SessionID: "bot", Chat: "bot-triage", Model: "small",
		Outcome: api.RunReported, Started: 100, Ended: 142, Summary: "Two PRs wait.\n\nBoth need a review."}
	rig := newFrameRig(image.Pt(400, 300), func(gtx C, th *ui.Theme) {
		rows := tab.todayRows(th, []api.RoutineRun{run}, 1, 48)
		children := make([]layout.FlexChild, len(rows))
		for i, r := range rows {
			children[i] = layout.Rigid(r)
		}
		layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	rig.frame()
	rig.click(t, rig.at(t, "triage"))
	if tab.opened != 7 {
		t.Fatalf("opened %d, want the run", tab.opened)
	}
	rig.click(t, rig.at(t, "Open in chat"))
	if len(opened) != 1 || opened[0] != "bot-triage" {
		t.Fatalf("opened %v, want the session the run ran in", opened)
	}
	rig.click(t, rig.at(t, "triage"))
	if tab.opened != 0 {
		t.Fatalf("a second click left run %d open", tab.opened)
	}
}
