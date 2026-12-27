package main

import (
	"image"
	"testing"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// native/DESIGN.md › empty screens: the button stands on the lifted fill, so
// it reads on an island.
func TestEmptyScreensButtonStandsOnTheLiftedFill(t *testing.T) {
	services := &servicesScreen{}
	extension := &extensionScreen{failedButtons: map[extensionKey]*failedButtons{}}
	for name, screen := range map[string]struct {
		button string
		draw   func(C, *ui.Theme)
	}{
		"no service": {"sidebar.services.newService", func(gtx C, th *ui.Theme) {
			services.empty(gtx, th, "p", &sidebarAction{})
		}},
		"extension stopped": {"shell.extensionScreen.restart", func(gtx C, th *ui.Theme) {
			extension.failed(gtx, th, extensionKey{}, "Notes", "exit 1", "dir")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newFrameRig(rigWindow, screen.draw)
			r.ground = r.theme.Surface
			r.frame()
			text := labelBox(t, r, i18n.T(screen.button))
			if in := image.Pt(text.Min.X-4, (text.Min.Y+text.Max.Y)/2); !pixelIs(t, r, in, r.theme.Lifted()) {
				t.Errorf("the button is filled %v, want the lifted fill %v", pixelAt(t, r, in), r.theme.Lifted())
			}
		})
	}
}
