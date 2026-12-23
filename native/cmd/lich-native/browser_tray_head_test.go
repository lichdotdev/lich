package main

import (
	"image"
	"strings"
	"testing"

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
		took := p.notes.headHeight - calm.notes.headHeight
		if took < lines*line {
			t.Errorf("%d wide: the failure takes %d, want at least %d lines of %d", width, took, lines, line)
		}
		if grown := p.notes.docked - calm.notes.docked; grown != took {
			t.Errorf("%d wide: the tray grew %d for a failure of %d", width, grown, took)
		}
	}
}

func TestALongFailureKeepsSendOnAShortPage(t *testing.T) {
	why := strings.Repeat("the agent is gone ", 20)
	for _, drawing := range []bool{false, true} {
		for _, page := range []image.Point{{X: 280, Y: 240}, {X: 280, Y: 300}, {X: 336, Y: 300}, {X: 336, Y: 420}, {X: 800, Y: 240}} {
			p, rig := trayRigOn(t, page, 3, drawing, why)
			send := buttonBox(t, rig, i18n.T("layouts.browser.sendNotes"))
			if !send.In(image.Rect(8, 8, page.X-8, page.Y-8)) || send.Dy() != 28 {
				t.Errorf("%v, drawing %v: Send is %v", page, drawing, send)
			}
			if p.notes.docked > page.Y-8 {
				t.Errorf("%v, drawing %v: the tray takes %d of the page", page, drawing, p.notes.docked)
			}
		}
	}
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
				u := &window{browserZoom: defaultZoom, model: newModel(nil, func() {})}
				p := &browserPaneUI{queue: newBrowserQueue(), copied: make(chan string, 1), notes: newBrowserNotes()}
				p.notes.drawing = true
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
