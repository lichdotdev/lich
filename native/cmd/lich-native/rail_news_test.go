package main

import (
	"image"
	"testing"
	"time"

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
			sessions, bots := m.listMarks(nil)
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

// A layout's sidebar stands in for both lists and has a row for its panes
// alone, so what ends off it is news and what ends in a pane is not.
func TestUnderALayoutOnlyWhatIsOffItIsNews(t *testing.T) {
	type want struct{ sessions, bots bool }
	for name, c := range map[string]struct {
		done                 string
		unread               int
		collapsed, set, bots bool
		want
	}{
		"a pane":                                {done: "s2"},
		"a session off the layout":              {done: "s3", want: want{sessions: true}},
		"a bot off the layout":                  {done: "bot", want: want{bots: true}},
		"a bot off the layout, a bot focused":   {done: "bot", bots: true, want: want{bots: true}},
		"an unread channel":                     {unread: 2, want: want{bots: true}},
		"a pane under a full screen":            {done: "s2", set: true, want: want{sessions: true}},
		"off the layout, the sidebar collapsed": {done: "s3", collapsed: true, want: want{sessions: true}},
	} {
		t.Run(name, func(t *testing.T) {
			u, _, _ := bodyRig(t)
			u.caption.Store(&captionLayout{})
			m := u.model
			m.focused, m.client = true, u.client
			m.projects[0].Sessions = append(m.projects[0].Sessions,
				backend.Session{ID: "s2", Label: "s2"}, backend.Session{ID: "s3", Label: "s3"}, backend.Session{ID: "bot", Label: "bot"})
			bots := []api.Bot{{SessionID: "bot", Label: "bot", Role: "r", ProjectID: "p"}}
			if c.bots {
				bots = append(bots, api.Bot{SessionID: "s1", Label: "s1", Role: "r", ProjectID: "p"})
			}
			m.bots.set("", bots)
			m.channels.set("", []api.Channel{{ID: "c", ProjectID: "p", Name: "launch", Unread: c.unread}})
			m.splitBeside(t.Context(), "s2", "s1", edgeRight, false)
			m.setActive(t.Context(), "s1")
			u.sidebar.open, u.settings.open = !c.collapsed, c.set
			if _, _, _, ok := m.splitSidebar(time.Now()); !ok {
				t.Fatal("no layout on screen")
			}
			if c.done != "" {
				reportStatus(m, c.done, statusDone)
			}
			f := u.topbarFrame(C{}, stageView{hasConsole: true}, 0)
			if got := (want{f.sessionsNews, f.botsNews}); got != c.want {
				t.Errorf("news %+v, want %+v", got, c.want)
			}
		})
	}
}

// The alert dot is 6 across, its centre 8 right of and 8 above the glyph's, so
// it stands clear of it.
func TestTheRailsDotStandsOffTheGlyph(t *testing.T) {
	a := newArrangeRig(480, topbarFrame{botsWait: true})
	a.ground = a.theme.Canvas
	a.frame()
	spot := a.spot(t, railBots)
	centre := image.Pt(int(spot.X), int(spot.Y))
	img, want := renderRig(t, a.frameRig), a.theme.On(a.theme.Canvas).ToneWait
	var box image.Rectangle
	for y := centre.Y - int(ui.RowHeight)/2; y < centre.Y+int(ui.RowHeight)/2; y++ {
		for x := centre.X - int(appRailButtonW)/2; x < centre.X+int(appRailButtonW)/2; x++ {
			if c := img.RGBAAt(x, y); c.R == want.R && c.G == want.G && c.B == want.B {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	// the solid pixels of a round dot reach its box on every side
	mid := box.Min.Add(box.Max).Div(2).Sub(centre)
	if box.Dx() > 6 || box.Dy() > 6 || box.Dx() < 4 || mid != image.Pt(8, -8) {
		t.Errorf("the dot is %v at %v from the glyph's centre, want 6 across at (8,-8)", box.Size(), mid)
	}
}
