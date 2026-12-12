//go:build !windows

package chat

import (
	"slices"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// backgrounds is every change told of session s1's background work, in order.
func (r *rig) backgrounds() []bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	var got []bool
	for _, e := range r.events {
		if b, ok := e.data.(api.SessionBackground); ok {
			got = append(got, b.Running)
		}
	}
	return got
}

// Work left in the background is told when it starts and when it stops, by
// the person with no turn after it, or with the process it ran in: a mark on
// the card that nothing takes down would be worse than none.
func TestBackgroundWorkIsToldUntilItStops(t *testing.T) {
	for name, stop := range map[string]func(*rig){
		"the person stops it": func(r *rig) {
			if _, err := r.svc.StopShell(r.t.Context(), api.ChatShellOptions{ID: "s1", Shell: "bdev"}); err != nil {
				r.t.Fatalf("StopShell: %v", err)
			}
		},
		"the person opens a new conversation": func(r *rig) {
			if _, err := r.svc.New(r.t.Context(), api.SessionIDOptions{ID: "s1"}); err != nil {
				r.t.Fatalf("New: %v", err)
			}
		},
		"the chat's process ends": func(r *rig) { r.svc.Shutdown() },
	} {
		t.Run(name, func(t *testing.T) {
			r := newChat(t, providers.Claude)
			r.prompt("background")
			r.turnEnd(0)
			if got := r.working(); !slices.Equal(got, []string{"s1"}) {
				t.Fatalf("working in the background = %v, want s1", got)
			}
			r.shells("the server", func(s []api.ChatShell) bool { return len(s) == 1 })
			stop(r)
			r.eventually("the end of the work", func() bool { return slices.Equal(r.backgrounds(), []bool{true, false}) })
			if got := r.working(); len(got) != 0 {
				t.Errorf("still working in the background: %v", got)
			}
		})
	}
}

func (r *rig) working() []string {
	r.t.Helper()
	list, err := r.svc.WorkingInBackground(r.t.Context(), api.None{})
	if err != nil {
		r.t.Fatal(err)
	}
	var ids []string
	for _, b := range list {
		ids = append(ids, b.ID)
	}
	return ids
}

// The other providers never say when such work stops, so none is told.
func TestOnlyClaudeCodeTellsBackgroundWork(t *testing.T) {
	for _, kind := range Kinds {
		if kind == providers.Claude {
			continue
		}
		t.Run(kind, func(t *testing.T) {
			r := newChat(t, kind)
			r.prompt("hi")
			r.turnEnd(0)
			if got := r.backgrounds(); len(got) != 0 {
				t.Errorf("told %v", got)
			}
		})
	}
}
