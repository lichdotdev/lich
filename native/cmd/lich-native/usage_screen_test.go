package main

import (
	"context"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// usageScreenWith is a screen whose reads land on got.
func usageScreenWith(got chan api.UsageReportOptions) *usageScreen {
	fetch := func(_ context.Context, o api.UsageReportOptions) (api.UsageReport, error) {
		got <- o
		return api.UsageReport{}, nil
	}
	return newUsageScreen(new(ui.Root), context.Background(), fetch, func() {})
}

func nextRead(t *testing.T, got chan api.UsageReportOptions) api.UsageReportOptions {
	t.Helper()
	select {
	case o := <-got:
		return o
	case <-time.After(5 * time.Second):
		t.Fatal("no report was read")
	}
	return api.UsageReportOptions{}
}

// TestAClosedProjectsFilterGoesBackToAll: the picker can only name the open
// projects, so a filter on one that closed would read as All projects while
// the figures stayed narrowed to it.
func TestAClosedProjectsFilterGoesBackToAll(t *testing.T) {
	got := make(chan api.UsageReportOptions, 4)
	s := usageScreenWith(got)
	s.setProject("gone")
	nextRead(t, got)
	s.dropClosedProject([]projectTab{{ID: "p1", Name: "lich"}})
	if s.project != "" {
		t.Errorf("project = %q, want all of them", s.project)
	}
	if o := nextRead(t, got); o.Project != "" {
		t.Errorf("read project %q, want all of them", o.Project)
	}
	s.setProject("p1")
	nextRead(t, got)
	s.dropClosedProject([]projectTab{{ID: "p1", Name: "lich"}})
	if s.project != "p1" {
		t.Errorf("project = %q, want an open one kept", s.project)
	}
}

// TestPickingWhileCountCostReloads is Count cost's reload, off the window's
// goroutine, meeting a pick on it: run with -race.
func TestPickingWhileCountCostReloads(t *testing.T) {
	const rounds = 50
	got := make(chan api.UsageReportOptions, 3*rounds)
	s := usageScreenWith(got)
	for range rounds {
		started := make(chan struct{})
		done := make(chan struct{})
		go func() {
			close(started)
			s.reload()
			close(done)
		}()
		<-started
		s.setPeriod(7)
		s.setProject("p1")
		<-done
	}
	for range 3 * rounds {
		nextRead(t, got)
	}
}

// TestOpeningAnExtensionClosesUsage: a surface opened over the stage covers
// Usage as it covers Settings and Pulls.
func TestOpeningAnExtensionClosesUsage(t *testing.T) {
	var log sentLog
	u := &window{model: newTestModel(nil), settings: new(settingsScreen), pulls: new(pullsScreen), usageView: new(usageScreen)}
	u.extension = newExtensionScreen(&u.model.extensions, nil, log.send)
	u.usageView.open = true
	u.toggleExtension(extensionKey{"a", "main"})
	if u.usageView.open {
		t.Error("Usage stayed open under the extension")
	}
}

// TestTokensWithoutAPriceAreNotBlamedOnTheProvider: a provider with tokens
// counted and no cost filed is missing its price, not reporting nothing.
func TestTokensWithoutAPriceAreNotBlamedOnTheProvider(t *testing.T) {
	g := api.UsageGroup{Key: "claude", InputTokens: 100, Sessions: 1}
	row := usageProviderRow(new(ui.Theme), g, "Claude Code")
	if want := i18n.T("usage.missing.unpriced", i18n.Args{"provider": "Claude Code"}); row.missing != want {
		t.Errorf("missing = %q, want %q", row.missing, want)
	}
}

// TestTheModelTabLeavesOutHandsOnWithNoModel: hands-on time is filed with no
// model, so a nameless row with no cost and no tokens is only that time.
func TestTheModelTabLeavesOutHandsOnWithNoModel(t *testing.T) {
	s := new(usageScreen)
	s.tabs.Selected = usageByModel
	r := api.UsageReport{Readout: true, Models: []api.UsageGroup{
		{Key: "", Sessions: 3, HandsOnSeconds: 600},
		{Key: "opus", CostUSD: 1, Sessions: 1},
	}}
	if rows := s.rows(new(ui.Theme), r, usageInput{}); len(rows) != 1 || rows[0].key != "opus" {
		t.Errorf("rows = %+v, want opus alone", rows)
	}
	r.Models[0].CostUSD = 2
	if rows := s.rows(new(ui.Theme), r, usageInput{}); len(rows) != 2 {
		t.Errorf("rows = %+v, want the nameless row kept once it cost something", rows)
	}
}

// usageFrames draws the screen's tab over a report that already landed; the
// action of the last frame that had one is kept.
func usageFrames(t *testing.T, tab int, report api.UsageReport) (*frameRig, *usageAction) {
	t.Helper()
	root := new(ui.Root)
	s := newUsageScreen(root, context.Background(), nil, func() {})
	s.pinned, s.read = true, usageRead{report: report, loaded: true}
	s.tabs.Selected = tab
	in := usageInput{name: func(kind string) string { return kind }, look: func(string) string { return "" }}
	act := new(usageAction)
	r := newFrameRig(image.Pt(1200, 900), func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			if a := s.layout(gtx, th, in); a != (usageAction{}) {
				*act = a
			}
			return D{Size: gtx.Constraints.Max}
		})
	})
	r.settle(t)
	return r, act
}

// TestAnEmptyModelTabDoesNotSpeakOfBots: a period of hands-on time alone has
// sessions and no model.
func TestAnEmptyModelTabDoesNotSpeakOfBots(t *testing.T) {
	handsOn := api.UsageFigures{Sessions: 1, HandsOnSeconds: 600}
	report := api.UsageReport{Readout: true, Total: handsOn,
		Providers: []api.UsageGroup{{Key: "cursor", UsageFigures: handsOn}},
		Models:    []api.UsageGroup{{UsageFigures: handsOn}}}
	none := "No bot worked in this period."
	r, _ := usageFrames(t, usageByModel, report)
	if r.shows(none) {
		t.Errorf("the Model tab says %q", none)
	}
	if want := "No model was counted in this period."; !r.shows(want) {
		t.Errorf("the Model tab lacks %q:\n%s", want, r.drawn())
	}
	if r, _ := usageFrames(t, usageByBot, report); !r.shows(none) {
		t.Errorf("the Bot tab lacks %q:\n%s", none, r.drawn())
	}
}

// TestCostOffShowsTheReportByItsTokens: with the readout off every tab drops
// the cost and follows the tokens.
func TestCostOffShowsTheReportByItsTokens(t *testing.T) {
	report := usageSample()
	report.Projects = []api.UsageGroup{
		{Key: "dear", Name: "dear", CostUSD: 90, InputTokens: 10, Sessions: 9},
		{Key: "busy", Name: "busy", CostUSD: 1, InputTokens: 20, Sessions: 1},
	}
	for tab, first := range map[int][2]string{
		usageByProvider: {"claude", "codex"},
		usageByProject:  {"busy", "dear"},
		usageByModel:    {"claude-opus-5-5", "gpt-5.5-codex"},
		usageByBot:      {"Forge", "Atlas"},
	} {
		r, act := usageFrames(t, tab, report)
		if !r.shows("TOKENS") || r.shows("COST") {
			t.Errorf("tab %d heads tokens %v and cost %v, want tokens alone", tab, r.shows("TOKENS"), r.shows("COST"))
		}
		if strings.Contains(r.drawn(), "$") {
			t.Errorf("tab %d shows money:\n%s", tab, r.drawn())
		}
		if a, b := r.glyph(t, first[0]).Y, r.glyph(t, first[1]).Y; a >= b {
			t.Errorf("tab %d: %s at %d and %s at %d, want the one with more tokens on top", tab, first[0], a, first[1], b)
		}
		if rest := r.shows("The other 24.9M tokens were used in sessions you opened yourself."); rest != (tab == usageByBot) {
			t.Errorf("tab %d: says what the bots left out = %v", tab, rest)
		}
		r.clickLabel(t, "Count cost")
		if !act.countCost {
			t.Errorf("tab %d: Count cost asked for nothing", tab)
		}
	}
}

// TestCostOffTipsSpeakOfTokensAlone covers the day's card and each provider's
// reason for its "—".
func TestCostOffTipsSpeakOfTokensAlone(t *testing.T) {
	day := func(readout bool) *frameRig {
		return newFrameRig(image.Pt(400, 300), func(gtx C, th *ui.Theme) {
			usageDayTip(th, api.UsageReport{Readout: readout}, api.UsageGroup{Key: "2026-12-09", CostUSD: 3, InputTokens: 10, Sessions: 2})(gtx)
		})
	}
	off, on := day(false), day(true)
	off.settle(t)
	on.settle(t)
	if off.shows("Cost") || !off.shows("Tokens") || !off.shows("Sessions") {
		t.Errorf("the day's card with the cost off:\n%s", off.drawn())
	}
	if !on.shows("Cost") {
		t.Errorf("the day's card with the cost on lacks it:\n%s", on.drawn())
	}
	for _, tt := range []struct {
		g            api.UsageGroup
		missing, why string
	}{
		{api.UsageGroup{Key: "claude", InputTokens: 1}, "", ""},
		{api.UsageGroup{Key: "opencode", CostUSD: 2}, "P reports no tokens", "Its cost is the one it reports for each turn."},
		{api.UsageGroup{Key: "opencode"}, "P reports no tokens", "Its cost is the one it reports for each turn."},
		{api.UsageGroup{Key: "crush"}, "P reports no tokens", "Its cost is the one it reports for each turn."},
		{api.UsageGroup{Key: "antigravity"}, "P reports no tokens", "Its cost is the one it reports for each turn."},
		{api.UsageGroup{Key: "cursor"}, "P reports no tokens", "Only its hands-on time is counted."},
		{api.UsageGroup{Key: kiroKind}, "P reports no tokens", "It bills in credits. Only its hands-on time is counted."},
		{api.UsageGroup{Key: shellKind}, "", ""},
	} {
		if row := usageProviderTokensRow(new(ui.Theme), tt.g, "P"); row.missing != tt.missing || row.why != tt.why {
			t.Errorf("%s: %q, %q, want %q, %q", tt.g.Key, row.missing, row.why, tt.missing, tt.why)
		}
	}
}

// TestAPeriodWithNoSessionsIsEmptyWithTheCostOff: nothing to count leaves no
// figure to put Count cost under.
func TestAPeriodWithNoSessionsIsEmptyWithTheCostOff(t *testing.T) {
	r, _ := usageFrames(t, usageByProvider, api.UsageReport{})
	if !r.shows("Nothing was counted in this period.") || r.shows("Count cost") {
		t.Errorf("an empty period with the cost off:\n%s", r.drawn())
	}
}

// TestCostOffLeavesOutTheNamelessModelWithNoTokens: spend filed before the
// ledger had models is cost alone, which the screen does not show then.
func TestCostOffLeavesOutTheNamelessModelWithNoTokens(t *testing.T) {
	spent := api.UsageFigures{CostUSD: 4, Sessions: 2}
	report := api.UsageReport{Total: spent, Models: []api.UsageGroup{{UsageFigures: spent}}}
	none, nameless := "No model was counted in this period.", "Model not named"
	if r, _ := usageFrames(t, usageByModel, report); r.shows(nameless) || !r.shows(none) {
		t.Errorf("the Model tab with the cost off:\n%s", r.drawn())
	}
	report.Readout = true
	if r, _ := usageFrames(t, usageByModel, report); !r.shows(nameless) || r.shows(none) {
		t.Errorf("the Model tab with the cost on:\n%s", r.drawn())
	}
	report.Readout, report.Models[0].InputTokens = false, 10
	if r, _ := usageFrames(t, usageByModel, report); !r.shows(nameless) {
		t.Errorf("the nameless row has tokens and is left out:\n%s", r.drawn())
	}
}
