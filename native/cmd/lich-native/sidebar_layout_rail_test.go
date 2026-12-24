package main

import (
	"image"
	"slices"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// With a layout on screen, a rail button leaves it for its list, whichever
// pane is focused, and puts on the stage something no layout holds.
func TestARailButtonLeavesALayoutForItsList(t *testing.T) {
	for name, c := range map[string]struct {
		panes   [2]string
		visited string
		channel bool
		bots    bool
		stage   string
	}{
		"Sessions, on a session pane":          {panes: [2]string{"s1", "s2"}, stage: "s3"},
		"Sessions, the last one off it":        {panes: [2]string{"s1", "s2"}, visited: "s4", stage: "s4"},
		"Bots, from a layout of sessions":      {panes: [2]string{"s1", "s2"}, bots: true, stage: "bot"},
		"Bots, on a bot pane":                  {panes: [2]string{"bot", "s1"}, bots: true, stage: "bot2"},
		"Sessions, on a bot pane":              {panes: [2]string{"bot", "s1"}, stage: "s2"},
		"Sessions, on the mixed session pane":  {panes: [2]string{"s1", "bot"}, stage: "s2"},
		"Sessions, from a layout of bots":      {panes: [2]string{"bot", "bot2"}, stage: "s1"},
		"Bots, all of them in the layout":      {panes: [2]string{"bot", "bot2"}, bots: true},
		"Bots, all in the layout, one channel": {panes: [2]string{"bot", "bot2"}, bots: true, channel: true, stage: "c"},
	} {
		t.Run(name, func(t *testing.T) {
			u, _, _ := bodyRig(t)
			u.caption.Store(&captionLayout{})
			m := u.model
			m.focused, m.client = true, u.client
			m.projects[0].Sessions = append(m.projects[0].Sessions, backend.Session{ID: "s2", Label: "s2"},
				backend.Session{ID: "s3", Label: "s3"}, backend.Session{ID: "s4", Label: "s4"},
				backend.Session{ID: "bot", Label: "bot"}, backend.Session{ID: "bot2", Label: "bot2"})
			m.bots.set("", []api.Bot{{SessionID: "bot", Label: "bot", Role: "r", ProjectID: "p"}, {SessionID: "bot2", Label: "bot2", Role: "r", ProjectID: "p"}})
			if c.channel {
				m.channels.set("", []api.Channel{{ID: "c", ProjectID: "p", Name: "launch"}})
			}
			if c.visited != "" {
				m.setActive(t.Context(), c.visited)
				m.botsListShown()
			}
			m.splitBeside(t.Context(), c.panes[1], c.panes[0], edgeRight, false)
			m.setActive(t.Context(), c.panes[0])
			m.botsListShown()
			u.showList(c.bots)
			if _, _, _, ok := m.splitSidebar(time.Now()); ok {
				t.Fatal("still on the layout")
			}
			if len(m.layouts.tabs) != 1 {
				t.Errorf("layouts %d, want the one left in its tab", len(m.layouts.tabs))
			}
			if got := m.botsListShown(); got != c.bots {
				t.Errorf("Bots list shown %v, want %v", got, c.bots)
			}
			stage := m.active
			if m.channelsShown() {
				stage = m.channelShown()
			}
			if stage != c.stage {
				t.Errorf("on the stage %q, want %q", stage, c.stage)
			}
		})
	}
}

// A session a bot opened stands in the same column in a layout's sidebar as in
// the Bots list, and one whose bot is in another project's group stays put.
func TestABotsChildStandsUnderItInALayoutToo(t *testing.T) {
	draw := func(prep func(m *model)) (*model, *frameRig) {
		m, _ := newLayoutsModel(t)
		m.projects[0].Sessions[1].OriginSessionID = "orch"
		m.projects[1].Sessions[0].OriginSessionID = "orch"
		m.projects[0].Sessions = append(m.projects[0].Sessions, backend.Session{ID: "plain", Label: "plain"},
			backend.Session{ID: "kid", Label: "kid", OriginSessionID: "plain"})
		m.bots.set("", []api.Bot{{SessionID: "orch", Label: "orchestrator", Role: "Plans", ProjectID: "lich"}})
		prep(m)
		root := new(ui.Root)
		s := newSidebar(root)
		s.open, s.widthRem = true, 20
		r := newFrameRig(image.Pt(400, 400), func(gtx C, th *ui.Theme) {
			root.Layout(gtx, func(gtx C) D {
				s.layout(gtx, th, m, m.active)
				return D{Size: gtx.Constraints.Max}
			})
		})
		r.settle(t)
		return m, r
	}
	_, list := draw(func(m *model) { m.active = "orch" })
	m, lay := draw(func(m *model) {
		for _, pane := range [][2]string{{"orch", "notes"}, {"notes", "plain"}, {"plain", "kid"}, {"kid", "wa"}} {
			m.splitBeside(t.Context(), pane[0], pane[1], edgeRight, false)
		}
		m.focusPane(t.Context(), "plain")
	})
	if got, want := lay.glyph(t, "notes").X, list.glyph(t, "notes").X; got != want {
		t.Errorf("the child stands at %d in the layout, %d in the Bots list", got, want)
	}
	_, _, groups, ok := m.splitSidebar(time.Now())
	if !ok {
		t.Fatal("no layout on screen")
	}
	var depths []int
	for _, g := range groups {
		for _, r := range blockRows(g.block, g.block.sessions) {
			depths = append(depths, r.depth)
		}
	}
	// orch and its child, plain and its own, then the other project's.
	if want := []int{0, 0, 0, 1, 0}; !slices.Equal(depths, want) {
		t.Errorf("depths %v, want %v", depths, want)
	}
}
