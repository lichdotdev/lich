package bots

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lichdotdev/lich/api"
)

const (
	// minEvery is the shortest interval a routine repeats on. Every run is a
	// turn spent from the person's plan, and the products this follows settled
	// on five minutes as the floor (xAI's Grok Bot routines).
	minEvery = 5
	// maxEvery is a week: past it a clock routine says the same thing better.
	maxEvery = 7 * 24 * 60
	// horizon bounds the search for the next occurrence. A week covers any
	// combination of days and active hours a routine can name.
	horizon = 8 * 24 * time.Hour
	// routineNameLimit and checkLimit bound what is typed into a list row and
	// a shell line; promptLimit is the relay's own (internal/relay, PromptLimit).
	routineNameLimit = 60
	checkLimit       = 1024
	promptLimit      = 8192
	roleLimit        = 40
)

const clockLayout = "15:04"

// validate says what is wrong with a routine before it is saved.
func validate(r api.Routine) error {
	switch {
	case strings.TrimSpace(r.Name) == "" || utf8.RuneCountInString(r.Name) > routineNameLimit:
		return fmt.Errorf("a routine needs a name of at most %d characters", routineNameLimit)
	case r.Event != "" && !slices.Contains(api.RoutineEvents, r.Event):
		return fmt.Errorf("unknown routine event %q", r.Event)
	case r.Event != "" && (r.Clock != "" || r.Every < api.EventEveryMin || r.Every > maxEvery):
		return fmt.Errorf("an event routine looks every %d to %d minutes", api.EventEveryMin, maxEvery)
	case r.Event == api.EventRunFinished && r.Filter.Base != "":
		return errors.New("run_finished narrows by workflow alone: give its name or file as the label, no base")
	case r.Event != "" && r.Check != "":
		return errors.New("an event routine has no check: the event is what wakes it")
	case r.Event == "" && (r.Every == 0) == (r.Clock == ""):
		return errors.New("a routine repeats every N minutes or at a clock time, one of the two")
	case r.Event == "" && r.Every != 0 && (r.Every < minEvery || r.Every > maxEvery):
		return fmt.Errorf("a routine repeats every %d to %d minutes", minEvery, maxEvery)
	case r.Clock != "" && !isClock(r.Clock):
		return fmt.Errorf("clock %q is not HH:MM", r.Clock)
	case (r.ActiveFrom == "") != (r.ActiveTo == ""):
		return errors.New("active hours need both a start and an end")
	case r.ActiveFrom != "" && (!isClock(r.ActiveFrom) || !isClock(r.ActiveTo) || r.ActiveFrom >= r.ActiveTo):
		// shortcut: hours that wrap past midnight (22:00 to 06:00) are refused;
		// split them in two routines until someone asks for a night shift.
		return errors.New("active hours are HH:MM to a later HH:MM on the same day")
	case strings.TrimSpace(r.Prompt) == "" || len(r.Prompt) > promptLimit:
		return fmt.Errorf("a routine needs a prompt of at most %d bytes", promptLimit)
	case len(r.Check) > checkLimit:
		return fmt.Errorf("the check command is capped at %d bytes", checkLimit)
	}
	for _, d := range r.Days {
		if d < 0 || d > 6 {
			return fmt.Errorf("day %d is not 0 (Sunday) to 6 (Saturday)", d)
		}
	}
	return nil
}

func validRole(role string) error {
	if strings.ContainsAny(role, "\r\n") || utf8.RuneCountInString(role) > roleLimit {
		return fmt.Errorf("a role is one line of at most %d characters", roleLimit)
	}
	return nil
}

func isClock(s string) bool {
	_, err := time.Parse(clockLayout, s)
	return err == nil && len(s) == len(clockLayout)
}

// next is the first occurrence of r strictly after after, and false when there
// is none inside horizon. anchor is where an interval's grid starts.
func next(r api.Routine, anchor, after time.Time) (time.Time, bool) {
	if r.Every > 0 {
		return nextOnGrid(r, anchor, after)
	}
	return nextAtClock(r, after)
}

func nextOnGrid(r api.Routine, anchor, after time.Time) (time.Time, bool) {
	step := time.Duration(r.Every) * time.Minute
	t := anchor
	if after.After(anchor) || after.Equal(anchor) {
		t = anchor.Add((after.Sub(anchor)/step + 1) * step)
	}
	for limit := after.Add(horizon); !t.After(limit); {
		if allowed(r, t) {
			return t, true
		}
		// Outside the allowed hours the grid is left for the window's opening:
		// a heartbeat that starts at 9:00 runs at 9:00, not at the first grid
		// point after it.
		open, ok := nextOpening(r, t)
		if !ok {
			return time.Time{}, false
		}
		t = open
	}
	return time.Time{}, false
}

func nextAtClock(r api.Routine, after time.Time) (time.Time, bool) {
	c, _ := time.Parse(clockLayout, r.Clock)
	for d := range 8 {
		day := after.AddDate(0, 0, d)
		t := time.Date(day.Year(), day.Month(), day.Day(), c.Hour(), c.Minute(), 0, 0, after.Location())
		if t.After(after) && allowed(r, t) {
			return t, true
		}
	}
	return time.Time{}, false
}

// allowed is whether r may run at t: on one of its days, inside its hours.
func allowed(r api.Routine, t time.Time) bool {
	if len(r.Days) > 0 && !slices.Contains(r.Days, int(t.Weekday())) {
		return false
	}
	if r.ActiveFrom == "" {
		return true
	}
	hm := t.Format(clockLayout)
	return hm >= r.ActiveFrom && hm < r.ActiveTo
}

// nextOpening is the first moment after t the routine's days and hours allow.
func nextOpening(r api.Routine, t time.Time) (time.Time, bool) {
	from := "00:00"
	if r.ActiveFrom != "" {
		from = r.ActiveFrom
	}
	c, _ := time.Parse(clockLayout, from)
	for d := range 8 {
		day := t.AddDate(0, 0, d)
		open := time.Date(day.Year(), day.Month(), day.Day(), c.Hour(), c.Minute(), 0, 0, t.Location())
		if open.After(t) && allowed(r, open) {
			return open, true
		}
	}
	return time.Time{}, false
}

// latest is the last occurrence of r after since and at or before now: the
// one a routine that missed several runs once, and false when none came due.
func latest(r api.Routine, anchor, since, now time.Time) (time.Time, bool) {
	// Only the last one is wanted, and anything older than horizon cannot be
	// it: a bot closed for a month starts its search a week back, not a month.
	if floor := now.Add(-horizon); since.Before(floor) {
		since = floor
	}
	var last time.Time
	found := false
	for t, ok := next(r, anchor, since); ok && !t.After(now); t, ok = next(r, anchor, t) {
		last, found = t, true
	}
	return last, found
}

// startOfDay is local midnight of t's day, where a bot's daily limit restarts.
func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}
