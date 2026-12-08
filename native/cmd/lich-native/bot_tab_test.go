package main

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

func TestBotNextTakesTheSoonestRoutine(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local)
	bot := api.Bot{Routines: []api.Routine{
		{Name: "Morning triage", Next: now.Add(23 * time.Hour).Unix()},
		{Name: "Never"},
		{Name: "Heartbeat", Next: now.Add(12 * time.Minute).Unix()},
	}}
	if got := botNext(bot, now); got != "Next: Heartbeat in 12m" {
		t.Errorf("next = %q", got)
	}
	bot.PausedUntil = now.Add(time.Hour).Unix()
	if got := botNext(bot, now); got != "" {
		t.Errorf("a paused bot says %q", got)
	}
	if got := botNext(api.Bot{Routines: []api.Routine{{Name: "Never"}}}, now); got != "" {
		t.Errorf("a bot with nothing due says %q", got)
	}
}

// The usage row cuts its sentence around the limit to put the field there, so
// every language must name the limit exactly once.
func TestUsageNamesTheLimitOnceInEveryLanguage(t *testing.T) {
	for _, l := range i18n.Locales {
		text := i18n.In(l, "bots.tab.usage", i18n.Args{"count": 14, "limit": "{limit}"})
		if strings.Count(text, "{limit}") != 1 || !strings.Contains(text, "14") {
			t.Errorf("%s: usage %q", l, text)
		}
	}
}

// A press on a routine's ▶ runs it and leaves the form shut: the row's own
// click, under the ▶, opened it for editing.
func TestRoutineRunButtonDoesNotEdit(t *testing.T) {
	tab := &botTab{session: func(string) (sessionView, bool) { return sessionView{}, false }}
	r := api.Routine{ID: "r1", Name: "Review PRs", Every: 30}
	bot := api.Bot{SessionID: "s1", Routines: []api.Routine{r}}
	var root ui.Root
	var edits, runs int
	rig := newFrameRig(image.Pt(400, 44), func(gtx C, th *ui.Theme) {
		row := tab.row(r.ID)
		if row.edits(gtx) {
			edits++
		}
		if row.run.Clicked(gtx) {
			runs++
		}
		tab.routineRow(gtx, th, &root, "s1", bot, r)
	})
	rig.frame()
	rig.click(t, rig.smallestClickIn(t, image.Rect(345, 0, 377, 44)))
	if runs != 1 || edits != 0 {
		t.Fatalf("a press on ▶: runs=%d edits=%d, want one run and no edit", runs, edits)
	}
	rig.click(t, rig.at(t, "Review PRs"))
	if edits != 1 {
		t.Fatalf("a press on the row: edits=%d, want one", edits)
	}
}
