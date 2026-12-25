package main

import (
	"image"
	"testing"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// popupBox is the open menu's box, the largest one standing.
func popupBox(t *testing.T, u *window) image.Rectangle {
	t.Helper()
	var box image.Rectangle
	for _, p := range u.root.Popups() {
		if p.Box.Dx()*p.Box.Dy() > box.Dx()*box.Dy() {
			box = p.Box
		}
	}
	if box.Empty() {
		t.Fatal("no menu is open")
	}
	return box
}

// boxCorner is the composer box's top and left edges as drawn, walked out of
// its hint until the fill changes.
func boxCorner(t *testing.T, r *frameRig, hint image.Rectangle) (top, left int) {
	t.Helper()
	img := renderGrounded(t, r)
	x := hint.Min.X + int(ui.Space(50))
	fill := img.RGBAAt(x, hint.Min.Y)
	for top = hint.Min.Y; top > 0 && img.RGBAAt(x, top-1) == fill; top-- {
	}
	// between the text and the chips, clear of the rounded corners
	y := top + int(ui.Space(12))
	for left = x; left > 0 && img.RGBAAt(left-1, y) == fill; left-- {
	}
	return top, left
}

// The model panel and the mode's menu open over the whole box, a gap above it:
// the panel on the box's left edge, the menu on its chip's. Little room above
// cuts them to it, never under the box.
func TestTheChipsMenusOpenOverTheWholeBox(t *testing.T) {
	mode := modeLabel(claudeKind, backend.ChatChoice{ID: "default"})
	for name, c := range map[string]struct {
		size    image.Point
		started bool
	}{
		"at the foot":           {image.Pt(1440, 900), true},
		"in a new conversation": {image.Pt(1440, 900), false},
		"in a low window":       {image.Pt(1200, 320), true},
	} {
		for chip, byBox := range map[string]bool{"Haiku 5.5 · Medium": true, mode: false} {
			t.Run(name+"/"+chip, func(t *testing.T) {
				u, r, _ := chatFramesIn(t, "chat", c.size, busySession())
				u.model.chat.setOptions("s1", chatOptions())
				if c.started {
					u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: "user", Turn: 1, Text: "hi"}})
				} else {
					u.model.chat.history("s1", nil)
				}
				r.settle(t)
				hint := labelBox(t, r, i18n.T("chat.composer.placeholder", i18n.Args{"provider": "claude"}))
				top, left := boxCorner(t, r, hint)
				u.chats.pane("s1").editor.SetText("hello")
				r.settle(t)
				label := labelBox(t, r, chip)
				r.clickLabel(t, chip)
				r.settle(t)
				box := popupBox(t, u)
				writeShot(t, r, "menu-"+name+"-"+map[bool]string{true: "model", false: "mode"}[byBox]+".png")
				if box.Max.Y != top-int(ui.Space(2)) {
					t.Errorf("the menu ends at y=%d, want %d over the box at %d", box.Max.Y, top-int(ui.Space(2)), top)
				}
				if box.Min.Y < 0 {
					t.Errorf("the menu starts above the window at %v", box)
				}
				if byBox && box.Min.X != left {
					t.Errorf("the panel starts at x=%d, want the box's edge %d", box.Min.X, left)
				}
				if !byBox && (box.Min.X > label.Min.X || box.Min.X <= left+int(ui.Space(2))) {
					t.Errorf("the menu starts at x=%d, want its chip's edge, before %d", box.Min.X, label.Min.X)
				}
			})
		}
	}
}

// With a tray over the box, the menus open over the tray.
func TestTheChipsMenusOpenOverTheTray(t *testing.T) {
	u, r, _ := childFrames(t)
	u.model.chat.setOptions("s1", chatOptions())
	r.settle(t)
	head := i18n.T("chat.children.count", i18n.Args{"count": 3})
	for _, chip := range []string{"Haiku 5.5 · Medium", modeLabel(claudeKind, backend.ChatChoice{ID: "default"})} {
		tray := labelBox(t, r, head)
		r.clickLabel(t, chip)
		r.frames(10)
		if box := popupBox(t, u); box.Max.Y > tray.Min.Y-int(ui.Space(2)) {
			t.Errorf("%s: the menu at %v covers the tray at %v", chip, box, tray)
		}
		r.click(t, layout.FPt(image.Pt(2, 2)))
		r.frames(10)
	}
}

// While what is sent waits in the queue, the box says so.
func TestTheBoxAsksToQueueWhileATurnRuns(t *testing.T) {
	queue := i18n.T("chat.composer.queuePlaceholder")
	idle := i18n.T("chat.composer.placeholder", i18n.Args{"provider": "claude"})
	u, r, _ := chatFrames(t, "chat")
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: "user", Turn: 1, Text: "hi"}})
	r.frames(3)
	if !r.shows(idle) || r.shows(queue) {
		t.Fatalf("idle, the box does not ask for a message:\n%s", r.drawn())
	}
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	r.frames(3)
	if !r.shows(queue) || r.shows(idle) {
		t.Errorf("running, the box does not ask to queue:\n%s", r.drawn())
	}
}
