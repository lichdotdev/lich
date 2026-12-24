package bots

import (
	"errors"
	"slices"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/store"
)

// seatingStore seats ada in #launch as a channel save starts, as a wake
// landing between reading the channel and writing it would.
type seatingStore struct{ Store }

func (s seatingStore) SaveChannel(o api.SaveChannelOptions) (store.MemberChange, error) {
	if err := s.SetSeat(o.ID, "ada", "late-seat"); err != nil {
		return store.MemberChange{}, err
	}
	return s.Store.SaveChannel(o)
}

func TestASeatTakenWhileItsMemberIsSavedOutIsClosed(t *testing.T) {
	r, c := channelRig(t, "linus")
	r.store = seatingStore{r.db}
	if _, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ID: c.ID, ProjectID: "p1", Name: "launch", Members: []string{"linus", "grace"}}); err != nil {
		t.Fatal(err)
	}
	if closed := r.sp.list(func(sp *seats) []string { return sp.closed }); !slices.Contains(closed, "late-seat") {
		t.Fatalf("closed %v, want ada's seat taken during the save", closed)
	}
}

// unroledStore fails to take a bot's role away.
type unroledStore struct{ Store }

func (unroledStore) SetBotRole(string, string, int) (bool, error) {
	return false, errors.New("disk full")
}

func TestASeatIsClosedWhenItsMemberLeftButKeptItsRole(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "@ada hi")
	ada := r.seat(t, c, "ada")
	r.store = unroledStore{r.db}
	before := r.f.emitted(api.ChannelsEvent.Name)
	if _, err := r.SetRole(t.Context(), api.SetBotRoleOptions{SessionID: "ada"}); err == nil {
		t.Fatal("the role came off a store that failed")
	}
	if closed := r.sp.list(func(sp *seats) []string { return sp.closed }); !slices.Contains(closed, ada) {
		t.Fatalf("closed %v, want the seat of ada, out of #launch", closed)
	}
	if r.f.emitted(api.ChannelsEvent.Name) == before {
		t.Fatal("no window was told ada left #launch")
	}
}

func TestAWindowHearsAnUnwokenMemberLeftButKeptItsRole(t *testing.T) {
	r, _ := channelRig(t, "ada")
	r.store = unroledStore{r.db}
	before := r.f.emitted(api.ChannelsEvent.Name)
	if _, err := r.SetRole(t.Context(), api.SetBotRoleOptions{SessionID: "ada"}); err == nil {
		t.Fatal("the role came off a store that failed")
	}
	if r.f.emitted(api.ChannelsEvent.Name) == before {
		t.Fatal("no window was told ada, never woken, left #launch")
	}
}
