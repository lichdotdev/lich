package main

import (
	"context"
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
	g := api.UsageGroup{Key: "claude", UsageFigures: api.UsageFigures{InputTokens: 100, Sessions: 1}}
	row := usageProviderRow(new(ui.Theme), g, "Claude Code", true)
	if want := i18n.T("usage.missing.unpriced", i18n.Args{"provider": "Claude Code"}); row.missing != want {
		t.Errorf("missing = %q, want %q", row.missing, want)
	}
}

// TestTheModelTabLeavesOutHandsOnWithNoModel: hands-on time is filed with no
// model, so a nameless row with no cost and no tokens is only that time.
func TestTheModelTabLeavesOutHandsOnWithNoModel(t *testing.T) {
	s := new(usageScreen)
	s.tabs.Selected = usageByModel
	r := api.UsageReport{Tokens: true, Models: []api.UsageGroup{
		{Key: "", UsageFigures: api.UsageFigures{Sessions: 3, HandsOnSeconds: 600}},
		{Key: "opus", UsageFigures: api.UsageFigures{CostUSD: 1, Sessions: 1}},
	}}
	if rows := s.rows(new(ui.Theme), r, usageInput{}); len(rows) != 1 || rows[0].key != "opus" {
		t.Errorf("rows = %+v, want opus alone", rows)
	}
	r.Models[0].CostUSD = 2
	if rows := s.rows(new(ui.Theme), r, usageInput{}); len(rows) != 2 {
		t.Errorf("rows = %+v, want the nameless row kept once it cost something", rows)
	}
}
