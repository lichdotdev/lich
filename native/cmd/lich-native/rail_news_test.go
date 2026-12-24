package main

import (
	"image"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// Each thing not seen marks its own list, and a seat's turn marks none: it has
// no row whose reading would clear it.
func TestEachUnseenThingIsItsListsNews(t *testing.T) {
	for name, c := range map[string]struct {
		done           string
		unread         int
		sessions, bots bool
	}{
		"a finished session":    {done: "plain", sessions: true},
		"a finished bot":        {done: "bot", bots: true},
		"an unread channel":     {unread: 2, bots: true},
		"a channel seat's turn": {done: "seat"},
		"nothing left to see":   {},
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := sidebarModel(t, ss("bot", "seat", "plain", "other"))
			m.bots.set("", []api.Bot{{SessionID: "bot", Role: "r"}})
			m.channels.set("", []api.Channel{{ID: "c", ProjectID: "p", Name: "launch", Unread: c.unread,
				Members: []api.ChannelMember{{SessionID: "bot", Seat: "seat"}}}})
			if c.done != "" {
				reportStatus(m, c.done, statusDone)
			}
			sessions, bots := m.listMarks()
			if sessions.news != c.sessions || bots.news != c.bots {
				t.Errorf("news: Sessions %v, Bots %v; want %v, %v", sessions.news, bots.news, c.sessions, c.bots)
			}
		})
	}
}

// The news dot is for a list out of sight, a full screen over it included, and
// goes when what it holds was read, not when the list opens.
func TestTheNewsDotGoesOnlyOnceRead(t *testing.T) {
	u, _, _ := bodyRig(t)
	u.caption.Store(&captionLayout{})
	m := u.model
	m.focused, m.client = true, u.client
	m.projects[0].Sessions = append(m.projects[0].Sessions,
		backend.Session{ID: "bot", Label: "bot"}, backend.Session{ID: "bot2", Label: "bot2"}, backend.Session{ID: "s2", Label: "s2"})
	m.bots.set("", []api.Bot{{SessionID: "bot", Label: "bot", Role: "r", ProjectID: "p"}, {SessionID: "bot2", Label: "bot2", Role: "r", ProjectID: "p"}})
	reportStatus(m, "bot2", statusDone)
	reportStatus(m, "s2", statusDone)
	news := func(step string, sessions, bots bool) {
		t.Helper()
		f := u.topbarFrame(C{}, stageView{hasConsole: true}, 0)
		if f.sessionsNews != sessions || f.botsNews != bots {
			t.Errorf("%s: news on Sessions %v, Bots %v; want %v, %v", step, f.sessionsNews, f.botsNews, sessions, bots)
		}
	}
	news("on Sessions", false, true)
	u.settings.open = true
	news("under Settings", true, true)
	u.settings.open = false
	u.showList(true)
	news("on Bots", true, false)
	u.showList(false)
	news("back with bot2 unread", false, true)
	m.setActive(t.Context(), "bot2")
	m.setActive(t.Context(), "s1")
	news("once bot2 was read", false, false)
}

func TestAWaitBeatsTheNewsDot(t *testing.T) {
	for name, waits := range map[string]bool{"news alone": false, "news and a wait": true} {
		a := newArrangeRig(480, topbarFrame{botsWait: waits, botsNews: true})
		a.ground = a.theme.Canvas
		a.frame()
		on := a.theme.On(a.theme.Canvas)
		spot := a.spot(t, railBots)
		corner := image.Pt(int(spot.X)-int(appRailButtonW)/2, int(spot.Y)-int(ui.RowHeight)/2)
		// inside both dots
		at, want := corner.Add(image.Pt(25, 6)), on.Foreground
		if waits {
			want = on.ToneWait
		}
		if !pixelIs(t, a.frameRig, at, want) {
			t.Errorf("%s: the corner is %v, want %v", name, renderRig(t, a.frameRig).RGBAAt(at.X, at.Y), want)
		}
	}
}
