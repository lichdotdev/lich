package main

import (
	"encoding/json"
	"image"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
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

// The bot's picker opens on its agents alone; an agent picked shows the
// composer's model and effort columns where its sessions are born on them, as
// a routine's picker does from the start. An agent with nothing to pick is
// taken at once.
func TestRuntimePickerStepsFromAgentsToWhatEachIsBornOn(t *testing.T) {
	takes := map[string][2]bool{
		"claude": {true, true}, "codex": {true, true}, "antigravity": {true, true}, "opencode": {true, false},
		"omp": {true, true}, "crush": {false, false}, "cursor": {true, false}, "kiro": {true, true},
	}
	book := runtimeBook(t, takes)
	th := testTheme()
	for kind, take := range takes {
		want := 0
		for _, on := range take {
			if on {
				want++
			}
		}
		bot := runtimePick{withKinds: true, held: botRuntime{kind: "claude"}}
		if got := len(bot.columns(C{}, th, book)); got != 1 {
			t.Fatalf("the bot's picker opens on %d columns, want the agents alone", got)
		}
		bot.picker.panel.OpenAt(image.Pt(0, 0))
		bot.pickAgent(runtimeRow{kind: kind}, book, th)
		if bot.picker.panel.Opened() != (want > 0) {
			t.Errorf("%s: open after the pick = %v, want %v", kind, bot.picker.panel.Opened(), want > 0)
		}
		if got := len(bot.columns(C{}, th, book)); got != want {
			t.Errorf("%s: %d columns after the pick, want %d", kind, got, want)
		}
		routine := runtimePick{held: botRuntime{kind: kind}, agent: true}
		if got := len(routine.columns(C{}, th, book)); got != want {
			t.Errorf("%s, a routine's: %d columns, want %d", kind, got, want)
		}
	}
}

// What the picker held is applied once, as it closes, and only when it
// changed.
func TestRuntimePickerAppliesOnceAsItCloses(t *testing.T) {
	var applied []botRuntime
	pk := runtimePick{now: botRuntime{kind: "claude"}, apply: func(r botRuntime) { applied = append(applied, r) }}
	pk.held, pk.open = botRuntime{kind: "codex", model: "big"}, true
	pk.settle()
	pk.settle()
	if len(applied) != 1 || applied[0] != pk.held {
		t.Fatalf("applied %v, want the held runtime once", applied)
	}
	pk.held, pk.open = pk.now, true
	pk.settle()
	if len(applied) != 1 {
		t.Fatalf("an unchanged pick was applied: %v", applied)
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
	// The agents list names the agent beside it.
	if got := runtimeRowLabel(book, botRuntime{kind: "claude", effort: "small"}); got != "Default · Small" {
		t.Errorf("row label %q", got)
	}
}

// A run in Today opens under its row on a click, with the way to the session
// it ran in; a second click folds it.
func TestTodayRunOpensItsReport(t *testing.T) {
	var opened []string
	tab := &botTab{md: markdown.Cache{}, link: func(string) {}, providers: runtimeBook(t, map[string][2]bool{"claude": {true, true}}),
		session: func(id string) (sessionView, bool) {
			return sessionView{ID: id, Kind: "claude", projectID: "p1"}, true
		},
		open: func(_, id string) { opened = append(opened, id) },
	}
	run := api.RoutineRun{ID: 7, RoutineName: "triage", SessionID: "bot", Chat: "bot-triage", Model: "small",
		Outcome: api.RunReported, Started: 100, Ended: 142, Summary: "Two PRs wait.\n\nBoth need a review."}
	rig := newFrameRig(image.Pt(400, 300), func(gtx C, th *ui.Theme) {
		rows := tab.todayRows(th, []api.RoutineRun{run})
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
	rig.frame()
	for _, want := range []string{"Small · 42s", "Open in chat"} {
		rig.at(t, want)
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

// A run's report is drawn as the Markdown the bot wrote, and a click on a link
// in it opens the link.
func TestRunReportIsMarkdownWithLinks(t *testing.T) {
	var links []string
	tab := &botTab{md: markdown.Cache{}, link: func(url string) { links = append(links, url) },
		session: func(string) (sessionView, bool) { return sessionView{}, false }}
	run := api.RoutineRun{ID: 7, Outcome: api.RunFailed, Summary: "[the failed run](https://example.com/run/1)"}
	rig := newFrameRig(image.Pt(400, 100), func(gtx C, th *ui.Theme) { tab.runReport(gtx, th, run, "", runNameLeft) })
	rig.frame()
	if rig.shows(run.Summary) || !rig.shows("Failed") {
		t.Fatalf("the report shows its source, or not how the run ended")
	}
	for y := 0; y < 100 && len(links) == 0; y += 6 {
		rig.click(t, f32.Pt(90, float32(y)))
	}
	if len(links) != 1 || links[0] != "https://example.com/run/1" {
		t.Fatalf("clicks opened %q, want the report's link", links)
	}
}

// In the narrowest dock an unfolded run keeps its routine's name whole, what
// it ran on under it.
func TestOpenRunKeepsItsNameInANarrowDock(t *testing.T) {
	tab := &botTab{md: markdown.Cache{}, providers: runtimeBook(t, map[string][2]bool{"claude": {true, true}}),
		session: func(string) (sessionView, bool) { return sessionView{Kind: "claude"}, true }}
	run := api.RoutineRun{ID: 7, RoutineName: "A pull request opens", Model: "small", Effort: "small", Started: 100, Ended: 172, Outcome: api.RunQuiet}
	tab.opened = 7
	place := func(width int) (name, facts f32.Point) {
		rig := newFrameRig(image.Pt(width, 200), func(gtx C, th *ui.Theme) { tab.runRow(gtx, th, run) })
		rig.frame()
		return rig.at(t, "A pull request opens"), rig.at(t, "Small · Small · 1m 12s")
	}
	if name, facts := place(484); name.Y != facts.Y {
		t.Errorf("in a wide dock the facts are at %v, the name at %v, want one line", facts, name)
	}
	if name, facts := place(304); facts.Y <= name.Y {
		t.Errorf("in a narrow dock the facts are at %v, the name at %v, want them under it", facts, name)
	}
}

// A model or effort the run took from the provider's default leaves no gap in
// what it ran on.
func TestRunFactsLeaveOutWhatIsTheDefault(t *testing.T) {
	tab := &botTab{providers: runtimeBook(t, map[string][2]bool{"claude": {true, true}}),
		session: func(string) (sessionView, bool) { return sessionView{Kind: "claude"}, true }}
	for _, c := range []struct{ model, effort, want string }{
		{"big", "small", "Big · Small · 1m 12s"}, {"big", "", "Big · 1m 12s"}, {"", "small", "Small · 1m 12s"}, {"", "", "1m 12s"},
	} {
		if got := tab.runFacts(api.RoutineRun{Model: c.model, Effort: c.effort, Started: 100, Ended: 172}); got != c.want {
			t.Errorf("model %q effort %q reads %q, want %q", c.model, c.effort, got, c.want)
		}
	}
}

// An agent with more than one login is a row for each, named by the login; one
// with a single login, or none, is one row. Picking a row steps into its
// agent born in its login, and the move names that login.
func TestRuntimePickerListsAnAgentOncePerLogin(t *testing.T) {
	book := runtimeBook(t, map[string][2]bool{"claude": {true, true}, "codex": {true, true}, "opencode": {true, false}})
	logins := func(kind string) []backend.Profile {
		switch kind {
		case "claude":
			return []backend.Profile{{Slug: "personal", Name: "Personal"}, {Slug: "work", Name: "Work"}}
		case "codex":
			return []backend.Profile{{Slug: "personal", Name: "Personal"}}
		}
		return nil
	}
	rows := runtimeRows(book, logins)
	got := map[string][]string{}
	for _, r := range rows {
		got[r.kind] = append(got[r.kind], r.profile+"/"+r.name)
	}
	if want := []string{"personal/Personal", "work/Work"}; !slices.Equal(got["claude"], want) || len(got["codex"]) != 1 || len(got["opencode"]) != 1 {
		t.Fatalf("rows %v, want claude once a login and the others once", got)
	}

	// The agents come in the book's order, which the test does not pin.
	rowOf := func(kind, profile string) runtimeRow {
		for _, r := range rows {
			if r.kind == kind && r.profile == profile {
				return r
			}
		}
		t.Fatalf("no row for %s/%q in %v", kind, profile, rows)
		return runtimeRow{}
	}
	personal, work := rowOf("claude", "personal"), rowOf("claude", "work")
	held := botRuntime{kind: "claude", model: "big", profile: ""}
	if !personal.holds(held) || work.holds(held) {
		t.Errorf("a bot on Personal (stored \"\") holds rows %v/%v, want only the Personal row", personal.holds(held), work.holds(held))
	}
	pk := runtimePick{withKinds: true, held: held}
	pk.pickAgent(work, book, testTheme())
	if pk.held.kind != "claude" || pk.held.profile != "work" || pk.held.model != "" {
		t.Errorf("held %+v after picking Claude Code in Work, want its own login and no model carried over", pk.held)
	}
	if o := runtimeOptions("s1", pk.held); o.Kind != "claude" || o.Profile != "work" || o.SessionID != "s1" {
		t.Errorf("options %+v, want Claude Code in Work for s1", o)
	}
}
