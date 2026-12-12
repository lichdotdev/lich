package bots

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

func TestListShowsRoutinesNextRunAndRunInFlight(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	rt := r.routine(t, "atlas", api.Routine{Every: 30})
	bots, err := r.List(t.Context(), api.None{})
	if err != nil || len(bots) != 1 || len(bots[0].Routines) != 1 || bots[0].Routines[0].Next != r.now.Add(30*time.Minute).Unix() {
		t.Fatalf("list = %+v %v", bots, err)
	}
	if _, err := r.RunNow(t.Context(), api.RoutineIDOptions{ID: rt.ID}); err != nil {
		t.Fatal(err)
	}
	bots, _ = r.List(t.Context(), api.None{})
	if bots[0].Running != "heartbeat" || bots[0].RunState != api.RunRunning {
		t.Fatalf("in flight = %+v", bots[0])
	}
	if _, err := r.RunNow(t.Context(), api.RoutineIDOptions{ID: rt.ID}); err == nil {
		t.Fatal("ran a routine twice at once")
	}
	if _, err := r.RunNow(t.Context(), api.RoutineIDOptions{ID: "nope"}); err == nil {
		t.Fatal("ran a routine that does not exist")
	}
}

func TestOwnRoleAndRoutinesFromTheAgent(t *testing.T) {
	r := newRig(t, "atlas")
	if _, err := r.SetOwnRole(t.Context(), api.SetOwnRoleOptions{From: "atlas", Role: "Scout"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SaveOwnRoutine(t.Context(), api.SaveOwnRoutineOptions{From: "atlas", Routine: api.Routine{Name: "n", Every: 60, Prompt: "p"}}); err != nil {
		t.Fatal(err)
	}
	own, err := r.OwnRoutines(t.Context(), api.FromOptions{From: "atlas"})
	if err != nil || len(own) != 1 {
		t.Fatalf("own = %+v %v", own, err)
	}
	if _, err := r.SetOwnRole(t.Context(), api.SetOwnRoleOptions{From: "atlas", Role: ""}); err != nil {
		t.Fatal(err)
	}
	if own, _ := r.OwnRoutines(t.Context(), api.FromOptions{From: "atlas"}); len(own) != 0 {
		t.Fatalf("routines after the role was dropped = %+v", own)
	}
	if _, err := r.SetOwnRole(t.Context(), api.SetOwnRoleOptions{From: "ghost", Role: "x"}); err == nil {
		t.Fatal("a role for a session that does not exist")
	}
	if _, err := r.Quiet(t.Context(), api.FromOptions{From: "atlas"}); err == nil {
		t.Fatal("quiet outside a routine's turn")
	}
	if _, err := r.SetLimit(t.Context(), api.SetBotLimitOptions{SessionID: "atlas", DailyLimit: 0}); err == nil {
		t.Fatal("a daily limit of zero")
	}
}

func TestPersonEditsAndDeletesARoutine(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	rt := r.routine(t, "atlas", api.Routine{Every: 30})
	rt.Every, rt.Name = 0, "standup"
	rt.Clock = "09:00"
	saved, err := r.SaveRoutine(t.Context(), api.SaveRoutineOptions{Routine: rt})
	if err != nil || saved.ID != rt.ID || saved.Clock != "09:00" {
		t.Fatalf("edit = %+v %v", saved, err)
	}
	if _, err := r.DeleteRoutine(t.Context(), api.RoutineIDOptions{ID: rt.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DeleteRoutine(t.Context(), api.RoutineIDOptions{ID: rt.ID}); err == nil {
		t.Fatal("deleted a routine twice")
	}
}

func TestDeliveryFailureFailsTheRun(t *testing.T) {
	r := newRig(t, "atlas")
	r.bot(t, "atlas")
	eventually(t, "bot notice", func() bool { return len(r.f.sent("atlas")) == 1 })
	r.routine(t, "atlas", api.Routine{Every: 30})
	r.f.mu.Lock()
	r.f.failSend = true
	r.f.mu.Unlock()
	r.advance(30 * time.Minute)
	if runs := r.runs(t, "atlas"); len(runs) != 1 || runs[0].Outcome != api.RunFailed {
		t.Fatalf("runs = %+v, want a failure", runs)
	}
}

func TestChannelListReadAndDelete(t *testing.T) {
	r, c := channelRig(t, "")
	// Unreachable seats: ada's post wakes linus, and a wake would read it first.
	r.f.mu.Lock()
	r.f.failSend = true
	r.f.mu.Unlock()
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: "ada", Channel: "launch", Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	own, err := r.Own(t.Context(), api.FromOptions{From: "linus"})
	if err != nil || len(own) != 1 {
		t.Fatalf("own = %+v %v", own, err)
	}
	msgs, err := r.Read(t.Context(), api.ChannelReadOptions{From: "linus", Channel: "#launch"})
	if err != nil || len(msgs) != 1 {
		t.Fatalf("read = %+v %v", msgs, err)
	}
	if _, err := r.MarkRead(t.Context(), api.ChannelIDOptions{ID: c.ID}); err != nil {
		t.Fatal(err)
	}
	list, _ := r.ChannelList(t.Context(), api.None{})
	if len(list) != 1 || list[0].Unread != 0 {
		t.Fatalf("list = %+v", list)
	}
	if _, err := r.Own(t.Context(), api.FromOptions{}); err == nil {
		t.Fatal("channels without a session")
	}
	if _, err := r.DeleteChannel(t.Context(), api.ChannelIDOptions{ID: c.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Post(t.Context(), api.ChannelPostOptions{ID: c.ID, Text: "x"}); err == nil {
		t.Fatal("posted in a deleted channel")
	}
}

func TestRunCheckReadsTheExitStatus(t *testing.T) {
	ctx := context.Background()
	cases := map[string]int{"echo found": checkWake, "exit 1": checkQuiet, "exit 3": checkFailed}
	for command, want := range cases {
		if got := runCheck(ctx, t.TempDir(), command); got.verdict != want {
			t.Errorf("%q = %+v, want verdict %d", command, got, want)
		}
	}
}

// A role set from a channel seat is its member's: the bot is renamed, or the
// member becomes one, and the seat never turns into a bot of its own.
func TestOwnRoleFromAChannelSeatIsItsMembers(t *testing.T) {
	for _, isBot := range []bool{true, false} {
		t.Run(fmt.Sprintf("member is a bot: %t", isBot), func(t *testing.T) {
			r := seatedRig(t)
			if isBot {
				r.bot(t, "atlas")
			}
			if _, err := r.SetOwnRole(t.Context(), api.SetOwnRoleOptions{From: "atlas-seat", Role: "Scout"}); err != nil {
				t.Fatal(err)
			}
			bots, err := r.List(t.Context(), api.None{})
			if err != nil || len(bots) != 1 || bots[0].SessionID != "atlas" || bots[0].Role != "Scout" {
				t.Fatalf("bots = %+v %v, want atlas alone, as Scout", bots, err)
			}
		})
	}
}

// Dropping the role deletes the routines and closes every seat, the caller
// included, so a seat is refused and nothing of the bot's is touched.
func TestChannelSeatCannotDropItsBotsRole(t *testing.T) {
	r := seatedRig(t)
	r.bot(t, "atlas")
	r.routine(t, "atlas", api.Routine{Every: 30})
	for _, role := range []string{"", "  "} {
		if _, err := r.SetOwnRole(t.Context(), api.SetOwnRoleOptions{From: "atlas-seat", Role: role}); err == nil {
			t.Fatalf("a seat dropped its bot's role with %q", role)
		}
	}
	bots, err := r.List(t.Context(), api.None{})
	if err != nil || len(bots) != 1 || bots[0].Role != "Team lead" || len(bots[0].Routines) != 1 {
		t.Fatalf("bots after the refusal = %+v %v", bots, err)
	}
	if closed := r.sp.list(func(sp *seats) []string { return sp.closed }); len(closed) != 0 {
		t.Fatalf("closed %v after a refusal", closed)
	}
}

// seatedRig is atlas in #launch, talking there from atlas-seat.
func seatedRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, "atlas", "atlas-seat")
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "launch", Members: []string{"atlas"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.db.SetSeat(c.ID, "atlas", "atlas-seat"); err != nil {
		t.Fatal(err)
	}
	return r
}
