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
	u := &window{browserZoom: defaultZoom, model: newModel(nil, func() {})}
	p := &browserPaneUI{queue: newBrowserQueue(), copied: make(chan string, 1), notes: newBrowserNotes()}
	p.notes.list = []*browserNote{{text: "x"}}
	p.notes.drawing, p.notes.failure = drawing, failure
	rig := newFrameRig(image.Pt(width, 500), func(gtx C, th *ui.Theme) {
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
