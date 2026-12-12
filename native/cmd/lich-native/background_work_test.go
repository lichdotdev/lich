package main

import (
	"image"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// What a session does now comes first in the corner, then the turn it lost,
// then the work it left running, then the pin.
func TestTheCornerSlotsOrder(t *testing.T) {
	drawn := func(sv sessionView) string {
		s := newSidebar(&ui.Root{})
		r := newFrameRig(image.Pt(32, 32), func(gtx C, th *ui.Theme) { s.cardSlot(gtx, th, &sv, nil, false) })
		out, _ := r.frame()
		return out
	}
	order := []struct {
		name string
		set  func(*sessionView)
	}{
		{"working", func(sv *sessionView) { sv.status = statusBusy }},
		{"waiting on you", func(sv *sessionView) { sv.status = statusWaiting }},
		{"unread", func(sv *sessionView) { sv.status, sv.unread = statusDone, true }},
		{"cut", func(sv *sessionView) { sv.Cut = true }},
		{"background work", func(sv *sessionView) { sv.background = true }},
		{"pinned", func(sv *sessionView) { sv.Pinned = true }},
		{"nothing", func(*sessionView) {}},
	}
	seen := map[string]string{}
	for i, state := range order {
		alone := sessionView{ID: "a"}
		state.set(&alone)
		want := drawn(alone)
		if other, taken := seen[want]; taken {
			t.Errorf("%s draws as %s does", state.name, other)
		}
		seen[want] = state.name
		for _, lower := range order[i+1:] {
			both := sessionView{ID: "a"}
			lower.set(&both)
			state.set(&both)
			if drawn(both) != want {
				t.Errorf("%s draws over %s", lower.name, state.name)
			}
		}
	}
}

func TestBackgroundWorkFollowsItsEventsAndAFreshRead(t *testing.T) {
	b := newGateBackend(t)
	b.state[0].Sessions = []backend.Session{{ID: "a"}, {ID: "b"}}
	b.setAnswer("chat.BackgroundWork", []api.SessionBackground{{ID: "b", Running: true}})
	u := windowOn(t.Context(), b)
	on := func(id string) bool {
		sv, _ := u.model.sessionViewOf(id)
		return sv.background
	}
	u.model.backgroundEvent(api.SessionBackground{ID: "a", Running: true})
	if !on("a") || on("b") {
		t.Errorf("a = %v b = %v, want a's work alone", on("a"), on("b"))
	}
	if err := u.model.loadBackgroundWork(t.Context(), u.client); err != nil {
		t.Fatal(err)
	}
	if on("a") || !on("b") {
		t.Errorf("a = %v b = %v, want what the backend answered", on("a"), on("b"))
	}
	u.model.backgroundEvent(api.SessionBackground{ID: "b"})
	if on("b") {
		t.Error("work that stopped is still marked")
	}
}
