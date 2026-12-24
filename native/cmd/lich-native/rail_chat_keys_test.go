package main

import (
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/ui"
)

// railOverAChat is a chat with a turn running, its composer taking the keyboard
// back as the window's does, under the app rail.
func railOverAChat(t *testing.T) (*window, *frameRig, *chatBackend) {
	t.Helper()
	u, r, f, _ := sentFrames(t, true)
	u.topbar = newTopbar(&u.root)
	u.dock, u.settings, u.worktree = new(dock), &settingsScreen{}, &worktreeDialog{}
	u.palette = newCommandPalette(r.invalidate)
	var act topbarAction
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.topbar.arrange.keys(gtx)
		u.root.Layout(gtx, func(gtx C) D {
			sv, _ := u.model.sessionViewOf("s1")
			band := u.sessionBand(gtx, stageView{active: sv, hasActive: true})
			stage := layout.Inset{Left: appRailWidth}
			stage.Layout(gtx, func(gtx C) D {
				if err := u.bandedSession(gtx, sv, band, 0, th.Background, u.terminalTakesKeys(gtx)); err != nil {
					t.Fatal(err)
				}
				return D{Size: gtx.Constraints.Max}
			})
			u.layoutPalette(gtx, th)
			u.topbar.rail(gtx, th, topbarFrame{}, &act)
			return D{Size: gtx.Constraints.Max}
		})
	}
	r.frames(3)
	return u, r, f
}

func railAt(r *frameRig, u *window, id string) f32.Point {
	for _, s := range u.topbar.arrange.spots {
		if s.id == id {
			c := s.box.Min.Add(s.box.Max).Div(2)
			return f32.Pt(float32(c.X), float32(c.Y+int(topbarHeight)))
		}
	}
	return f32.Point{}
}

func press(r *frameRig, buttons pointer.Buttons, at f32.Point) {
	r.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: buttons, Position: at})
	r.frame()
	r.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at})
	r.frame()
	r.frames(2)
}

func openRailMore(t *testing.T, r *frameRig, u *window) {
	t.Helper()
	r.size.Y = 240
	r.frames(3)
	more := u.topbar.arrange.more
	c := more.Min.Add(more.Max).Div(2)
	press(r, pointer.ButtonPrimary, f32.Pt(float32(c.X), float32(c.Y+int(topbarHeight))))
	if !u.topbar.arrange.panel.Opened() {
		t.Fatal("no menu", more)
	}
}

// The palette a hotkey opens over the ⋯ menu has the arrows and Enter.
func TestThePaletteOverTheMoreMenuKeepsItsKeys(t *testing.T) {
	u, r, _ := railOverAChat(t)
	openRailMore(t, r, u)
	u.palette.show(nil)
	r.frames(3)
	r.press(key.NameDownArrow)
	r.frames(2)
	if u.palette.cursor != 1 || u.topbar.arrange.highlight != -1 {
		t.Errorf("palette row %d, menu row %d", u.palette.cursor, u.topbar.arrange.highlight)
	}
	r.press(key.NameReturn)
	r.frames(2)
	if u.palette.open {
		t.Error("Enter did not reach the palette")
	}
}

func TestEscOnTheRailsMenusLeavesTheTurnRunning(t *testing.T) {
	t.Run("right-click", func(t *testing.T) {
		u, r, f := railOverAChat(t)
		press(r, pointer.ButtonSecondary, railAt(r, u, railUsage))
		if !u.topbar.arrange.context.Opened() {
			t.Fatal("no right-click menu")
		}
		r.press(key.NameEscape)
		r.frames(2)
		if u.topbar.arrange.context.Opened() {
			t.Error("Escape left the menu open")
		}
		noCancel(t, f)
	})
	t.Run("a row of the more menu", func(t *testing.T) {
		u, r, f := railOverAChat(t)
		openRailMore(t, r, u)
		r.press(key.NameDownArrow)
		r.pressWith(key.NameF10, key.ModShift)
		r.frames(2)
		if !u.topbar.arrange.context.Opened() {
			t.Fatal("no row menu")
		}
		r.press(key.NameEscape)
		r.frames(2)
		if u.topbar.arrange.context.Opened() || !u.topbar.arrange.panel.Opened() {
			t.Errorf("row menu %v, more menu %v", u.topbar.arrange.context.Opened(), u.topbar.arrange.panel.Opened())
		}
		noCancel(t, f)
	})
	t.Run("more", func(t *testing.T) {
		u, r, f := railOverAChat(t)
		openRailMore(t, r, u)
		r.press(key.NameDownArrow)
		r.press(key.NameDownArrow)
		r.frames(2)
		if u.topbar.arrange.highlight != 1 {
			t.Errorf("the arrows did not reach the menu: row %d", u.topbar.arrange.highlight)
		}
		r.press(key.NameEscape)
		r.frames(2)
		if u.topbar.arrange.panel.Opened() {
			t.Error("Escape left the menu open")
		}
		noCancel(t, f)
	})
}
