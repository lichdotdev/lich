package bots

import (
	"errors"
	"slices"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// drawAsChat has sessions drawn as chats, as a bot's and its seats are.
func (r *rig) drawAsChat(t *testing.T, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if err := r.db.SetSessionView(id, api.ViewChat); err != nil {
			t.Fatal(err)
		}
	}
}

func (r *rig) retuned() []string {
	return r.sp.list(func(sp *seats) []string { return sp.retuned })
}

// assertStayed fails when the bot ada is not still the session it was, with
// its seats, and nothing opened, closed or said to it.
func assertStayed(t *testing.T, r *rig, c api.Channel, seat, routineChat string, opened, said int) {
	t.Helper()
	if n := len(r.sp.on); n != opened {
		t.Errorf("opened %+v, want no new session", r.sp.on[opened:])
	}
	if closed := r.sp.list(func(sp *seats) []string { return sp.closed }); len(closed) != 0 {
		t.Errorf("closed %v, want nothing closed", closed)
	}
	bot, ok, err := r.db.Bot("ada")
	if err != nil || !ok || bot.Former != "" || bot.Role != "Team lead" {
		t.Errorf("bot = %+v, %v, %v; want ada still the bot, with no Former", bot, ok, err)
	}
	if got := r.db.SessionLabel("ada"); got != "ada" {
		t.Errorf("label = %q, want ada", got)
	}
	if sent := r.f.sent("ada"); len(sent) != said {
		t.Errorf("ada was told %q again", sent[said:])
	}
	assertSeatsKept(t, r, c, seat, routineChat)
}

// Another model or effort on the agent and login a bot runs on changes in its
// own conversation, and its channel seats' with it: a running one in its chat,
// a parked one where its next start reads it. A routine's session keeps the
// model and effort of its own. Crush takes neither, so it is refused, and opens
// no session either.
func TestSetRuntimeOnTheSameAgentStaysInTheSession(t *testing.T) {
	for _, kind := range providerKinds() {
		for _, parked := range []bool{false, true} {
			t.Run(kind+map[bool]string{false: "", true: " parked seat"}[parked], func(t *testing.T) {
				r, c, seat, routineChat := botWithSeats(t, kind)
				if providers.TakesModel(kind) {
					r.drawAsChat(t, "ada", seat)
				}
				r.f.set(&r.f.down, seat, parked)
				opened, said := len(r.sp.on), len(r.f.sent("ada"))

				_, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: "ada", Kind: kind, Model: "fable", Effort: "high"})
				if refused := err != nil; refused == providers.TakesModel(kind) {
					t.Fatalf("SetRuntime = %v", err)
				}
				assertStayed(t, r, c, seat, routineChat, opened, said)
				if !providers.TakesModel(kind) {
					return
				}
				for _, id := range []string{"ada", seat} {
					if m, e := r.db.SessionModel(id), r.db.SessionEffort(id); m != "fable" || e != "high" {
						t.Errorf("%s recorded on %s/%s, want fable/high", id, m, e)
					}
				}
				want := []string{"ada>fable/high"}
				if !parked {
					want = append(want, seat+">fable/high")
				}
				eventually(t, "the running chats changed", func() bool { return len(r.retuned()) == len(want) })
				if got := r.retuned(); !slices.Equal(got, want) {
					t.Errorf("changed %v, want %v", got, want)
				}
				if routineChat != "" && r.db.SessionModel(routineChat) != "small" {
					t.Errorf("the routine's session moved to %q, want its own model kept", r.db.SessionModel(routineChat))
				}
			})
		}
	}
}

// What the agent refuses is the person's to read, and no new session makes up
// for it: the bot and its seats stay as they were.
func TestSetRuntimeReturnsTheAgentsRefusal(t *testing.T) {
	for _, kind := range providerKinds() {
		if !providers.TakesModel(kind) {
			continue
		}
		t.Run(kind, func(t *testing.T) {
			r, c, seat, routineChat := botWithSeats(t, kind)
			r.drawAsChat(t, "ada", seat)
			opened, said := len(r.sp.on), len(r.f.sent("ada"))
			refusal := errors.New("the agent is working")
			r.sp.refuseRetune("ada", refusal)
			if _, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: "ada", Model: "fable"}); !errors.Is(err, refusal) {
				t.Fatalf("SetRuntime = %v, want the agent's refusal", err)
			}
			assertStayed(t, r, c, seat, routineChat, opened, said)
			if m := r.db.SessionModel(seat); m != "" {
				t.Errorf("the seat moved to %q without its bot", m)
			}
		})
	}
}

// A terminal takes no model from lich, running or not, so a bot in one is
// refused rather than recorded on a model it does not run.
func TestSetRuntimeRefusesABotInItsTerminal(t *testing.T) {
	for _, kind := range providerKinds() {
		for _, down := range []bool{false, true} {
			t.Run(kind+map[bool]string{false: " running", true: " stopped"}[down], func(t *testing.T) {
				r, c, seat, routineChat := botWithSeats(t, kind)
				r.f.set(&r.f.down, "ada", down)
				opened, said := len(r.sp.on), len(r.f.sent("ada"))
				if _, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: "ada", Model: "fable"}); err == nil {
					t.Fatal("a bot in its terminal was changed")
				}
				assertStayed(t, r, c, seat, routineChat, opened, said)
				if m := r.db.SessionModel("ada"); m != "" || len(r.retuned()) != 0 {
					t.Errorf("recorded on %q and changed %v, want neither", m, r.retuned())
				}
			})
		}
	}
}

// A seat whose agent cannot change mid-turn (Kiro CLI) changes once that turn
// ends.
func TestASeatBusyOnItsTurnChangesAfterIt(t *testing.T) {
	r, _, seat, _ := botWithSeats(t, providers.Kiro)
	r.drawAsChat(t, "ada", seat)
	r.sp.refuseRetune(seat, errors.New("the agent is working"))
	if _, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: "ada", Model: "fable"}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the seat waits for its turn to end", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.retuneAfterTurn[seat]
	})
	r.sp.refuseRetune(seat, nil)
	r.turn(seat, "done", stateDone)
	eventually(t, "the seat changed", func() bool { return slices.Contains(r.retuned(), seat+">fable/") })
}

// A bot in another session is announced as moved, whether it moved to another
// agent or was resumed under a fresh id, so the window's loaded threads follow
// it; a change in place moves nothing.
func TestABotInAnotherSessionIsAnnounced(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c, _, _ := botWithSeats(t, kind)
			if _, err := r.db.AddMessage(api.ChannelMessage{ChannelID: c.ID, Author: "ada", AuthorLabel: "ada", Kind: api.MessagePost, Text: "on it"}); err != nil {
				t.Fatal(err)
			}
			r.drawAsChat(t, "ada")
			if _, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: "ada", Model: "fable"}); err != nil && providers.TakesModel(kind) {
				t.Fatal(err)
			}
			if moved := r.botsMoved(); len(moved) != 0 {
				t.Fatalf("moved %v on a change in place", moved)
			}
			other := providers.Claude
			if kind == other {
				other = providers.Codex
			}
			if _, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: "ada", Kind: other}); err != nil {
				t.Fatal(err)
			}
			now := onlyBotNamed(t, r, "ada")
			if _, err := r.db.CloseSession(t.Context(), api.ParkSessionOptions{ProjectID: "p1", SessionID: now}); err != nil {
				t.Fatal(err)
			}
			if _, err := r.db.ReopenSession(t.Context(), api.ReopenSessionOptions{SessionID: now, NewSessionID: "back"}); err != nil {
				t.Fatal(err)
			}
			want := []api.BotMoved{{From: "ada", To: now}, {From: now, To: "back"}}
			if got := r.botsMoved(); !slices.Equal(got, want) {
				t.Errorf("moved %v, want %v", got, want)
			}
			messages, err := r.db.Messages(c.ID, 0, 50)
			if err != nil || !slices.ContainsFunc(messages, func(m api.ChannelMessage) bool { return m.Text == "on it" && m.Author == "back" }) {
				t.Errorf("messages = %+v, %v; want ada's under the session it is in", messages, err)
			}
		})
	}
}

func (r *rig) botsMoved() []api.BotMoved {
	r.f.mu.Lock()
	defer r.f.mu.Unlock()
	return slices.Clone(r.f.botsMoved)
}

// onlyBotNamed is the session the bot labelled label runs in.
func onlyBotNamed(t *testing.T, r *rig, label string) string {
	t.Helper()
	bots, err := r.db.Bots()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bots {
		if b.Label == label {
			return b.SessionID
		}
	}
	t.Fatalf("no bot named %q", label)
	return ""
}
