package bots

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/terminal"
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
// seats and routine sessions continue in the new profile on the conversation
// they had, and keep their channel slot and routine. A session that is no bot's
// chat moves alone.
func TestBotsSeatsAndRoutineSessionsContinueInItsChatsProfile(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c, seat, routineChat := botWithSeats(t, kind)

			r.ObserveEvent(api.SessionProfileEvent.Name, api.SessionProfile{ID: "plain", Profile: "work"})
			r.ObserveEvent(api.SessionProfileEvent.Name, api.SessionProfile{ID: "ada", Profile: "work"})
			want := []string{seat + ">work"}
			if routineChat != "" {
				want = append(want, routineChat+">work")
			}
			eventually(t, "every seat continued in work", func() bool {
				r.f.mu.Lock()
				defer r.f.mu.Unlock()
				return len(r.f.moved) == len(want) && !slices.ContainsFunc(want, func(m string) bool { return !slices.Contains(r.f.moved, m) })
			})
			if closed := r.sp.list(func(sp *seats) []string { return sp.closed }); len(closed) != 0 {
				t.Fatalf("closed %v, want every seat carried on", closed)
			}
			assertSeatsKept(t, r, c, seat, routineChat)
		})
	}
}

// A seat whose conversation cannot move (an opencode one) stays where it is,
// with its conversation, rather than being born again; one already in the
// profile is not moved.
func TestBotsSeatThatCannotMoveIsKept(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c, seat, routineChat := botWithSeats(t, kind)
			r.refuseMove(seat, os.ErrPermission)
			if routineChat != "" {
				if err := r.db.SetSessionProfile(routineChat, "work"); err != nil {
					t.Fatal(err)
				}
			}

			r.followProfile("ada", "work")
			if moved := r.moved(); len(moved) != 0 {
				t.Fatalf("moved %v, want neither the refused seat nor the one already in work", moved)
			}
			if closed := r.sp.list(func(sp *seats) []string { return sp.closed }); len(closed) != 0 {
				t.Fatalf("closed %v, want a seat that cannot move kept", closed)
			}
			assertSeatsKept(t, r, c, seat, routineChat)
		})
	}
}

// A seat with no conversation yet has nothing to lose: it closes, and its
// channel forgets it, so its next wake is born in the bot's new profile.
func TestBotsSeatWithNoConversationIsBornAgain(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c, seat, routineChat := botWithSeats(t, kind)
			r.refuseMove(seat, terminal.ErrNoConversation)
			r.refuseMove(routineChat, terminal.ErrNoConversation)

			r.followProfile("ada", "work")
			closed := r.sp.list(func(sp *seats) []string { return sp.closed })
			if !slices.Contains(closed, seat) || routineChat != "" && !slices.Contains(closed, routineChat) {
				t.Fatalf("closed %v, want the seat %q and the routine's session %q", closed, seat, routineChat)
			}
			if got, _ := r.channel(c.ID); got.Members[0].Seat != "" {
				t.Fatalf("channel member = %+v, want the seat forgotten", got.Members[0])
			}
			if routines, _ := r.db.Routines(); routineChat != "" && routines[0].Seat != "" {
				t.Fatalf("routines = %+v, want the routine's session forgotten", routines)
			}
		})
	}
}

// A seat mid-turn when its bot moves is kept for that turn, and follows the bot
// once the turn ends.
func TestBotsSeatMidTurnFollowsWhenItsTurnEnds(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c, seat, routineChat := botWithSeats(t, kind)
			r.refuseMove(seat, terminal.ErrMidTurn)

			r.followProfile("ada", "work")
			if moved := r.moved(); slices.Contains(moved, seat+">work") {
				t.Fatalf("moved %v mid-turn", moved)
			}
			if closed := r.sp.list(func(sp *seats) []string { return sp.closed }); len(closed) != 0 {
				t.Fatalf("closed %v, want the seat mid-turn kept", closed)
			}
			r.refuseMove(seat, nil)
			r.Observe(seat, stateDone)
			eventually(t, "the seat moved once its turn ended", func() bool {
				return slices.Contains(r.moved(), seat+">work")
			})
			assertSeatsKept(t, r, c, seat, routineChat)
		})
	}
}

func (r *rig) refuseMove(id string, err error) {
	r.f.mu.Lock()
	defer r.f.mu.Unlock()
	r.f.failMove[id] = err
}

func (r *rig) moved() []string {
	r.f.mu.Lock()
	defer r.f.mu.Unlock()
	return append([]string(nil), r.f.moved...)
}

// botWithSeats is a channel rig of kind where the bot ada holds a channel seat and
// a routine session, beside plain, a session that is no bot.
func botWithSeats(t *testing.T, kind string) (r *rig, c api.Channel, seat, routineChat string) {
	t.Helper()
	r = newChannelRigOf(t, kind, "ada", "linus", "grace")
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "#launch", First: "ada", Members: []string{"ada", "linus", "grace"}})
	if err != nil {
		t.Fatal(err)
	}
	r.addSession(t, "p1", "plain", "plain", kind)
	r.post(t, c, "the login test fails on Safari")
	seat = r.wokeWith(t, c, "ada", "Safari")
	rt := api.Routine{Every: 30}
	if providers.TakesModel(kind) {
		rt.Model = "small"
	}
	if providers.TakesEffort(kind) {
		rt.Effort = "low"
	}
	if rt.Model == "" && rt.Effort == "" {
		return r, c, seat, ""
	}
	r.routine(t, "ada", rt)
	r.advance(30 * time.Minute)
	routines, _ := r.db.Routines()
	if len(routines) != 1 || routines[0].Seat == "" {
		t.Fatalf("routines = %+v, want one with a session of its own", routines)
	}
	return r, c, seat, routines[0].Seat
}

func assertSeatsKept(t *testing.T, r *rig, c api.Channel, seat, routineChat string) {
	t.Helper()
	if routines, _ := r.db.Routines(); routineChat != "" && (len(routines) != 1 || routines[0].Seat != routineChat) {
		t.Fatalf("routines = %+v, want the routine's session %q kept", routines, routineChat)
	}
	if got, _ := r.channel(c.ID); got.Members[0].Seat != seat {
		t.Fatalf("channel member = %+v, want the seat %q kept", got.Members[0], seat)
	}
}
