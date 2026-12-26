package main

import (
	"fmt"
	"image"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// crowdedModel is 15 sessions, some under others, 8 bots with 2 workers each
// and 4 channels of 3 bots with a seat each: a session in the middle waits and
// some work.
func crowdedModel(t testing.TB, active string) *model {
	var stored []backend.Session
	for i := range 15 {
		s := backend.Session{ID: fmt.Sprintf("s%d", i), Label: fmt.Sprintf("Session %d", i), Kind: claudeKind}
		if i%3 == 2 {
			s.OriginSessionID = fmt.Sprintf("s%d", i-1)
		}
		stored = append(stored, s)
	}
	var bots []api.Bot
	channels := make([]api.Channel, 4)
	for c := range channels {
		channels[c] = api.Channel{ID: fmt.Sprintf("c%d", c), ProjectID: "p", Name: fmt.Sprintf("channel %d", c), LastAt: int64(c)}
	}
	for i := range 8 {
		id := fmt.Sprintf("b%d", i)
		stored = append(stored, backend.Session{ID: id, Label: id, Kind: claudeKind})
		for w := range 2 {
			stored = append(stored, backend.Session{ID: fmt.Sprintf("%sw%d", id, w), Label: "worker", Kind: codexKind, OriginSessionID: id})
		}
		bots = append(bots, api.Bot{SessionID: id, Label: id, Role: "r", ProjectID: "p", Look: "rei", LastAt: int64(i)})
	}
	for i := range 12 {
		seat := fmt.Sprintf("seat%d", i)
		stored = append(stored, backend.Session{ID: seat, Label: seat, Kind: claudeKind})
		c := &channels[i%4]
		c.Members = append(c.Members, api.ChannelMember{SessionID: fmt.Sprintf("b%d", (i+i/4)%8), Label: "m", Seat: seat})
	}
	m, _ := sidebarModel(t, stored)
	m.bots.set("", bots)
	m.channels.set("", channels)
	m.profiles.list = []backend.Profile{{Slug: personalProfile, Name: "Personal", LoggedIn: true}, {Slug: "work", Name: "Work", LoggedIn: true}, {Slug: "spare", Name: "Spare", LoggedIn: true}}
	m.active = active
	reportStatus(m, "s7", statusWaiting)
	for _, id := range []string{"s1", "s4", "b2", "b3w0", "seat1"} {
		reportStatus(m, id, statusBusy)
	}
	return m
}

// BenchmarkSidebarFrame is what every frame asks of the model for the sidebar,
// the shortcuts and the rail, and the sidebar's own drawing.
func BenchmarkSidebarFrame(b *testing.B) {
	for name, active := range map[string]string{"sessions": "s0", "bots": "b0"} {
		b.Run(name, func(b *testing.B) {
			m := crowdedModel(b, active)
			u := &window{model: m, sidebar: newSidebar(new(ui.Root)), settings: new(settingsScreen), terms: new(terminals), pulls: new(pullsScreen), extension: new(extensionScreen), usageView: new(usageScreen), palette: new(commandPalette)}
			r := newFrameRig(image.Pt(500, 900), func(gtx C, th *ui.Theme) {
				u.pollHotkeys(gtx)
				u.root.Layout(gtx, func(gtx C) D {
					_, _ = u.sidebar.layout(gtx, th, m, active)
					return D{Size: gtx.Constraints.Max}
				})
				m.botsListShown()
				m.listMarks(nil)
			})
			framesOf(b, u, r, func(*window, *frameRig, int) {})
		})
	}
}
