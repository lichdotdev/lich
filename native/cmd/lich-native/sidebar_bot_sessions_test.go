package main

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// botSessionsModel is a bot with a session of its own and one that session
// opened, and in Sessions a mother with a child, every mother stored folded.
func botSessionsModel(t *testing.T) *model {
	t.Helper()
	sessions := ss("plain", "kid", "fix", "check", "boss")
	sessions = with(sessions, "kid", func(s *backend.Session) { s.OriginSessionID = "plain" })
	sessions = with(sessions, "fix", func(s *backend.Session) { s.OriginSessionID = "boss" })
	sessions = with(sessions, "check", func(s *backend.Session) { s.OriginSessionID = "fix" })
	m, _ := sidebarModel(t, sessions)
	m.bots.set("", oneBot("boss"))
	for _, id := range []string{"plain", "boss", "fix"} {
		m.folds[foldKey("p", motherKey(id))] = true
	}
	return m
}

type botSessionsRig struct {
	*frameRig
	activated, folded []string
	// focused is every session whose row the keyboard has been on.
	focused []string
}

// listRig draws the list m is on, alone.
func listRig(m *model) *botSessionsRig {
	root := new(ui.Root)
	s := newSidebar(root)
	r := &botSessionsRig{}
	r.frameRig = newFrameRig(image.Pt(280, 400), func(gtx C, th *ui.Theme) {
		var act sidebarAction
		root.Layout(gtx, func(gtx C) D { return s.blockList(gtx, th, m.sidebarBlocks(sidebarFilter{}), m.active, &act) })
		for id, c := range s.cards {
			if gtx.Focused(&c.Clickable) && !slices.Contains(r.focused, id) {
				r.focused = append(r.focused, id)
			}
		}
		if act.activate != "" {
			r.activated = append(r.activated, act.activate)
		}
		if act.fold != "" {
			r.folded = append(r.folded, act.fold)
		}
	})
	return r
}

func TestAStoredFoldOpensInBotsAndStaysInSessions(t *testing.T) {
	m := botSessionsModel(t)
	m.active = "boss"
	r := listRig(m)
	r.settle(t)
	for _, label := range []string{"boss", "fix", "check"} {
		if !r.shows(label) {
			t.Errorf("the Bots list hides %q:\n%s", label, r.drawn())
		}
	}
	m.active = "plain"
	r = listRig(m)
	r.settle(t)
	if !r.shows("plain") || r.shows("kid") {
		t.Errorf("the Sessions list dropped its stored fold:\n%s", r.drawn())
	}
}

// The face of a bot, and the mark of a session that opened another, are the
// row: neither folds under the pointer.
func TestTheLeadOfABotsRowOpensIt(t *testing.T) {
	m := botSessionsModel(t)
	clear(m.folds)
	m.active = "boss"
	r := listRig(m)
	r.settle(t)
	for label, id := range map[string]string{"boss": "boss", "fix": "fix"} {
		name := r.glyph(t, label)
		// The lead stands left of the name, on its own line.
		at := f32.Pt(float32(name.X-20), float32(name.Y+4))
		r.hover(at)
		r.activated = nil
		r.click(t, at)
		if !slices.Equal(r.activated, []string{id}) || len(r.folded) != 0 {
			t.Errorf("the lead of %q activated %v and folded %v, want the session opened", label, r.activated, r.folded)
		}
	}
}

func TestTheKeyboardWalksEveryRowOfABot(t *testing.T) {
	m := botSessionsModel(t)
	m.active = "boss"
	r := listRig(m)
	r.settle(t)
	// Each row is two stops, its drag and its click.
	for range 6 {
		r.tab()
	}
	if want := []string{"boss", "fix", "check"}; !slices.Equal(r.focused, want) {
		t.Errorf("the walk reached %v, want %v", r.focused, want)
	}
}

// A session stands under its bot's name, its own name 22 after it, and each
// opener down is 16 further; a session's browser starts under that session's
// name, its title 20 after, and the bot's own has its title in the column of
// the sessions' names (contract changed: it was 2 short of it).
func TestABotsSessionsStandUnderItsName(t *testing.T) {
	for _, layout := range []bool{false, true} {
		m := botSessionsModel(t)
		m.active = "boss"
		for _, id := range []string{"boss", "fix"} {
			send(m, api.BrowserStateEvent.Name, api.BrowserState{Owner: id, Open: true, URL: "http://x/", Title: "page " + id})
		}
		r := listRig(m)
		if layout {
			r = layoutListRig(m, "boss", "fix", "check")
		}
		r.settle(t)
		x := func(label string) int { return r.glyph(t, label).X }
		bot := x("boss")
		for label, want := range map[string]int{"fix": 22, "check": 38, "page boss": 22, "page fix": 42} {
			if got := x(label) - bot; got != want {
				t.Errorf("layout %v: %q starts %d after the bot's name, want %d", layout, label, got, want)
			}
		}
	}
}

// layoutListRig draws the sidebar of a layout holding ids.
func layoutListRig(m *model, ids ...string) *botSessionsRig {
	root := new(ui.Root)
	s := newSidebar(root)
	group := splitGroup{project: "proj", block: blockView{key: splitGroupPrefix + "p", ofLayout: true}}
	for _, stored := range m.projects[0].Sessions {
		if slices.Contains(ids, stored.ID) {
			group.block.sessions = append(group.block.sessions, m.viewOf(m.projects[0], stored, time.Now()))
		}
	}
	return &botSessionsRig{frameRig: newFrameRig(image.Pt(280, 400), func(gtx C, th *ui.Theme) {
		var act sidebarAction
		root.Layout(gtx, func(gtx C) D { return s.splitList(gtx, th, "l", []splitGroup{group}, "", &act) })
	})}
}
