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
// announced again so the Members panel shows the new name.
func TestRenamingABotRenamesItsSeats(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r := newRigOf(t, kind, "ada", "linus")
			r.db.SetSessionRenamed(r.Renamed)
			r.bot(t, "ada")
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
