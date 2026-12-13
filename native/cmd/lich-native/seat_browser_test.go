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

// seatBrowserModel is a bot, orch, with channel #launch on the stage, a
// worker it opened, and two sessions with no card: its seat in the channel
// and its Daily check routine's.
func seatBrowserModel(t *testing.T) *model {
	t.Helper()
	m, _ := newLayoutsModel(t)
	m.projects[0].Sessions = []backend.Session{
		{ID: "orch", Label: "Suspiro", Kind: "claude"},
		{ID: "worker", Label: "fix/cart", Kind: "claude", OriginSessionID: "orch"},
		{ID: "seat", Label: "Suspiro #launch", Kind: "claude"},
		{ID: "routine", Label: "Suspiro · Daily check", Kind: "claude"},
	}
	m.channels.set("", []api.Channel{{ID: "c1", ProjectID: "lich", Name: "launch", Members: []api.ChannelMember{{SessionID: "orch", Label: "Suspiro", Seat: "seat"}}}})
	m.bots.set("", []api.Bot{{SessionID: "orch", Role: "UI/UX", Look: "king", Routines: []api.Routine{{ID: "r1", Name: "Daily check", Seat: "routine"}}}})
	m.openChannel("c1")
	return m
}

func openPageOf(m *model, sessions ...string) {
	for _, id := range sessions {
		send(m, api.BrowserStateEvent.Name, api.BrowserState{Owner: id, Open: true, ByAgent: true, URL: "http://localhost:3000/", Title: "Page of " + id})
	}
}

// A channel seat and a routine's own session have no card, and the browser
// each runs is still on the sidebar, a child of the bot it works for, a click
// away from the channel on the stage.
func TestABrowserWithNoCardHangsUnderItsBot(t *testing.T) {
	for _, c := range []struct{ session, from, title string }{
		{"seat", "#launch", "Suspiro in #launch"},
		{"routine", "Daily check", "Daily check"},
	} {
		t.Run(c.session, func(t *testing.T) {
			m := seatBrowserModel(t)
			openPageOf(m, c.session)
			b := m.sidebarBlocks(sidebarFilter{}).blocks[0]
			rows := blockRows(b, b.sessions)
			if got, want := rowShape(rows), []string{"0:orch.", "1:" + browserRowKey(c.session), "1:worker."}; !slices.Equal(got, want) {
				t.Fatalf("rows = %v, want %v", got, want)
			}
			if got := rows[1]; got.sv.ID != c.session || got.seat.from != c.from || got.seat.title != c.title {
				t.Errorf("row of %q from %q, %q; want %q from %q, %q", got.sv.ID, got.seat.from, got.seat.title, c.session, c.from, c.title)
			}
			m.showPage(t.Context(), c.session, splitRow)
			if _, _, active := layoutScreen(t, m); active != c.session || m.channelsShown() || !m.pageShown(c.session) {
				t.Errorf("active %q, channel on the stage %v: want %s on the stage with its page", active, m.channelsShown(), c.session)
			}
			send(m, api.BrowserStateEvent.Name, api.BrowserState{Owner: c.session})
			if b := m.sidebarBlocks(sidebarFilter{}).blocks[0]; len(blockRows(b, b.sessions)) != 2 {
				t.Error("the row outlived its browser")
			}
		})
	}
}

func TestABotInTheAirOrFoldedHidesEveryBrowserUnderIt(t *testing.T) {
	m := seatBrowserModel(t)
	m.projects[0].Sessions = slices.DeleteFunc(m.projects[0].Sessions, func(s backend.Session) bool { return s.ID == "worker" })
	openPageOf(m, "orch", "seat", "routine")
	b := m.sidebarBlocks(sidebarFilter{}).blocks[0]
	want := []string{"0:orch.", "1:" + browserRowKey("orch"), "1:" + browserRowKey("seat"), "1:" + browserRowKey("routine") + "."}
	if got := rowShape(blockRows(b, b.sessions)); !slices.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	rows := blockRows(carriedFold(b, "orch"), b.sessions)
	if got := rowShape(rows); !slices.Equal(got, want[:1]) || rows[0].stub {
		t.Errorf("in the air: rows = %v, stub %v; want the card alone, no line under it", got, rows[0].stub)
	}

	m = seatBrowserModel(t)
	openPageOf(m, "seat")
	b = m.sidebarBlocks(sidebarFilter{}).blocks[0]
	b.motherFolds = map[string]bool{"orch": true}
	if got := rowShape(blockRows(b, b.sessions)); !slices.Equal(got, want[:1]) {
		t.Errorf("folded: rows = %v, want the card alone", got)
	}
}

// The row says where the page is from and a click asks for that session's
// page. Drawn for a look (LICH_SHOT_DIR).
func TestASeatsBrowserRowOpensItsPage(t *testing.T) {
	m := seatBrowserModel(t)
	openPageOf(m, "orch", "seat", "routine")
	var act sidebarAction
	root := new(ui.Root)
	s := newSidebar(root)
	r := newFrameRig(image.Pt(560, 260), func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = 280, 280
			return s.blockList(gtx, th, m.sidebarBlocks(sidebarFilter{}), "", &act)
		})
	})
	r.play(90)
	for _, label := range []string{"Page of orch", "Page of seat", "#launch", "Page of routine", "Daily check"} {
		if !r.shows(label) {
			t.Errorf("the sidebar does not show %q", label)
		}
	}
	r.hover(r.at(t, "#launch"))
	r.now = r.now.Add(2 * time.Second)
	r.play(30)
	writeShot(t, r, "seat-browser-rows.png")
	r.clickLabel(t, "#launch")
	if act.browser != "seat" {
		t.Errorf("the click asked for the browser of %q, want the seat's", act.browser)
	}
}
