package main

import (
	"context"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// usageScreenWith is a screen whose reads of the period picked, the ones that
// end today, land on got: what it is compared with is read besides.
func usageScreenWith(got chan api.UsageReportOptions) *usageScreen {
	fetch := func(_ context.Context, o api.UsageReportOptions) (api.UsageReport, error) {
		if o.From != "" && o.To == time.Now().Format(time.DateOnly) {
			got <- o
		}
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
		if !r.usageHeads("Tokens") || r.usageHeads("Cost") {
			t.Errorf("tab %d heads tokens %v and cost %v, want tokens alone", tab, r.usageHeads("Tokens"), r.usageHeads("Cost"))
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

// usageCard is the card of a day under the chart's opening choice.
func usageCard(t *testing.T, r api.UsageReport) *frameRig {
	t.Helper()
	day := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	b := usageBucket{from: day, to: day, now: api.UsageFigures{CostUSD: 3, InputTokens: 10, Sessions: 2}}
	m := new(usageScreen).metricFor(r)
	rig := newFrameRig(image.Pt(400, 300), func(gtx C, th *ui.Theme) { usageBarTip(th, m, b, 30)(gtx) })
	rig.settle(t)
	return rig
}

// TestCostOffTipsSpeakOfTokensAlone covers the day's card and each provider's
// reason for its "—".
func TestCostOffTipsSpeakOfTokensAlone(t *testing.T) {
	day := func(readout bool) *frameRig {
		return usageCard(t, api.UsageReport{Readout: readout, Total: api.UsageFigures{CostUSD: 3}})
	}
	if off := day(false); off.shows("Cost") || !off.shows("Tokens") {
		t.Errorf("the day's card with the cost off:\n%s", off.drawn())
	}
	if on := day(true); !on.shows("Cost") || !on.shows("$3.00") {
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

// TestNothingPricedShowsTheReportByItsTokens: with the readout on and no
// session priced, a "$0.00" would claim the period was free.
func TestNothingPricedShowsTheReportByItsTokens(t *testing.T) {
	report := usageUnpricedSample()
	report.Readout = true
	report.Projects = []api.UsageGroup{
		{Key: "many", Name: "many", InputTokens: 10, Sessions: 9},
		{Key: "busy", Name: "busy", InputTokens: 20, Sessions: 1},
	}
	for tab, first := range map[int][2]string{
		usageByProvider: {"claude", "codex"},
		usageByProject:  {"busy", "many"},
		usageByModel:    {"claude-opus-5-5", "gpt-5.5-codex"},
		usageByBot:      {"Forge", "Atlas"},
	} {
		r, _ := usageFrames(t, tab, report)
		if !r.usageHeads("Tokens") || r.usageHeads("Cost") {
			t.Errorf("tab %d heads tokens %v and cost %v, want tokens alone", tab, r.usageHeads("Tokens"), r.usageHeads("Cost"))
		}
		if strings.Contains(r.drawn(), "$") {
			t.Errorf("tab %d shows money:\n%s", tab, r.drawn())
		}
		if !r.shows("126 sessions unpriced") || r.shows("Count cost") {
			t.Errorf("tab %d: under Cost, unpriced %v and Count cost %v, want the first alone", tab, r.shows("126 sessions unpriced"), r.shows("Count cost"))
		}
		if a, b := r.glyph(t, first[0]).Y, r.glyph(t, first[1]).Y; a >= b {
			t.Errorf("tab %d: %s at %d and %s at %d, want the one with more tokens on top", tab, first[0], a, first[1], b)
		}
		if rest := r.shows("The other 24.9M tokens were used in sessions you opened yourself."); rest != (tab == usageByBot) {
			t.Errorf("tab %d: says what the bots left out = %v", tab, rest)
		}
	}
}

// TestAnyCostKeepsTheCostOnScreen is the other side: one priced session is
// enough for the bars, the order and the table to follow the cost.
func TestAnyCostKeepsTheCostOnScreen(t *testing.T) {
	dear := api.UsageFigures{CostUSD: 0.02, InputTokens: 10, Sessions: 1}
	busy := api.UsageFigures{InputTokens: 90, Sessions: 1}
	report := api.UsageReport{Readout: true, Total: api.UsageFigures{CostUSD: 0.02, InputTokens: 100, Sessions: 2},
		Bots: []api.UsageGroup{{Key: "busy", UsageFigures: busy}, {Key: "dear", UsageFigures: dear}}}
	if got := usageWeight(report)(dear); got != 0.02 {
		t.Errorf("weight = %v, want the cost", got)
	}
	r, _ := usageFrames(t, usageByBot, report)
	if !r.usageHeads("Cost") || !r.shows("$0.02") {
		t.Errorf("the cost is not on screen:\n%s", r.drawn())
	}
	if a, b := r.glyph(t, "dear").Y, r.glyph(t, "busy").Y; a >= b {
		t.Errorf("dear at %d and busy at %d, want the costliest on top", a, b)
	}
}

// TestNothingPricedTips covers the day's card and the "—" of every provider
// with no tokens, which may not speak of a cost the screen says is missing.
func TestNothingPricedTips(t *testing.T) {
	report := api.UsageReport{Readout: true, Total: api.UsageFigures{InputTokens: 10, Sessions: 2}}
	weight := usageWeight(report)(api.UsageFigures{InputTokens: 10})
	if weight != 10 {
		t.Errorf("weight = %v, want the tokens", weight)
	}
	if card := usageCard(t, report); card.shows("Cost") || !card.shows("Tokens") {
		t.Errorf("the day's card with nothing priced:\n%s", card.drawn())
	}
	s := new(usageScreen)
	s.tabs.Selected = usageByProvider
	for key, why := range map[string]string{
		"opencode":    "Only its hands-on time is counted.",
		"crush":       "Only its hands-on time is counted.",
		"antigravity": "Only its hands-on time is counted.",
		"cursor":      "Only its hands-on time is counted.",
		"kiro":        "It bills in credits. Only its hands-on time is counted.",
	} {
		report.Providers = []api.UsageGroup{{Key: key, Sessions: 1}}
		row := s.rows(new(ui.Theme), report, usageInput{name: func(string) string { return "P" }})[0]
		if row.missing != "P reports no tokens or cost" || row.why != why {
			t.Errorf("%s: %q, %q, want no tokens or cost, %q", key, row.missing, row.why, why)
		}
	}
}

// TestTheUsageSkeletonsRowsAreAsTallAsTheLoadedOnes: nothing may move when
// the report lands.
func TestTheUsageSkeletonsRowsAreAsTallAsTheLoadedOnes(t *testing.T) {
	var loaded, skeleton int
	r := newFrameRig(image.Pt(800, 100), func(gtx C, th *ui.Theme) {
		loaded = usageRowLine(gtx, th, usageRow{name: "lich"}, 50, nil).Size.Y
		skeleton = usageSkeletonRow(gtx, th).Size.Y
	})
	r.frame()
	if loaded != skeleton {
		t.Errorf("a skeleton row is %d tall, a loaded one %d", skeleton, loaded)
	}
}

// TestTheFirstReadShowsItsSkeleton: the tabs, known before the report, stand
// while it is out, and no empty screen claims there is nothing.
func TestTheFirstReadShowsItsSkeleton(t *testing.T) {
	s := newUsageScreen(new(ui.Root), context.Background(), nil, func() {})
	r := newFrameRig(image.Pt(1000, 700), func(gtx C, th *ui.Theme) { s.body(gtx, th, usageRead{}, usageInput{}) })
	r.frame()
	writeShot(t, r, "usage-loading.png")
	if !r.shows(i18n.T("usage.tab.provider")) || r.shows(i18n.T("usage.empty")) {
		t.Errorf("the first read drew %s", r.drawn())
	}
}

// TestANarrowUsageKeepsNamesAndPlans: beside the Plans column a narrow body
// squeezed the table's names away, so the plans go under it.
func TestANarrowUsageKeepsNamesAndPlans(t *testing.T) {
	s := newUsageScreen(new(ui.Root), context.Background(), nil, func() {})
	read := usageRead{report: usageSample(), loaded: true}
	read.report.Readout = true
	in := usageInput{
		name:  func(kind string) string { return kind },
		plans: []usageAccount{{plan: shotUsagePlan(claudeKind)}},
	}
	r := newFrameRig(image.Pt(600, 1000), func(gtx C, th *ui.Theme) { s.body(gtx, th, read, in) })
	r.frame()
	writeShot(t, r, "usage-narrow.png")
	if !r.shows("claude") || !r.shows("Plans") {
		t.Fatalf("a narrow body drew %s", r.drawn())
	}
	plans, ring := r.glyph(t, "Plans"), r.glyph(t, "By provider")
	if tabs := r.glyph(t, "Provider"); plans.Y != ring.Y || plans.X <= ring.X || plans.Y >= tabs.Y {
		t.Errorf("the plans at %v do not share By provider's line at %v over the table at %v", plans, ring, tabs)
	}
}

// The windows Claude Code and Codex file keep their period on the card, in
// every language.
func TestAPlansWindowNameIsNotCut(t *testing.T) {
	plan := backend.QuotaPlan{Windows: []backend.QuotaWindow{
		{Kind: api.QuotaWindowSession, Seconds: 5 * hour},
		{Kind: api.QuotaWindowWeekly, Seconds: 7 * day},
		{Kind: api.QuotaWindowMonthly, Seconds: 30 * day},
		{Kind: api.QuotaWindowUsage},
		{Kind: api.QuotaWindowOnDemand},
	}}
	eachLanguage(t, func(t *testing.T, th *ui.Theme) {
		gtx := C{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(280, 1000)}}
		room := gtx.Dp(usageLabelW(gtx, th, []usageAccount{{plan: plan}}))
		for _, g := range quotaGauges(plan, time.Now()) {
			if w := drawn(th.Text(ui.TextXS, g.Label).Layout, 5000).X; w > room {
				t.Errorf("%q takes %d of a %d column", g.Label, w, room)
			}
		}
	})
}

// A narrow body stacks the plans from the first frame, so they do not move when
// the report lands.
func TestANarrowUsageStacksThePlansWhileItReads(t *testing.T) {
	s := newUsageScreen(new(ui.Root), context.Background(), nil, func() {})
	in := usageInput{plans: []usageAccount{{plan: shotUsagePlan(claudeKind)}}}
	r := newFrameRig(image.Pt(600, 900), func(gtx C, th *ui.Theme) { s.body(gtx, th, usageRead{}, in) })
	r.frame()
	writeShot(t, r, "usage-loading-narrow.png")
	plans, tabs := r.glyph(t, "Plans"), r.glyph(t, i18n.T("usage.tab.provider"))
	if plans.Y >= tabs.Y || plans.Y != r.glyph(t, "By provider").Y {
		t.Errorf("the plans at %v are not on By provider's line over the tabs at %v", plans, tabs)
	}
}

// A body too narrow for the four totals in a line shows them all on two.
func TestTheUsageTotalsAreAllShownWhenNarrow(t *testing.T) {
	const width = 420
	s := newUsageScreen(new(ui.Root), context.Background(), nil, func() {})
	report := usageSample()
	report.Readout = true
	read := usageRead{report: report, loaded: true}
	read.from, read.to = usageRange(time.Now(), s.period)
	r := newFrameRig(image.Pt(width, 600), func(gtx C, th *ui.Theme) {
		s.body(gtx, th, read, usageInput{name: func(kind string) string { return kind }})
	})
	r.frame()
	for _, label := range []string{"usage.stat.cost", "usage.stat.tokens", "usage.stat.sessions", "usage.stat.handsOn"} {
		want := i18n.T(label)
		// A text's node starts where the text does and ends with its clip.
		at, w := r.glyph(t, want), drawn(r.theme.Text(ui.TextXS, want).Layout, 5000).X
		if at.X+w > width {
			t.Errorf("%s at %v, %d wide, leaves a %d body", want, at, w, width)
		}
	}
}

// The plans under a loading table keep their spacing in a window too short for
// them: they are cut at the foot, as the loaded list cuts them.
func TestTheStackedPlansAreNotSqueezedWhileLoading(t *testing.T) {
	s := newUsageScreen(new(ui.Root), context.Background(), nil, func() {})
	in := usageInput{plans: []usageAccount{{plan: shotUsagePlan(claudeKind)}}}
	gap := func(height int) int {
		r := newFrameRig(image.Pt(600, height), func(gtx C, th *ui.Theme) { s.body(gtx, th, usageRead{}, in) })
		r.frame()
		return r.glyph(t, "Weekly · 7d").Y - r.glyph(t, "Session · 5h").Y
	}
	if short, tall := gap(520), gap(900); short != tall {
		t.Errorf("the plan's rows stand %d apart in a short window, %d in a tall one", short, tall)
	}
}

// The plans stand at one height with figures or without, their heading on the
// gauges' column.
func TestThePlansStayPutOnAnEmptyPeriod(t *testing.T) {
	s := newUsageScreen(new(ui.Root), context.Background(), nil, func() {})
	in := usageInput{plans: []usageAccount{{plan: shotUsagePlan(claudeKind)}}}
	at := func(sessions int) (plans, gauge image.Point) {
		s.read = usageRead{loaded: true, report: api.UsageReport{Total: api.UsageFigures{Sessions: sessions}}}
		r := newFrameRig(image.Pt(1150, 850), func(gtx C, th *ui.Theme) { s.layout(gtx, th, in) })
		r.frame()
		return r.glyph(t, "Plans"), r.glyph(t, "Session · 5h")
	}
	counted, gauge := at(1)
	if empty, _ := at(0); empty.X != counted.X {
		t.Errorf("the plans stand at %v on an empty period, %v with figures", empty, counted)
	}
	if counted.X != gauge.X {
		t.Errorf("the heading starts at %d, the gauges at %d", counted.X, gauge.X)
	}
}

// The skeleton's totals break into lines where the loaded ones do, so what is
// under them stays put when the report lands.
func TestTheSkeletonsTotalsBreakWhereTheLoadedOnesDo(t *testing.T) {
	eachLanguage(t, func(t *testing.T, th *ui.Theme) {
		s := newUsageScreen(new(ui.Root), context.Background(), nil, func() {})
		in := usageInput{name: func(kind string) string { return kind }, look: func(string) string { return "" }}
		// By provider stands right under the totals and the chart.
		under := func(width int, read usageRead) int {
			r := newFrameRig(image.Pt(width, 900), func(gtx C, rig *ui.Theme) { s.body(gtx, rig, read, in) })
			r.theme.Shaper, r.theme.Sans = th.Shaper, th.Sans
			r.frame()
			return r.glyph(t, i18n.T("usage.byProvider")).Y
		}
		report := usageSample()
		report.Readout = true
		for _, width := range []int{420, 572, 800, 1100} {
			loading, loaded := under(width, usageRead{}), under(width, usageRead{loaded: true, report: report})
			if loading != loaded {
				t.Errorf("%s at %d: By provider is at %d while loading, %d loaded", i18n.Current(), width, loading, loaded)
			}
		}
	})
}

// A bar takes the line of the very text it stands for, in its face and its
// script, which may stand taller than a Latin "Ag" in the sans.
func TestASkeletonBarTakesItsSamplesLine(t *testing.T) {
	eachLanguage(t, func(t *testing.T, th *ui.Theme) {
		th.Mono = fonts.Sans
		for _, sample := range []ui.LabelStyle{
			th.Text(ui.Text2XS, i18n.T("usage.stat.uncounted", i18n.Args{"count": 3})),
			th.Text(ui.Text2XS, "Nov 23").Mono(),
			th.Text(usageStatSize, "Nov 23").Mono(),
		} {
			want, got := drawn(sample.Layout, 5000).Y, drawn(usageSkeletonBar(th, sample), 5000).Y
			if got != want {
				t.Errorf("%s: a bar for %q takes a %d line, the text %d", i18n.Current(), sample.Text, got, want)
			}
		}
	})
}
