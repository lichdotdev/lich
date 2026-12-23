package bots

import (
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/terminal"
)

// failTurn runs the routine now due to a turn that ends in fault.
func (r *rig) failTurn(id, end string, fault terminal.TurnFault) {
	r.f.mu.Lock()
	r.f.faults[id] = fault
	r.f.mu.Unlock()
	r.turn(id, "words of an earlier turn", end)
}

// A turn its provider ended on an error is a failed run saying why, never one
// that finished, and what it does to the bot follows from the cause.
func TestAFailedTurnIsAFailedRun(t *testing.T) {
	const before = 2
	reset := time.Date(2026, 12, 7, 15, 0, 0, 0, time.Local).Unix()
	for _, c := range []struct {
		name  string
		end   string
		fault terminal.TurnFault
		want  string
		fails int
		until int64
	}{
		{"an expired login pauses at once", stateDone, terminal.TurnFault{Failed: true, Reason: "Not logged in", Login: true}, api.RunFailed, before + 1, pausedForever},
		{"a usage limit waits for its reset", stateDone, terminal.TurnFault{Failed: true, Reason: "You've hit your session limit", ResetsAt: reset}, api.RunFailed, before + 1, reset},
		{"Codex ends a limited turn as interrupted", stateInterrupted, terminal.TurnFault{Failed: true, ResetsAt: reset}, api.RunFailed, before + 1, reset},
		{"a reset already past waits for nothing", stateDone, terminal.TurnFault{Failed: true, Reason: "You've hit your session limit", ResetsAt: 1000}, api.RunFailed, before + 1, 0},
		{"any other error only counts", stateDone, terminal.TurnFault{Failed: true, Reason: "API Error: 529 overloaded"}, api.RunFailed, before + 1, 0},
		{"a turn its process died under is stopped", stateDone, terminal.TurnFault{Failed: true, Reason: "The agent's process exited.", Cut: true}, api.RunStopped, before, 0},
		{"a finished turn forgets the failures", stateDone, terminal.TurnFault{}, api.RunReported, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, "atlas")
			r.f.attached = false
			r.bot(t, "atlas")
			r.routine(t, "atlas", api.Routine{Every: 30})
			if err := r.db.SetBotFailures("atlas", before); err != nil {
				t.Fatal(err)
			}
			r.advance(30 * time.Minute)
			r.failTurn("atlas", c.end, c.fault)

			runs := r.runs(t, "atlas")
			if len(runs) != 1 || runs[0].Outcome != c.want {
				t.Fatalf("runs = %+v, want one %s", runs, c.want)
			}
			b, _, _ := r.db.Bot("atlas")
			if b.Failures != c.fails || b.PausedUntil != c.until {
				t.Errorf("bot has %d failures, paused until %d; want %d and %d", b.Failures, b.PausedUntil, c.fails, c.until)
			}
			if c.want != api.RunFailed {
				return
			}
			if runs[0].Summary != c.fault.Reason {
				t.Errorf("summary = %q, want the reason", runs[0].Summary)
			}
			if len(r.f.notified) != 1 || !strings.Contains(r.f.notified[0], "failed") || !strings.HasSuffix(r.f.notified[0], c.fault.Reason) {
				t.Errorf("notified = %q, want the reason told once", r.f.notified)
			}
		})
	}
}

// Failures of any cause add up to the pause a failing check earns.
func TestFailedTurnsInARowPauseTheBot(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	for range failureLimit {
		r.advance(30 * time.Minute)
		r.failTurn("atlas", stateDone, terminal.TurnFault{Failed: true, Reason: "API Error: 529 overloaded"})
	}
	if b, _, _ := r.db.Bot("atlas"); b.PausedUntil != pausedForever || b.PausedReason != api.PausedFailures {
		t.Fatalf("bot = %+v, want paused after %d failed turns", b, failureLimit)
	}
}

// A usage limit spends no try before its reset, and the routine runs again by
// itself after it.
func TestALimitedRoutineRunsAgainAfterTheReset(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	r.advance(30 * time.Minute)
	r.failTurn("atlas", stateDone, terminal.TurnFault{Failed: true, Reason: "You've hit your session limit", ResetsAt: r.now.Add(2 * time.Hour).Unix()})
	for range 3 {
		r.advance(30 * time.Minute)
	}
	if runs := r.runs(t, "atlas"); len(runs) != 1 {
		t.Fatalf("runs before the reset = %+v, want the failed one alone", runs)
	}
	r.advance(30 * time.Minute)
	r.advance(30 * time.Minute)
	if runs := r.runs(t, "atlas"); len(runs) != 2 || runs[0].Outcome != api.RunRunning {
		t.Fatalf("runs after the reset = %+v, want it running again", runs)
	}
}

// A shorter wait never lifts a longer pause: a run in the bot's other session
// may hit its limit after the login was found missing.
func TestALimitDoesNotShortenAPause(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	r.countFailure("atlas", pausedForever)
	r.countFailure("atlas", r.now.Add(time.Hour).Unix())
	if b, _, _ := r.db.Bot("atlas"); b.PausedUntil != pausedForever {
		t.Fatalf("paused until %d, want until resumed", b.PausedUntil)
	}
}

// The hook that ends a turn can run before the transcript holds that end: the
// run waits for it instead of reading as finished.
func TestARunWaitsForItsTurnsEndOnRecord(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	r.advance(30 * time.Minute)
	r.f.mu.Lock()
	r.f.unsettled["atlas"] = 1
	r.f.mu.Unlock()
	r.failTurn("atlas", stateDone, terminal.TurnFault{Failed: true, Reason: "Not logged in", Login: true})
	r.delivering.Wait()
	if runs := r.runs(t, "atlas"); len(runs) != 1 || runs[0].Outcome != api.RunFailed {
		t.Fatalf("runs = %+v, want the failure read once on record", runs)
	}
}

// A failure a chat already told stands while the run waits for the record: a
// message queued behind the turn starts the next one, which forgets it. The
// record only adds the reset.
func TestAFailureKnownAtTheTurnsEndStands(t *testing.T) {
	const before = 2
	reset := time.Date(2026, 12, 7, 15, 0, 0, 0, time.Local).Unix()
	login := terminal.TurnFault{Failed: true, Reason: "Not logged in", Login: true}
	limit := terminal.TurnFault{Failed: true, Reason: "You've hit your session limit"}
	onRecord := limit
	onRecord.ResetsAt = reset
	for _, c := range []struct {
		name        string
		early, late terminal.TurnFault
		until       int64
	}{
		{"a missing login, the next turn begun", login, terminal.TurnFault{}, pausedForever},
		{"a limit, the next turn begun", limit, terminal.TurnFault{}, 0},
		{"a limit whose reset comes with the record", limit, onRecord, reset},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, "atlas")
			r.bot(t, "atlas")
			r.routine(t, "atlas", api.Routine{Every: 30})
			if err := r.db.SetBotFailures("atlas", before); err != nil {
				t.Fatal(err)
			}
			r.advance(30 * time.Minute)
			r.f.mu.Lock()
			r.f.unsettled["atlas"], r.f.early["atlas"] = 1, c.early
			r.f.mu.Unlock()
			r.failTurn("atlas", stateDone, c.late)
			r.delivering.Wait()
			if runs := r.runs(t, "atlas"); len(runs) != 1 || runs[0].Outcome != api.RunFailed || runs[0].Summary != c.early.Reason {
				t.Fatalf("runs = %+v, want one failed on %q", runs, c.early.Reason)
			}
			if b, _, _ := r.db.Bot("atlas"); b.Failures != before+1 || b.PausedUntil != c.until {
				t.Errorf("bot has %d failures, paused until %d; want %d and %d", b.Failures, b.PausedUntil, before+1, c.until)
			}
		})
	}
}
