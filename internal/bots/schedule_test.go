package bots

import (
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// 2026-12-07 is a Monday.
func at(day int, clock string) time.Time {
	c, _ := time.Parse(clockLayout, clock)
	return time.Date(2026, 12, day, c.Hour(), c.Minute(), 0, 0, time.UTC)
}

func TestNextOnGridHonoursHoursAndDays(t *testing.T) {
	heartbeat := api.Routine{Every: 30, ActiveFrom: "09:00", ActiveTo: "18:00", Days: []int{1, 2, 3, 4, 5}}
	anchor := at(7, "08:10")
	cases := []struct {
		name  string
		after time.Time
		want  time.Time
	}{
		{"before the window opens at its opening", at(7, "07:00"), at(7, "09:00")},
		{"inside the window on the grid", at(7, "10:00"), at(7, "10:10")},
		{"past the window waits for tomorrow", at(7, "17:50"), at(8, "09:00")},
		{"friday evening waits for monday", at(11, "18:30"), at(14, "09:00")},
	}
	for _, c := range cases {
		got, ok := next(heartbeat, anchor, c.after)
		if !ok || !got.Equal(c.want) {
			t.Errorf("%s: next(%v) = %v %v, want %v", c.name, c.after, got, ok, c.want)
		}
	}
}

func TestNextAtClockSkipsDaysNotListed(t *testing.T) {
	standup := api.Routine{Clock: "09:00", Days: []int{1, 3}}
	if got, _ := next(standup, time.Time{}, at(7, "09:00")); !got.Equal(at(9, "09:00")) {
		t.Fatalf("next after monday's standup = %v, want wednesday", got)
	}
	daily := api.Routine{Clock: "09:00"}
	if got, _ := next(daily, time.Time{}, at(7, "08:59")); !got.Equal(at(7, "09:00")) {
		t.Fatalf("daily = %v", got)
	}
}

// A clock time outside the routine's hours never comes due, the closing hour
// included.
func TestNextAtClockOutsideItsHoursIsNever(t *testing.T) {
	for clock, want := range map[string]bool{"08:59": false, "09:00": true, "18:00": false, "20:00": false} {
		r := api.Routine{Clock: clock, ActiveFrom: "09:00", ActiveTo: "18:00"}
		if got, ok := next(r, time.Time{}, at(7, "00:00")); ok != want {
			t.Errorf("at %s: next = %v %v, want %v", clock, got, ok, want)
		}
	}
}

// A routine that missed several runs while lich was closed runs once, for the
// last of them.
func TestLatestCollapsesMissedRuns(t *testing.T) {
	r := api.Routine{Every: 30}
	anchor := at(7, "08:00")
	got, ok := latest(r, anchor, at(7, "08:00"), at(7, "11:15"))
	if !ok || !got.Equal(at(7, "11:00")) {
		t.Fatalf("latest = %v %v, want 11:00", got, ok)
	}
	if _, ok := latest(r, anchor, at(7, "11:00"), at(7, "11:15")); ok {
		t.Fatal("found an occurrence already handled")
	}
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	if got, ok := latest(r, month, month, at(7, "11:15")); !ok || !got.Equal(at(7, "11:00")) {
		t.Fatalf("latest after a month away = %v %v", got, ok)
	}
}

func TestValidate(t *testing.T) {
	good := api.Routine{Name: "hb", Every: 30, Prompt: "look"}
	if err := validate(good); err != nil {
		t.Fatal(err)
	}
	bad := map[string]api.Routine{
		"no name":         {Every: 30, Prompt: "p"},
		"both kinds":      {Name: "n", Every: 30, Clock: "09:00", Prompt: "p"},
		"neither kind":    {Name: "n", Prompt: "p"},
		"too often":       {Name: "n", Every: 1, Prompt: "p"},
		"bad clock":       {Name: "n", Clock: "9am", Prompt: "p"},
		"half the hours":  {Name: "n", Every: 30, ActiveFrom: "09:00", Prompt: "p"},
		"hours wrap":      {Name: "n", Every: 30, ActiveFrom: "22:00", ActiveTo: "06:00", Prompt: "p"},
		"no prompt":       {Name: "n", Every: 30},
		"day out of week": {Name: "n", Every: 30, Prompt: "p", Days: []int{7}},
	}
	for name, r := range bad {
		if validate(r) == nil {
			t.Errorf("%s: validated", name)
		}
	}
	if validRole("Team lead") != nil || validRole("two\nlines") == nil {
		t.Fatal("role validation")
	}
}
