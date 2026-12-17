package bots

import (
	"slices"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// A bot is moved to a login of its own: its new session is born in it, on any
// provider, and the same agent in the login it already has is no move.
func TestSetRuntimeBornInTheProfileItNames(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newRigOf(t, kind, "atlas")
			r.bot(t, "atlas")
			if _, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: "atlas", Kind: kind, Profile: "work"}); err != nil {
				t.Fatal(err)
			}
			if len(r.sp.on) != 1 || r.sp.on[0].Profile != "work" {
				t.Fatalf("opened %+v, want one session in profile work", r.sp.on)
			}
			moved := "atlas-on-1"
			if got, _ := r.db.SessionProfile(moved); got != "work" {
				t.Fatalf("new session in profile %q, want work", got)
			}
			if _, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: moved, Kind: kind, Profile: "work"}); err != nil {
				t.Fatal(err)
			}
			if len(r.sp.on) != 1 {
				t.Fatalf("the same agent in the same profile opened %d sessions, want none", len(r.sp.on)-1)
			}
		})
	}
}

// A bot's chat changing profile takes what the bot opened with it: its channel
// seats and routine sessions close and are born again, in the new profile, on
// their next wake. A session that is no bot's chat moves alone.
func TestBotsSeatsAndRoutineSessionsFollowItsChatsProfile(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.addSession(t, "p1", "plain", "plain", "claude")
	r.post(t, c, "the login test fails on Safari")
	seat := r.wokeWith(t, c, "ada", "Safari")
	r.routine(t, "ada", api.Routine{Every: 30, Model: "opus"})
	r.advance(30 * time.Minute)
	routines, _ := r.db.Routines()
	routineChat := routines[0].Seat

	r.ObserveEvent(api.SessionProfileEvent.Name, api.SessionProfile{ID: "plain", Profile: "work"})
	if closed := r.sp.list(func(sp *seats) []string { return sp.closed }); len(closed) != 0 {
		t.Fatalf("closed %v when a session that is no bot's moved", closed)
	}

	r.ObserveEvent(api.SessionProfileEvent.Name, api.SessionProfile{ID: "ada", Profile: "work"})
	closed := r.sp.list(func(sp *seats) []string { return sp.closed })
	if !slices.Contains(closed, seat) || !slices.Contains(closed, routineChat) {
		t.Fatalf("closed %v, want the channel seat %q and the routine's session %q", closed, seat, routineChat)
	}
	routines, _ = r.db.Routines()
	if len(routines) != 1 || routines[0].Seat != "" {
		t.Fatalf("routines = %+v, want the routine's session forgotten", routines)
	}
	if got, _ := r.channel(c.ID); got.Members[0].Seat != "" {
		t.Fatalf("channel member = %+v, want the seat forgotten", got.Members[0])
	}
}
