package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/extension"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// screens is n extensions of one full screen each, "x0" to "xn".
func screens(n int, status string) []backend.Extension {
	list := make([]backend.Extension, n)
	for i := range list {
		id := fmt.Sprintf("x%d", i)
		list[i] = backend.Extension{ID: id, Status: status, Surfaces: []backend.ExtensionSurface{{ID: "main", Title: id, Icon: "rocket"}}}
	}
	return list
}

// extensionRailRig draws the rail alone in a window height tall and keeps
// what its clicks asked for.
func extensionRailRig(height int, f topbarFrame) (*frameRig, *topbarAction) {
	bar, act := newTopbar(&ui.Root{}), new(topbarAction)
	r := newFrameRig(image.Pt(100, height), func(gtx C, th *ui.Theme) { bar.rail(gtx, th, f, act) })
	r.ground = r.theme.Canvas
	return r, act
}

// railButtonAt is the middle of the rail's nth button from the top.
func railButtonAt(n int) f32.Point {
	return f32.Pt(float32(gutter+appRailButtonW/2), float32(topbarHeight+appRailPad+ui.RowHeight/2)+float32(n)*float32(ui.RowHeight+appRailGap))
}

// afterUsage is the row of the first extension with no project on screen:
// Sessions, Bots, Pull requests and Usage come before it.
const afterUsage = 4

func TestAnExtensionsScreenOpensFromTheRailAfterUsage(t *testing.T) {
	r, act := extensionRailRig(700, topbarFrame{extensions: screens(2, api.ExtensionRunning)})
	r.frame()
	for i, want := range []extensionKey{{"x0", "main"}, {"x1", "main"}} {
		*act = topbarAction{}
		r.click(t, railButtonAt(afterUsage+i))
		if act.extension != want {
			t.Errorf("row %d asked for %v, want %v", afterUsage+i, act.extension, want)
		}
	}
}

func TestTheTopbarDrawsNothingForAnExtensionsScreen(t *testing.T) {
	drawn := func(f topbarFrame) string {
		bar := newTopbar(&ui.Root{})
		r := newFrameRig(image.Pt(900, int(topbarHeight)), func(gtx C, th *ui.Theme) { bar.layout(gtx, th, f) })
		s, _ := r.frame()
		return s
	}
	f := topbarFrame{stripX: 300, tabs: []projectTab{{ID: "p", Name: "lich"}}}
	with := f
	with.extensions = screens(3, api.ExtensionFailed)
	if drawn(f) != drawn(with) {
		t.Error("the strip draws differently with extensions installed")
	}
}

func TestARailButtonOfAnExtensionWearsItsStateAndPicture(t *testing.T) {
	blue := color.NRGBA{B: 0xff, A: 0xff}
	picture := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for i := range 16 * 16 {
		picture.SetNRGBA(i%16, i/16, blue)
	}
	key := extensionKey{"x0", "main"}
	at := func(status string, open extensionKey, x, y int) color.RGBA {
		r, _ := extensionRailRig(700, topbarFrame{extensions: screens(1, status), extension: open, surfaceImages: map[extensionKey]*icons.Bitmap{key: icons.Picture(picture)}})
		r.frame()
		row := railButtonAt(afterUsage)
		return renderRig(t, r).RGBAAt(int(row.X)+x, int(row.Y)+y)
	}
	opaque := func(c color.NRGBA) color.RGBA { return color.RGBA{c.R, c.G, c.B, 0xff} }
	th := newFrameRig(image.Point{}, nil).theme.On(ui.Dark.Canvas)
	if got := at(api.ExtensionRunning, extensionKey{}, 0, 0); got != opaque(blue) {
		t.Errorf("the picture draws %v, want its own blue", got)
	}
	// The dot's middle: 8 in from the button's right and 6 from its top. It
	// falls just past the picture, so what a running one leaves uncovered is
	// read 2 to its left.
	dotX, dotY := int(appRailButtonW)/2-8, 6-int(ui.RowHeight)/2
	for status, want := range map[string]color.NRGBA{api.ExtensionRestarting: th.ToneWait, api.ExtensionFailed: th.Destructive} {
		if got := at(status, extensionKey{}, dotX, dotY); got != opaque(want) {
			t.Errorf("%s: the corner is %v, want %v", status, got, want)
		}
	}
	if got := at(api.ExtensionRunning, extensionKey{}, dotX-2, dotY); got != opaque(blue) {
		t.Errorf("running: the corner is %v, want the picture uncovered", got)
	}
	edge := -int(appRailButtonW)/2 + 3
	if got := at(api.ExtensionRunning, key, edge, 0); got != opaque(th.Over(th.Accent)) {
		t.Errorf("the open screen's button is filled %v, want the accent", got)
	}
}

// The foot's buttons keep their place however many extensions there are and
// however low the window is; the extensions that do not fit go to the menu.
func TestTheRailsFootStandsUnderAnyNumberOfExtensions(t *testing.T) {
	f := topbarFrame{project: true, extensions: screens(20, api.ExtensionRunning)}
	for _, height := range []int{900, 400, 330, 240} {
		r, act := extensionRailRig(height, f)
		r.frame()
		bottom := float32(height) - float32(gutter+appRailPad) - float32(ui.RowHeight)/2
		step := float32(ui.RowHeight + appRailGap)
		x := railButtonAt(0).X
		r.click(t, f32.Pt(x, bottom))
		if !act.settings || act.extension != (extensionKey{}) {
			t.Errorf("%d tall: a click on Settings asked for %+v", height, *act)
		}
		*act = topbarAction{}
		r.click(t, f32.Pt(x, bottom-2*step))
		if !act.extensions || act.extension != (extensionKey{}) {
			t.Errorf("%d tall: a click on Extensions asked for %+v", height, *act)
		}
	}
}

func TestTheRailsMenuReachesTheLastExtension(t *testing.T) {
	// Short enough for the menu to scroll.
	a := newArrangeRig(330, topbarFrame{extensions: screens(20, api.ExtensionRunning)})
	a.openMore(t)
	a.press(key.NameEnd)
	a.frames(2)
	arranged := &a.bar.arrange
	if end := len(arranged.rows)*int(railRowHeight) - arranged.menuBox.Dy(); arranged.scroll != end {
		t.Errorf("End scrolled the menu %d of %d, leaving its last row cut", arranged.scroll, end)
	}
	a.press(key.NameReturn)
	if want := (extensionKey{"x19", "main"}); a.act.extension != want {
		t.Errorf("the menu's last row is %v, want %v", a.act.extension, want)
	}
	*a.act = topbarAction{}
	a.click(t, a.spot(t, "sessions"))
	if !a.act.sessions {
		t.Error("Agents left the rail with the extensions")
	}
}

// One rail button is lit at a time between an extension's screen and each of
// the others, opened in either order, and Agents leaves it.
func TestOneRailButtonIsLitAroundAnExtensionsScreen(t *testing.T) {
	board, other := extensionKey{"x0", "main"}, extensionKey{"x1", "main"}
	actions := map[string]topbarAction{
		"board": {extension: board}, "other": {extension: other}, "pulls": {pulls: true}, "services": {services: true},
		"usage": {usage: true}, "extensions": {extensions: true}, "settings": {settings: true}, "sessions": {sessions: true}, "bots": {bots: true},
	}
	for name, action := range actions {
		if name == "board" {
			continue
		}
		u, _, _ := welcomeRig(t, installedClaude)
		u.sidebar = newSidebar(&u.root)
		u.model.projects, u.model.activeProject = []backend.Project{{ID: "p", Name: "lich"}}, "p"
		u.extension = newExtensionScreen(&u.model.extensions, &u.root, func(string, extension.Message) {})
		u.pulls = newPullsScreen(newPullsStore(u.ctx, u.client, u.model.forges, func() {}), &u.root)
		u.usageView = newUsageScreen(&u.root, u.ctx, func(context.Context, api.UsageReportOptions) (api.UsageReport, error) {
			return api.UsageReport{}, nil
		}, func() {})
		u.caption.Store(&captionLayout{})
		lit := func(step, want string) {
			t.Helper()
			f := u.topbarFrame(C{}, stageView{hasConsole: u.model.projectScreenShown()}, 0)
			var on []string
			for button, is := range map[string]bool{"sessions": f.agents && !f.bots, "bots": f.agents && f.bots, "pulls": f.pulls, "services": f.servicesOpen, "usage": f.usage,
				"extensions": f.extensionsOpen, "settings": f.settings, "board": f.extension == board, "other": f.extension == other} {
				if is {
					on = append(on, button)
				}
			}
			if !slices.Equal(on, []string{want}) {
				t.Errorf("%s, %s: lit %v, want %s alone", name, step, on, want)
			}
		}
		u.applyTopbar(action)
		lit("alone", name)
		u.applyTopbar(actions["board"])
		lit("then the extension", "board")
		u.applyTopbar(action)
		lit("then back", name)
	}
}

func TestAClickOnTheOpenExtensionsButtonClosesIt(t *testing.T) {
	u, _, _ := welcomeRig(t, installedClaude)
	u.extension = newExtensionScreen(&u.model.extensions, &u.root, func(string, extension.Message) {})
	u.pulls, u.usageView = new(pullsScreen), new(usageScreen)
	click := topbarAction{extension: extensionKey{"x0", "main"}}
	u.applyTopbar(click)
	if !u.extension.open {
		t.Fatal("the first click opened nothing")
	}
	u.applyTopbar(click)
	if u.extension.open {
		t.Error("the second click left the screen open")
	}
}
