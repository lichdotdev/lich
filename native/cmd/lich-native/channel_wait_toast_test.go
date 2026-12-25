package main

import (
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// No toast says a channel's member waits while that channel's wait row is on
// screen, nothing covers it and the window has the focus; one already up goes
// when the channel comes into view. Every provider's member waits the same way.
func TestTheChannelsWaitRowTakesTheNeedsInputToast(t *testing.T) {
	for _, kind := range []string{"claude", "codex", "opencode", "omp", "crush", "cursor", "kiro", "antigravity"} {
		for _, tc := range []struct {
			name             string
			channel, focused bool
			covered          bool
			up               bool
		}{
			{"row on screen", true, true, false, false},
			{"window away", true, false, false, true},
			{"under a dialog", true, true, true, true},
			{"channel out of view", false, true, false, true},
		} {
			u, r, _ := channelFrames(t)
			u.model.projects = []backend.Project{{ID: "p", Path: "/wt", Sessions: []backend.Session{
				{ID: "s1", Kind: kind, Label: "Atlas"}, {ID: "seat", Kind: kind, Label: "Atlas in #launch"},
			}}}
			u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{{SessionID: "s1", Label: "Atlas", Seat: "seat"}}}})
			u.model.focused = tc.focused
			u.theme = r.theme
			r.theme.Overlays = &ui.OverlayCount{}
			if tc.covered {
				draw := r.draw
				var cover ui.DialogState
				r.draw = func(gtx C, th *ui.Theme) {
					th.Overlays.Frame()
					th.Dialog(&cover, true, "Cover", "").Layout(gtx)
					draw(gtx, th)
				}
			}
			if !tc.channel {
				r.draw = func(C, *ui.Theme) {}
			}
			r.frames(2)
			var id string
			attention := attentionToast{show: func(t ui.Toast) { id = u.toaster.Show(t) }}
			u.model.notify = attention.report
			if err := u.model.applyStatus(t.Context(), statusEv(t, statusEvent{ID: "seat", State: statusWaiting})); err != nil {
				t.Fatal(err)
			}
			if !u.toaster.Live(id) {
				t.Fatalf("%s %s: no toast to begin with", kind, tc.name)
			}
			r.frames(3)
			if got := u.toaster.Live(id); got != tc.up {
				t.Errorf("%s %s: toast up = %v, want %v", kind, tc.name, got, tc.up)
			}
		}
	}
}
