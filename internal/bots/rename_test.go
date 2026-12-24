package bots

import (
	"slices"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// A bot's seats are named after it at birth, "<bot> #<channel>" and
// "<bot> · <routine>": renaming the bot renames them, and the channels are
// announced again so the channel's rail shows the new name.
func TestRenamingABotRenamesItsSeats(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newChannelRigOf(t, kind, "ada", "linus")
			r.db.SetSessionRenamed(r.Renamed)
			c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "#launch", First: "ada", Members: []string{"ada", "linus"}})
			if err != nil {
				t.Fatal(err)
			}
			r.post(t, c, "hello")
			seat := r.wokeWith(t, c, "ada", "hello")
			routineSeat := ""
			if providers.TakesModel(kind) {
				r.routine(t, "ada", api.Routine{Name: "triage", Every: 30, Model: "small"})
				r.advance(30 * time.Minute)
				eventually(t, "routine session opened", func() bool {
					routines, _ := r.db.Routines()
					routineSeat = routines[0].Seat
					return routineSeat != ""
				})
			}
			r.f.mu.Lock()
			before := len(r.f.events)
			r.f.mu.Unlock()
			if _, err := r.db.RenameSession(t.Context(), api.LabelSessionOptions{SessionID: "ada", Label: "Edvaldo"}); err != nil {
				t.Fatal(err)
			}
			if got := r.db.SessionLabel(seat); got != "Edvaldo #launch" {
				t.Errorf("channel seat label %q, want %q", got, "Edvaldo #launch")
			}
			if routineSeat != "" {
				if got := r.db.SessionLabel(routineSeat); got != "Edvaldo · triage" {
					t.Errorf("routine session label %q, want %q", got, "Edvaldo · triage")
				}
			}
			r.f.mu.Lock()
			announced := slices.Contains(r.f.events[before:], api.ChannelsEvent.Name)
			r.f.mu.Unlock()
			if !announced {
				t.Error("channels not announced after the rename")
			}
			if got := r.db.SessionLabel("linus"); got != "linus" {
				t.Errorf("another member was renamed to %q", got)
			}
		})
	}
}

// Moving a bot names the chat it leaves after its provider; the seats that
// chat opened close first, so none is parked under that name.
func TestMovingABotLeavesNoSeatUnderTheProviderName(t *testing.T) {
	for _, kind := range providerKinds() {
		if kind == "claude" {
			continue
		}
		t.Run(kind, func(t *testing.T) {
			r := newChannelRig(t, "ada", "linus")
			r.db.SetSessionRenamed(r.Renamed)
			c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "#launch", First: "ada", Members: []string{"ada", "linus"}})
			if err != nil {
				t.Fatal(err)
			}
			r.post(t, c, "hello")
			seat := r.wokeWith(t, c, "ada", "hello")
			r.routine(t, "ada", api.Routine{Name: "triage", Every: 30, Model: "small"})
			r.advance(30 * time.Minute)
			routineSeat := ""
			eventually(t, "routine session opened", func() bool {
				routines, _ := r.db.Routines()
				routineSeat = routines[0].Seat
				return routineSeat != ""
			})
			if _, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: "ada", Kind: kind}); err != nil {
				t.Fatal(err)
			}
			if got := r.db.SessionLabel(seat); got != "ada #launch" {
				t.Errorf("channel seat parked as %q, want %q", got, "ada #launch")
			}
			if got := r.db.SessionLabel(routineSeat); got != "ada · triage" {
				t.Errorf("routine session parked as %q, want %q", got, "ada · triage")
			}
		})
	}
}

// Renaming a bot announces the bots again, so Add member lists its new name.
func TestRenamingABotAnnouncesBots(t *testing.T) {
	r := newRig(t, "ada", "plain")
	r.bot(t, "ada")
	r.db.SetSessionRenamed(r.Renamed)
	count := func() (n int) {
		r.f.mu.Lock()
		defer r.f.mu.Unlock()
		for _, e := range r.f.events {
			if e == api.BotsEvent.Name {
				n++
			}
		}
		return n
	}
	before := count()
	if _, err := r.db.RenameSession(t.Context(), api.LabelSessionOptions{SessionID: "ada", Label: "Edvaldo"}); err != nil {
		t.Fatal(err)
	}
	if count() == before {
		t.Fatal("renaming a bot announced no bots")
	}
	before = count()
	if _, err := r.db.RenameSession(t.Context(), api.LabelSessionOptions{SessionID: "plain", Label: "Other"}); err != nil {
		t.Fatal(err)
	}
	if count() != before {
		t.Fatal("renaming a session that is no bot announced bots")
	}
}
