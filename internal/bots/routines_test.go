package bots

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// How a routine's turn ends decides what the person hears, by the tool, by
// the marker in the final message, or by neither.
func TestRoutineOutcomeFollowsHowTheTurnEnds(t *testing.T) {
	cases := []struct {
		name      string
		quietTool bool
		final     string
		end       string
		want      string
	}{
		{"quiet by tool", true, "all fine", stateDone, api.RunQuiet},
		{"quiet by marker", false, "nothing new\n[[quiet]]", stateDone, api.RunQuiet},
		{"news", false, "CI is red on main", stateDone, api.RunReported},
		{"stopped by the person", false, "", stateInterrupted, api.RunStopped},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, "atlas")
			r.bot(t, "atlas")
			r.routine(t, "atlas", api.Routine{Every: 30})
			r.advance(30 * time.Minute)
			sent := r.f.sent("atlas")
			if len(sent) < 2 || !strings.Contains(sent[len(sent)-1], "look around") || !strings.Contains(sent[len(sent)-1], `topic="routine"`) {
				t.Fatalf("delivered = %q, want the routine's notice with its prompt", sent)
			}
			if c.quietTool {
				if _, err := r.Quiet(t.Context(), api.FromOptions{From: "atlas"}); err != nil {
					t.Fatal(err)
				}
			}
			r.turn("atlas", c.final, c.end)
			runs := r.runs(t, "atlas")
			if len(runs) != 1 || runs[0].Outcome != c.want {
				t.Fatalf("runs = %+v, want one %s", runs, c.want)
			}
		})
	}
}

// The quiet marker belongs to a routine's turn: one that answers the person,
// with no run in flight, records nothing and carries nothing into the next
// run, which still reaches the person.
func TestQuietMarkerOutsideARunIsIgnored(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	r.turn("atlas", "here is your answer\n[[quiet]]", stateDone)
	if runs := r.runs(t, "atlas"); len(runs) != 0 {
		t.Fatalf("a reply to the person left runs %+v", runs)
	}
	r.routine(t, "atlas", api.Routine{Every: 30})
	r.advance(30 * time.Minute)
	r.turn("atlas", "CI is red on main", stateDone)
	if runs := r.runs(t, "atlas"); len(runs) != 1 || runs[0].Outcome != api.RunReported {
		t.Fatalf("runs = %+v, want one reported", runs)
	}
}

// The done that ends the turn running when the routine arrived is not the
// routine's.
func TestRoutineIgnoresTheTurnItArrivedDuring(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	r.advance(30 * time.Minute)
	r.Observe("atlas", stateDone)
	if runs := r.runs(t, "atlas"); runs[0].Outcome != api.RunRunning {
		t.Fatalf("outcome after a stray done = %s, want still running", runs[0].Outcome)
	}
}

func TestBusySessionSkipsOvertakenRuns(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	r.f.set(&r.f.busy, "atlas", true)
	r.advance(30 * time.Minute)
	if runs := r.runs(t, "atlas"); len(runs) != 0 {
		t.Fatalf("runs while waiting = %+v, want none yet", runs)
	}
	r.advance(30 * time.Minute)
	runs := r.runs(t, "atlas")
	if len(runs) != 1 || runs[0].Outcome != api.RunSkipped {
		t.Fatalf("runs = %+v, want the overtaken one skipped", runs)
	}
	r.f.set(&r.f.busy, "atlas", false)
	r.advance(tick)
	if runs := r.runs(t, "atlas"); len(runs) != 2 || runs[0].Outcome != api.RunRunning {
		t.Fatalf("runs = %+v, want the latest delivered once free", runs)
	}
}

// A session with no process keeps its occurrences, and runs once when back.
func TestUnreachableSessionCatchesUpOnce(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	r.f.set(&r.f.down, "atlas", true)
	// Down past the last occurrence by ten minutes: the one it catches up on
	// is late, and says so.
	r.advance(3*time.Hour + 10*time.Minute)
	r.f.set(&r.f.down, "atlas", false)
	r.advance(tick)
	runs := r.runs(t, "atlas")
	if len(runs) != 1 || runs[0].Outcome != api.RunRunning {
		t.Fatalf("runs = %+v, want one catch-up run", runs)
	}
	if last := r.f.sent("atlas"); !strings.Contains(last[len(last)-1], "late") {
		t.Fatalf("catch-up notice = %q, want it to say it is late", last[len(last)-1])
	}
}

func TestCheckVerdicts(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30, Check: "probe"})
	verdict := checkQuiet
	r.check = func(context.Context, string, string) checkResult { return checkResult{verdict, "2 new issues"} }
	r.advance(30 * time.Minute)
	if runs := r.runs(t, "atlas"); len(runs) != 1 || runs[0].Outcome != api.RunSkipped {
		t.Fatalf("quiet check = %+v, want a skip", runs)
	}
	verdict = checkWake
	r.advance(30 * time.Minute)
	if last := r.f.sent("atlas"); !strings.Contains(last[len(last)-1], "2 new issues") {
		t.Fatalf("waking check = %q, want its output in the notice", last[len(last)-1])
	}
}

func TestFailuresPauseUntilResumed(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30, Check: "probe"})
	r.check = func(context.Context, string, string) checkResult { return checkResult{checkFailed, "boom"} }
	for range failureLimit + 2 {
		r.advance(30 * time.Minute)
	}
	if runs := r.runs(t, "atlas"); len(runs) != failureLimit {
		t.Fatalf("runs = %d, want %d failures then a pause", len(runs), failureLimit)
	}
	b, _, _ := r.db.Bot("atlas")
	if b.PausedReason != api.PausedFailures {
		t.Fatalf("bot = %+v, want paused for failures", b)
	}
	if _, err := r.Resume(t.Context(), api.SessionIDOptions{ID: "atlas"}); err != nil {
		t.Fatal(err)
	}
	r.check = func(context.Context, string, string) checkResult { return checkResult{checkWake, ""} }
	r.advance(30 * time.Minute)
	if runs := r.runs(t, "atlas"); runs[0].Outcome != api.RunRunning {
		t.Fatalf("after resume = %+v, want it running again", runs[0])
	}
}

func TestDailyLimitPausesUntilTomorrow(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	if _, err := r.SetLimit(t.Context(), api.SetBotLimitOptions{SessionID: "atlas", DailyLimit: 1}); err != nil {
		t.Fatal(err)
	}
	r.routine(t, "atlas", api.Routine{Every: 30})
	r.advance(30 * time.Minute)
	r.turn("atlas", "[[quiet]]", stateDone)
	r.advance(30 * time.Minute)
	b, _, _ := r.db.Bot("atlas")
	if b.PausedReason != api.PausedLimit || b.PausedUntil != startOfDay(r.now).AddDate(0, 0, 1).Unix() {
		t.Fatalf("bot = %+v, want paused until midnight", b)
	}
	r.now = startOfDay(r.now).AddDate(0, 0, 1).Add(9 * time.Hour)
	r.tick()
	if runs := r.runs(t, "atlas"); runs[0].Outcome != api.RunRunning {
		t.Fatalf("next day = %+v, want running", runs[0])
	}
}

// Waiting on the person reaches them outside the window, once.
func TestWaitingTellsThePersonOnce(t *testing.T) {
	r := newRig(t, "atlas")
	r.f.attached = false // set before anything runs
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	r.advance(30 * time.Minute)
	r.Observe("atlas", stateBusy)
	r.Observe("atlas", stateWaiting)
	r.Observe("atlas", stateWaiting)
	if len(r.f.notified) != 1 || !strings.Contains(r.f.notified[0], "waiting") {
		t.Fatalf("notified = %q, want one waiting notice", r.f.notified)
	}
}

// What the person set, an agent cannot change.
func TestAgentCannotTouchThePersonsRoutine(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	mine := r.routine(t, "atlas", api.Routine{Every: 30})
	if _, err := r.DeleteOwnRoutine(t.Context(), api.OwnRoutineIDOptions{From: "atlas", ID: mine.ID}); err == nil {
		t.Fatal("an agent deleted the person's routine")
	}
	own, err := r.SaveOwnRoutine(t.Context(), api.SaveOwnRoutineOptions{From: "atlas", Routine: api.Routine{Name: "standup", Clock: "09:00", Prompt: "p"}})
	if err != nil || own.By != api.ScheduledByAgent {
		t.Fatalf("own routine = %+v %v", own, err)
	}
	if _, err := r.DeleteOwnRoutine(t.Context(), api.OwnRoutineIDOptions{From: "atlas", ID: own.ID}); err != nil {
		t.Fatal(err)
	}
}

// A bot maintains a routine the person set: it may change it, and the
// routine stays the person's; deleting it stays the person's call.
func TestAgentMaintainsThePersonsRoutine(t *testing.T) {
	r := newRig(t, "atlas", "other")
	r.bot(t, "atlas")
	r.bot(t, "other")
	mine := r.routine(t, "atlas", api.Routine{Every: 30})
	edit := mine
	edit.Prompt, edit.Every = "look closer", 45
	got, err := r.SaveOwnRoutine(t.Context(), api.SaveOwnRoutineOptions{From: "atlas", Routine: edit})
	if err != nil {
		t.Fatal(err)
	}
	if got.Prompt != "look closer" || got.Every != 45 || got.By != "" {
		t.Fatalf("edited routine = %+v, want the new prompt and every, by the person", got)
	}
	if _, err := r.SaveOwnRoutine(t.Context(), api.SaveOwnRoutineOptions{From: "other", Routine: edit}); err == nil {
		t.Fatal("a bot edited another bot's routine")
	}
	if _, err := r.DeleteOwnRoutine(t.Context(), api.OwnRoutineIDOptions{From: "atlas", ID: mine.ID}); err == nil {
		t.Fatal("an agent deleted the person's routine")
	}
}

func TestBecomingABotWritesItsFilesAndTellsIt(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	eventually(t, "the bot notice", func() bool { return len(r.f.sent("atlas")) == 1 })
	if !strings.Contains(r.f.sent("atlas")[0], "INSTRUCTIONS.md") {
		t.Fatalf("notice = %q", r.f.sent("atlas")[0])
	}
	if _, err := r.SaveRoutine(t.Context(), api.SaveRoutineOptions{Routine: api.Routine{SessionID: "nobody", Name: "x", Every: 30, Prompt: "p"}}); err == nil {
		t.Fatal("saved a routine for a session that is no bot")
	}
}

// A provider that never reports the turn's end does not hold its bot forever.
// A run lich died under is stopped when lich is back: no failure, and its
// routine waits for its next occurrence instead of running again.
func TestARunLichDiedUnderIsStoppedAtTheNextStart(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	if err := r.db.SetBotFailures("atlas", failureLimit-1); err != nil {
		t.Fatal(err)
	}
	r.advance(30 * time.Minute)
	r.Observe("atlas", stateBusy)
	delivered := len(r.f.sent("atlas"))

	r.Service.runs = map[string]*run{} // the backend's memory, gone with it
	if err := r.db.StopOpenRuns(); err != nil {
		t.Fatal(err)
	}
	r.advance(tick)

	runs, err := r.Runs(t.Context(), api.BotRunsOptions{SessionID: "atlas"})
	if err != nil || len(runs) != 1 || runs[0].Outcome != api.RunStopped || runs[0].Ended != runs[0].Started {
		t.Fatalf("runs = %+v (%v), want the cut one stopped and no other", runs, err)
	}
	if b, _, _ := r.db.Bot("atlas"); b.Failures != failureLimit-1 || b.PausedUntil != 0 {
		t.Errorf("bot = %+v, want its failures as they were and no pause", b)
	}
	if got := len(r.f.sent("atlas")); got != delivered {
		t.Errorf("the routine was delivered %d times more, want none", got-delivered)
	}
}

// The time a turn waits on the person is not the routine's: only what it worked
// counts toward maxRunLength, before the question and after the answer.
func TestARunWaitingOnThePersonKeepsItsTime(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	r.advance(30 * time.Minute)
	started := r.runs(t, "atlas")[0].ID
	outcome := func() string {
		runs := r.runs(t, "atlas")
		return runs[slices.IndexFunc(runs, func(rr api.RoutineRun) bool { return rr.ID == started })].Outcome
	}
	r.Observe("atlas", stateBusy)
	r.advance(time.Hour)
	r.Observe("atlas", stateWaiting)
	r.advance(maxRunLength)
	r.Observe("atlas", stateWaiting)
	r.advance(maxRunLength)
	if got := outcome(); got != api.RunWaiting {
		t.Fatalf("a run waiting on the person = %s, want it still waiting", got)
	}
	r.Observe("atlas", stateBusy)
	r.advance(maxRunLength - time.Hour)
	if got := outcome(); got != api.RunRunning {
		t.Fatalf("an answered run with its time not up = %s, want running", got)
	}
	r.advance(time.Minute)
	if got := outcome(); got != api.RunFailed {
		t.Fatalf("an answered run past its time = %s, want failed", got)
	}
}

// Nobody can answer a session whose process is gone, so its run's time counts
// again instead of holding the bot's routines for good.
func TestARunWaitingInADeadSessionStillEnds(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	r.advance(30 * time.Minute)
	r.Observe("atlas", stateBusy)
	r.Observe("atlas", stateWaiting)
	r.f.set(&r.f.down, "atlas", true)
	r.advance(tick)
	r.advance(maxRunLength + tick)
	if runs := r.runs(t, "atlas"); runs[len(runs)-1].Outcome != api.RunFailed {
		t.Fatalf("runs = %+v, want the abandoned one failed", runs)
	}
}

func TestStaleRunEndsAsFailure(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	r.advance(30 * time.Minute)
	r.advance(maxRunLength + time.Minute)
	runs := r.runs(t, "atlas")
	if len(runs) != 2 || runs[1].Outcome != api.RunFailed || runs[0].Outcome != api.RunRunning {
		t.Fatalf("runs = %+v, want the stale one failed and the next one running", runs)
	}
}

// A bot's channel seat manages the bot's routines as the bot does, and they
// stay the bot's; no other session does, one the bot opened or another bot's
// seat included.
func TestChannelSeatManagesItsBotsRoutines(t *testing.T) {
	r := newRig(t, "atlas", "other", "plain")
	r.bot(t, "atlas")
	r.bot(t, "other")
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", Members: []string{"atlas", "other"}})
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range []struct{ bot, seat string }{{"atlas", "atlas-seat"}, {"other", "other-seat"}, {"atlas", "atlas-child"}} {
		if err := r.sp.add(t.Context(), s.bot, s.seat, s.seat, "claude", 50+i); err != nil {
			t.Fatal(err)
		}
	}
	for _, bot := range []string{"atlas", "other"} {
		if err := r.db.SetSeat(c.ID, bot, bot+"-seat"); err != nil {
			t.Fatal(err)
		}
	}

	saved, err := r.SaveOwnRoutine(t.Context(), api.SaveOwnRoutineOptions{From: "atlas-seat", Routine: api.Routine{Name: "standup", Clock: "09:00", Prompt: "p"}})
	if err != nil {
		t.Fatalf("a seat could not add its bot's routine: %v", err)
	}
	if saved.SessionID != "atlas" || saved.By != api.ScheduledByAgent {
		t.Fatalf("saved = %+v, want it atlas's, added by the agent", saved)
	}
	person := r.routine(t, "atlas", api.Routine{Every: 30})

	for from, want := range map[string]int{"atlas": 2, "atlas-seat": 2, "other": 0, "other-seat": 0, "plain": 0, "atlas-child": 0, "": 0} {
		if own, err := r.OwnRoutines(t.Context(), api.FromOptions{From: from}); err != nil || len(own) != want {
			t.Errorf("%q lists %d routines (%v), want %d", from, len(own), err, want)
		}
	}
	for _, from := range []string{"other", "other-seat", "plain", "atlas-child", ""} {
		if _, err := r.SaveOwnRoutine(t.Context(), api.SaveOwnRoutineOptions{From: from, Routine: saved}); err == nil {
			t.Errorf("%q edited atlas's routine", from)
		}
		if _, err := r.DeleteOwnRoutine(t.Context(), api.OwnRoutineIDOptions{From: from, ID: saved.ID}); err == nil {
			t.Errorf("%q deleted atlas's routine", from)
		}
	}

	saved.Clock = "10:00"
	if got, err := r.SaveOwnRoutine(t.Context(), api.SaveOwnRoutineOptions{From: "atlas-seat", Routine: saved}); err != nil || got.Clock != "10:00" || got.SessionID != "atlas" {
		t.Fatalf("edit from the seat = %+v %v", got, err)
	}
	if _, err := r.DeleteOwnRoutine(t.Context(), api.OwnRoutineIDOptions{From: "atlas-seat", ID: person.ID}); err == nil {
		t.Fatal("a seat deleted a routine the person set")
	}
	if _, err := r.DeleteOwnRoutine(t.Context(), api.OwnRoutineIDOptions{From: "atlas-seat", ID: saved.ID}); err != nil {
		t.Fatalf("a seat could not delete its bot's routine: %v", err)
	}
}

// A bot's routine runs in the bot's session while a person talks to its
// channel seat: quiet called from the seat is not about that run.
func TestChannelSeatDoesNotQuietItsBotsRun(t *testing.T) {
	r := seatedRig(t)
	r.routine(t, "atlas", api.Routine{Every: 30})
	r.advance(30 * time.Minute)
	if _, err := r.Quiet(t.Context(), api.FromOptions{From: "atlas-seat"}); err == nil {
		t.Fatal("a seat quieted the run in its bot's session")
	}
	if _, err := r.Quiet(t.Context(), api.FromOptions{From: "atlas"}); err != nil {
		t.Fatal(err)
	}
}

// A run waits on the person only until its session works again: the bot and
// the run's own row both follow each wait and each answer, over an event. The
// person is notified of the first wait alone.
func TestRunStopsWaitingOnceAnswered(t *testing.T) {
	for _, p := range providers.Registry {
		t.Run(p.ID, func(t *testing.T) { runStopsWaitingOnceAnswered(t, p.ID) })
	}
}

func runStopsWaitingOnceAnswered(t *testing.T, kind string) {
	t.Helper()
	r := newRigOf(t, kind, "atlas")
	r.f.attached = false
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	r.advance(30 * time.Minute)
	r.Observe("atlas", stateBusy)
	for i, step := range []struct{ state, want string }{
		{stateWaiting, api.RunWaiting}, {stateBusy, api.RunRunning}, {stateWaiting, api.RunWaiting}, {stateBusy, api.RunRunning},
	} {
		r.f.events = nil
		r.Observe("atlas", step.state)
		bots, err := r.List(t.Context(), api.None{})
		if err != nil {
			t.Fatal(err)
		}
		if bots[0].RunState != step.want {
			t.Errorf("step %d, %s: the bot is %s, want %s", i, step.state, bots[0].RunState, step.want)
		}
		if runs := r.runs(t, "atlas"); runs[0].Outcome != step.want {
			t.Errorf("step %d, %s: its run is %s, want %s", i, step.state, runs[0].Outcome, step.want)
		}
		if !slices.Contains(r.f.events, api.BotsEvent.Name) {
			t.Errorf("step %d, %s: sent no bots event", i, step.state)
		}
	}
	if len(r.f.notified) != 1 {
		t.Errorf("notified %q, want the first wait alone", r.f.notified)
	}
}

// A routine switched off runs only by hand. Switched on again it waits for its
// next time, with nothing of what it missed, and switching on one already on
// loses nothing it owes.
func TestARoutineSwitchedOffRunsOnlyByHand(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	rt := r.routine(t, "atlas", api.Routine{Every: 30})
	turnRoutine := func(on bool) {
		t.Helper()
		if _, err := r.SwitchRoutine(t.Context(), api.SwitchRoutineOptions{ID: rt.ID, On: on}); err != nil {
			t.Fatal(err)
		}
	}
	listed := func() api.Routine {
		t.Helper()
		bots, err := r.List(t.Context(), api.None{})
		if err != nil {
			t.Fatal(err)
		}
		return bots[0].Routines[0]
	}
	turnRoutine(false)
	if got := listed(); !got.Off || got.Next != 0 {
		t.Errorf("off, it is listed as %+v, want off with no next run", got)
	}
	r.advance(2 * time.Hour)
	if runs := r.runs(t, "atlas"); len(runs) != 0 {
		t.Fatalf("off, it ran: %+v", runs)
	}
	if _, err := r.RunNow(t.Context(), api.RoutineIDOptions{ID: rt.ID}); err != nil {
		t.Fatal(err)
	}
	r.turn("atlas", "done", stateDone)
	if runs := r.runs(t, "atlas"); len(runs) != 1 {
		t.Fatalf("Run now while off left runs %+v, want one", runs)
	}

	r.advance(10 * time.Minute)
	turnRoutine(true)
	r.advance(10 * time.Minute)
	if runs := r.runs(t, "atlas"); len(runs) != 1 {
		t.Fatalf("on again, it caught up on what it missed: %+v", runs)
	}
	if got := listed(); got.Off || got.Next == 0 {
		t.Errorf("on again, it is listed as %+v, want its next run", got)
	}
	r.advance(10 * time.Minute)
	if runs := r.runs(t, "atlas"); len(runs) != 2 {
		t.Fatalf("on again, its next time left runs %+v, want two", runs)
	}
	r.turn("atlas", "done", stateDone)

	r.f.set(&r.f.busy, "atlas", true)
	r.advance(30 * time.Minute)
	turnRoutine(true)
	r.f.set(&r.f.busy, "atlas", false)
	r.advance(time.Minute)
	if runs := r.runs(t, "atlas"); len(runs) != 3 {
		t.Errorf("switched on while on, it dropped the run it owed: %+v", runs)
	}
}

// A routine switched off while the sweep waits on a check, another bot's or its
// own, does not run in that sweep; run by hand, its check does not stop it.
func TestARoutineSwitchedOffDuringACheckDoesNotRun(t *testing.T) {
	off := func(t *testing.T, r *rig, id string) {
		t.Helper()
		if _, err := r.SwitchRoutine(t.Context(), api.SwitchRoutineOptions{ID: id, On: false}); err != nil {
			t.Error(err)
		}
	}
	t.Run("another's", func(t *testing.T) {
		r := newRig(t, "ada", "bob")
		r.bot(t, "ada")
		r.bot(t, "bob")
		r.routine(t, "ada", api.Routine{Every: 30, Check: "slow"})
		later := r.routine(t, "bob", api.Routine{Every: 30})
		r.check = func(context.Context, string, string) checkResult {
			off(t, r, later.ID)
			return checkResult{checkWake, ""}
		}
		r.advance(31 * time.Minute)
		if ada, bob := r.runs(t, "ada"), r.runs(t, "bob"); len(ada) != 1 || len(bob) != 0 {
			t.Errorf("runs %+v and %+v, want only the one still on", ada, bob)
		}
	})
	for name, verdict := range map[string]int{"wakes": checkWake, "quiet": checkQuiet, "fails": checkFailed} {
		t.Run("its own "+name, func(t *testing.T) {
			r := newRig(t, "ada")
			r.bot(t, "ada")
			rt := r.routine(t, "ada", api.Routine{Every: 30, Check: "slow"})
			r.check = func(context.Context, string, string) checkResult {
				off(t, r, rt.ID)
				return checkResult{verdict, "out"}
			}
			r.advance(31 * time.Minute)
			if got := r.runs(t, "ada"); len(got) != 0 || len(wakes(r)) != 0 {
				t.Errorf("runs %+v, wakes %q, want none", got, wakes(r))
			}
		})
	}
	t.Run("by hand", func(t *testing.T) {
		r := newRig(t, "ada")
		r.bot(t, "ada")
		rt := r.routine(t, "ada", api.Routine{Every: 30, Check: "slow"})
		r.check = func(context.Context, string, string) checkResult { off(t, r, rt.ID); return checkResult{checkWake, ""} }
		if _, err := r.RunNow(t.Context(), api.RoutineIDOptions{ID: rt.ID}); err != nil {
			t.Fatal(err)
		}
		if got := wakes(r); len(got) != 1 {
			t.Errorf("Run now woke it %d times, want once", len(got))
		}
	})
}

// hookedForge calls back during a look, or while it fills the news in.
type hookedForge struct {
	*fakeForge
	look, detail func()
}

func (h hookedForge) Events(path, event string) ([]api.ForgeNews, error) {
	h.look()
	return h.fakeForge.Events(path, event)
}

func (h hookedForge) Detailed(path, event string, news []api.ForgeNews) []api.ForgeNews {
	h.detail()
	return h.fakeForge.Detailed(path, event, news)
}

func TestARoutineSwitchedOffDuringALookDoesNotRun(t *testing.T) {
	for _, during := range []string{"look", "detail", "failing look"} {
		t.Run(during, func(t *testing.T) {
			r, ff := eventRig(t, api.RoutineFilter{})
			r.advance(2 * time.Minute)
			ff.set(pr(1, "main", false))
			if during == "failing look" {
				ff.err = errors.New("no answer")
			}
			off := func() {
				bots, err := r.List(t.Context(), api.None{})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := r.SwitchRoutine(t.Context(), api.SwitchRoutineOptions{ID: bots[0].Routines[0].ID, On: false}); err != nil {
					t.Error(err)
				}
			}
			h := hookedForge{fakeForge: ff, look: off, detail: func() {}}
			if during == "detail" {
				h.look, h.detail = func() {}, off
			}
			r.SetForge(h)
			r.advance(2 * time.Minute)
			if got := r.runs(t, "ada"); len(got) != 0 || len(wakes(r)) != 0 {
				t.Errorf("runs %+v, wakes %q, want none", got, wakes(r))
			}
		})
	}
}

// A clock routine an older lich kept from running by its hours owes nothing from
// then: the store starts it from the update (store.ownNoClockRuns), and it first
// runs at its next time. From there one missed while lich was closed is caught up.
func TestAClockRoutineOutsideItsHoursStartsAtItsNextTime(t *testing.T) {
	r := newRig(t, "ada")
	r.bot(t, "ada")
	rt := r.routine(t, "ada", api.Routine{Clock: "09:00", ActiveFrom: "10:00", ActiveTo: "18:00"})
	r.now = r.now.Add(3 * 24 * time.Hour)
	if err := r.db.SetRoutineDue(rt.ID, r.now.Unix()); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		wait time.Duration
		want int
	}{{time.Minute, 0}, {22*time.Hour + 58*time.Minute, 0}, {time.Minute, 1}, {50 * time.Hour, 2}} {
		r.advance(step.wait)
		if got := r.runs(t, "ada"); len(got) != step.want {
			t.Fatalf("at %v: %d runs, want %d", r.now, len(got), step.want)
		}
		r.turn("ada", "done", stateDone)
	}
}

// Saving a routine, by the person or by its bot, leaves its switch alone: only
// the switch turns it back on.
func TestSavingARoutineKeepsItsSwitch(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	rt := r.routine(t, "atlas", api.Routine{Every: 30})
	if _, err := r.SwitchRoutine(t.Context(), api.SwitchRoutineOptions{ID: rt.ID}); err != nil {
		t.Fatal(err)
	}
	rt.Prompt, rt.Off = "look twice", false
	saved, err := r.SaveOwnRoutine(t.Context(), api.SaveOwnRoutineOptions{From: "atlas", Routine: rt})
	if err != nil || !saved.Off || saved.Next != 0 {
		t.Errorf("saved by its bot: %+v %v, want it off still", saved, err)
	}
	if _, err := r.SaveRoutine(t.Context(), api.SaveRoutineOptions{Routine: rt}); err != nil {
		t.Fatal(err)
	}
	if stored, _, err := r.db.Routine(rt.ID); err != nil || !stored.Off || stored.Prompt != "look twice" {
		t.Errorf("saved by the person: %+v %v, want the new prompt and off still", stored, err)
	}
	if _, err := r.SwitchRoutine(t.Context(), api.SwitchRoutineOptions{ID: "gone", On: true}); err == nil {
		t.Error("switched a routine there is none of")
	}
}
