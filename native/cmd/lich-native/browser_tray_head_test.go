package main

import (
	"image"
	"strings"
	"testing"

	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

func trayRig(t *testing.T, width int, drawing bool, failure string) (*browserPaneUI, *frameRig) {
	t.Helper()
	return trayRigOn(t, image.Pt(width, 500), 1, drawing, failure)
}

func trayRigOn(t *testing.T, page image.Point, notes int, drawing bool, failure string) (*browserPaneUI, *frameRig) {
	t.Helper()
	u := &window{browserZoom: defaultZoom, model: newModel(nil, func() {})}
	p := &browserPaneUI{queue: newBrowserQueue(), copied: make(chan string, 1), notes: newBrowserNotes()}
	for range notes {
		p.notes.list = append(p.notes.list, &browserNote{text: "x"})
	}
	p.notes.drawing, p.notes.failure = drawing, failure
	rig := newFrameRig(page, func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			u.notesTray(gtx, p, "s")
			return D{Size: gtx.Constraints.Max}
		})
	})
	rig.settle(t)
	return p, rig
}

func buttonBox(t *testing.T, rig *frameRig, label string) image.Rectangle {
	t.Helper()
	b, ok := rig.smallestClickAt(labelBox(t, rig, label).Min.Add(image.Pt(2, 2)))
	if !ok {
		t.Fatalf("no button says %q:\n%s", label, rig.drawn())
	}
	return b
}

// Send is never cut, however narrow the page and long the language.
func TestTheNoteTrayNeverCutsSend(t *testing.T) {
	defer i18n.SetCurrent(i18n.EN)
	for _, locale := range i18n.Locales {
		i18n.SetCurrent(locale)
		label := i18n.T("layouts.browser.sendNotes")
		_, wide := trayRig(t, 800, false, "")
		want := buttonBox(t, wide, label).Size()
		for _, drawing := range []bool{false, true} {
			for _, width := range []int{150, 200, 240, 260, 280, 304, 320, 336, 360, 400, 440, 520} {
				_, rig := trayRig(t, width, drawing, "")
				got := buttonBox(t, rig, label)
				// The tray is 8 from the page's edges and its lines 4 inside it.
				// Only a line too narrow for Send whole drops its key cap.
				room := width - 24
				whole := got.Size() == want || want.X > room && got.Dx() < room
				if !whole || got.Min.X < 12 || got.Max.X > width-12 {
					t.Errorf("%s, %d wide, drawing %v: Send is %v, want %v inside the tray", locale, width, drawing, got, want)
					break
				}
			}
		}
	}
}

func TestAFailedSendStandsWholeUnderSend(t *testing.T) {
	const line = 16
	why := "Could not send the notes to session: " + strings.Repeat("the agent is gone ", 6) + "END"
	for width, lines := range map[int]int{200: 4, 304: 3, 336: 2, 800: 1} {
		calm, _ := trayRig(t, width, false, "")
		p, rig := trayRig(t, width, false, why)
		send, said := buttonBox(t, rig, i18n.T("layouts.browser.sendNotes")), labelBox(t, rig, why)
		if said.Min.Y < send.Max.Y {
			t.Errorf("%d wide: the failure starts at %d, over Send's foot at %d", width, said.Min.Y, send.Max.Y)
		}
		if grown := p.notes.docked - calm.notes.docked; grown < lines*line {
			t.Errorf("%d wide: the tray grew %d for the failure, want at least %d lines of %d", width, grown, lines, line)
		}
	}
}

func TestAFailedSendStandsOffSend(t *testing.T) {
	why := "Could not send the notes: " + strings.Repeat("the agent is gone ", 20)
	for _, page := range []image.Point{{X: 304, Y: 500}, {X: 800, Y: 500}, {X: 400, Y: 180}} {
		_, rig := trayRigOn(t, page, 3, false, why)
		send, said := buttonBox(t, rig, i18n.T("layouts.browser.sendNotes")), labelBox(t, rig, why)
		if got := said.Min.Y - send.Max.Y; got != 4 {
			t.Errorf("%v: the failure starts %d under Send, want 4", page, got)
		}
	}
}

func TestAShortPageKeepsTheTraysHeadWhole(t *testing.T) {
	long := strings.Repeat("the agent is gone ", 20)
	for _, page := range []image.Point{{X: 280, Y: 180}, {X: 400, Y: 180}, {X: 400, Y: 200}, {X: 336, Y: 250}, {X: 336, Y: 276}, {X: 336, Y: 300}, {X: 800, Y: 180}} {
		for _, drawing := range []bool{false, true} {
			for _, why := range []string{"", long} {
				p, rig := trayRigOn(t, page, 3, drawing, why)
				free := image.Rect(8, 8, page.X-8, page.Y-8)
				for _, label := range []string{"toolSelect", "toolDraw", "clearNotes", "sendNotes"} {
					if b := buttonBox(t, rig, i18n.T("layouts.browser."+label)); !b.In(free) || b.Dy() != 28 {
						t.Errorf("%v, drawing %v, failed %v: %s is %v", page, drawing, why != "", label, b)
					}
				}
				if swatches, eraser := pencilBoxes(rig); drawing && (swatches != len(cardColorNames) || !eraser.In(free) || eraser.Empty()) {
					t.Errorf("%v, failed %v: %d colors whole, the eraser %v", page, why != "", swatches, eraser)
				}
				if p.notes.docked > page.Y-8 {
					t.Errorf("%v, drawing %v, failed %v: the tray takes %d of the page", page, drawing, why != "", p.notes.docked)
				}
			}
		}
	}
}

// The rows give way first, then the closing note, then the failure,
// which keeps whole lines.
func TestTheTraySharesAShortPageInOrder(t *testing.T) {
	const rows, failure = 84, 64
	gtx := C{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	for _, tc := range []struct {
		room int
		want trayShare
	}{
		{400, trayShare{rows: 28, closing: 96, failure: 64}},
		{150, trayShare{rows: 28, closing: 50, failure: 64}},
		{136, trayShare{rows: 28, closing: 36, failure: 64}},
		{100, trayShare{rows: 28, closing: 48, failure: 16}},
		{88, trayShare{rows: 28, closing: 36, failure: 16}},
		{87, trayShare{closing: 51, failure: 32}},
		{56, trayShare{closing: 36, failure: 16}},
		{55, trayShare{failure: 48}},
	} {
		if got := shareTray(gtx, tc.room, rows, failure); got != tc.want {
			t.Errorf("%d of room: %+v, want %+v", tc.room, got, tc.want)
		}
	}
}

// The pointer that turned Draw on still stands on it: a second click there
// turns it off instead of picking a color.
func TestDrawStaysUnderThePointerThatTurnedItOn(t *testing.T) {
	defer i18n.SetCurrent(i18n.EN)
	for _, locale := range i18n.Locales {
		i18n.SetCurrent(locale)
		for _, waiting := range []bool{true, false} {
			for _, width := range []int{304, 336, 448, 520, 640, 900} {
				box := func(drawing bool) image.Rectangle {
					return buttonBox(t, dockRig(t, width, waiting, drawing), i18n.T("layouts.browser.toolDraw"))
				}
				off, on := box(false), box(true)
				if moved := on.Min.Sub(off.Min); moved.Y != 0 || moved.X < -1 || moved.X > 1 {
					t.Errorf("%s, %d wide, waiting %v: Draw moves by %v", locale, width, waiting, moved)
				}
			}
		}
	}
}

func dockRig(t *testing.T, width int, waiting, drawing bool) *frameRig {
	t.Helper()
	u := &window{browserZoom: defaultZoom, model: newModel(nil, func() {})}
	p := &browserPaneUI{queue: newBrowserQueue(), copied: make(chan string, 1), notes: newBrowserNotes()}
	p.notes.drawing = drawing
	if waiting {
		p.notes.list = []*browserNote{{text: "x"}}
	}
	rig := newFrameRig(image.Pt(width, 500), func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			u.notesDock(gtx, p, "s")
			return D{Size: gtx.Constraints.Max}
		})
	})
	rig.settle(t)
	return rig
}

// pencilBoxes counts the colors drawn whole and finds the eraser after them,
// empty when it is cut.
func pencilBoxes(rig *frameRig) (swatches int, eraser image.Rectangle) {
	const swatch, erase, gap = 20, 24, 2
	seen := map[image.Rectangle]bool{}
	var last image.Rectangle
	for _, n := range rig.nodes() {
		seen[n.Desc.Bounds] = true
	}
	for b := range seen {
		if b.Size() == image.Pt(swatch, swatch) {
			swatches++
			if b.Max.X > last.Max.X {
				last = b
			}
		}
	}
	at := image.Pt(last.Max.X+gap, last.Min.Y-(erase-swatch)/2)
	if want := (image.Rectangle{Min: at, Max: at.Add(image.Pt(erase, erase))}); seen[want] {
		eraser = want
	}
	return swatches, eraser
}

// The eraser is the last of the pencil's controls, so it is the one a narrow
// page would cut.
func TestThePencilsControlsStayOnANarrowPage(t *testing.T) {
	defer i18n.SetCurrent(i18n.EN)
	for _, locale := range i18n.Locales {
		i18n.SetCurrent(locale)
		for _, waiting := range []bool{true, false} {
			for _, width := range []int{304, 336, 448, 520, 800} {
				rig := dockRig(t, width, waiting, true)
				swatches, eraser := pencilBoxes(rig)
				draw := buttonBox(t, rig, i18n.T("layouts.browser.toolDraw"))
				if swatches != len(cardColorNames) || eraser.Empty() || !eraser.In(image.Rect(8, 0, width-8, 492)) {
					t.Errorf("%s, %d wide, waiting %v: %d colors whole, the eraser %v", locale, width, waiting, swatches, eraser)
				}
				if eraser.Overlaps(draw) {
					t.Errorf("%s, %d wide, waiting %v: the eraser %v covers Draw %v", locale, width, waiting, eraser, draw)
				}
			}
		}
	}
}
