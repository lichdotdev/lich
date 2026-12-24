package bots

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

// The Bots list orders by when each bot last changed state, so a report sends
// the bots again, a repeat of it being no news.
func TestAReportedStateSendsTheBotsAgain(t *testing.T) {
	r := newChannelRig(t, "ada")
	sent := func() int {
		r.f.mu.Lock()
		defer r.f.mu.Unlock()
		n := 0
		for _, name := range r.f.events {
			if name == api.BotsEvent.Name {
				n++
			}
		}
		return n
	}
	before := sent()
	r.Observe("ada", stateBusy)
	if got := sent(); got != before+1 {
		t.Fatalf("a new state sent the bots %d times, want once", got-before)
	}
	r.Observe("ada", stateBusy)
	if got := sent(); got != before+1 {
		t.Errorf("the same state again sent the bots %d more times", got-before-1)
	}
}

func TestEditingAChannelSavesItsTopic(t *testing.T) {
	r := newChannelRig(t, "ada")
	c, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "team", First: "ada", Members: []string{"ada"}})
	if err != nil {
		t.Fatal(err)
	}
	topic := "Friday launch"
	edited, err := r.EditChannel(t.Context(), api.EditChannelOptions{ID: c.ID, Topic: &topic})
	if err != nil {
		t.Fatal(err)
	}
	if edited.Topic != topic {
		t.Errorf("topic = %q, want %q", edited.Topic, topic)
	}
}
