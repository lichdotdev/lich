package main

import (
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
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
