package main

import (
	"image"
	"testing"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// native/DESIGN.md › empty screens: the button stands on the lifted fill, so
// it reads on an island.
func TestEmptyScreensButtonStandsOnTheLiftedFill(t *testing.T) {
	spot := func(gtx C, _ string, w layout.Widget) D { return w(gtx) }
	var click ui.Clickable
	services := &servicesScreen{}
	extension := &extensionScreen{failedButtons: map[extensionKey]*failedButtons{}}
	for name, screen := range map[string]struct {
		button string
		draw   func(C, *ui.Theme)
	}{
		"home": {"shell.home.openProject", func(gtx C, th *ui.Theme) { homeView(gtx, th, &click) }},
		"no session": {"shell.emptySessions.newSession", func(gtx C, th *ui.Theme) {
			emptySessionsView(gtx, th, &click, false, spot)
		}},
		"all in a layout": {"shell.emptySessions.newSession", func(gtx C, th *ui.Theme) {
			allInLayoutView(gtx, th, &click, spot)
		}},
		"no agent on the server": {"shell.emptySessions.installAgentOn", func(gtx C, th *ui.Theme) {
			noAgentOnView(gtx, th, &click, "devbox")
		}},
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
			text := labelBox(t, r, i18n.T(screen.button, i18n.Args{"server": "devbox"}))
			if in := image.Pt(text.Min.X-4, (text.Min.Y+text.Max.Y)/2); !pixelIs(t, r, in, r.theme.Lifted()) {
				t.Errorf("the button is filled %v, want the lifted fill %v", pixelAt(t, r, in), r.theme.Lifted())
			}
		})
	}
}

// Sessions and Bots now share the same layout notice. Only the action
// creates a session, regardless of which list is on screen.
func TestLayoutNoticeFitsBothSidebarLists(t *testing.T) {
	var click ui.Clickable
	r := newFrameRig(rigWindow, func(gtx C, th *ui.Theme) {
		allInLayoutView(gtx, th, &click, func(gtx C, _ string, w layout.Widget) D { return w(gtx) })
	})
	r.frame()
	if !r.showsAll("Everything here is in a layout", "Select an item in the sidebar to open its layout, or start a new session.") {
		t.Fatal(r.drawn())
	}
}
