package main

import (
	"fmt"
	"image"
	"image/color"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// wantIslands fails unless the last frame draws two islands side by side, the
// first left wide: a gutter of bare canvas that takes no click, the corners of
// both rounded, and a line on their edges only where edge says so.
func wantIslands(t *testing.T, r *frameRig, left int, edge bool) {
	t.Helper()
	th, img := r.theme, renderRig(t, r)
	w, h := r.size.X, r.size.Y
	gap := int(gutter)
	// inkNear wraps at white, which the light islands are.
	near := func(a, b uint8) bool { return max(a, b)-min(a, b) <= 3 }
	same := func(x, y int, want color.NRGBA) bool {
		got := img.RGBAAt(x, y)
		return near(got.R, want.R) && near(got.G, want.G) && near(got.B, want.B)
	}
	is := func(x, y int, want color.NRGBA, what string) {
		t.Helper()
		if got := img.RGBAAt(x, y); !same(x, y, want) {
			t.Errorf("%s at %d,%d is %v, want %v", what, x, y, got, want)
		}
	}
	for x := left; x < left+gap; x++ {
		for y := range h {
			if !same(x, y, th.Canvas) {
				is(x, y, th.Canvas, "the gutter")
				return
			}
		}
		// The root takes the whole window's clicks; nothing smaller may.
		if at, ok := r.smallestClickAt(image.Pt(x, h/2)); ok && at.Size() != r.size {
			t.Errorf("x %d of the gutter takes a click: %v", x, at)
		}
	}
	for _, x := range []int{0, left - 1, left + gap, w - 1} {
		is(x, 0, th.Canvas, "a top corner")
		is(x, h-1, th.Canvas, "a bottom corner")
	}
	side := th.Sidebar
	if edge {
		side = ui.Over(th.Sidebar, th.Border)
	}
	for _, x := range []int{0, left - 1, left + gap, w - 1} {
		is(x, h*3/4, side, "an island's side")
	}
}

// lookIn sets the rig's theme: a palette, and with blend an island the canvas
// swallows.
func lookIn(r *frameRig, p ui.Palette, blend bool) {
	r.theme.Palette, r.theme.Surface = p, p.Sidebar
	if blend {
		r.theme.Canvas = p.Sidebar
	}
	r.ground = r.theme.Canvas
}

var islandLooks = map[string]struct {
	palette ui.Palette
	blend   bool
}{"dark": {ui.Dark, false}, "light": {ui.Light, false}, "a blending theme": {ui.Dark, true}}

// Settings and the Marketplace are their menu and their page, each an island.
func TestSettingsAndTheMarketplaceAreTwoIslands(t *testing.T) {
	for _, section := range []string{sectionProviders, sectionServices, sectionExtensions, sectionThemes} {
		for name, look := range islandLooks {
			t.Run(section+" "+name, func(t *testing.T) {
				_, r := settingsFrames(t, section)
				lookIn(r, look.palette, look.blend)
				r.settle(t)
				writeShot(t, r, "islands-"+section+".png")
				wantIslands(t, r, int(settingsNavWidth), look.blend)
			})
		}
	}
}

func servicesStage(t *testing.T, size image.Point, list ...backend.Service) (*window, *frameRig) {
	t.Helper()
	u, r := stageFrames(t, dockArtifacts)
	r.size = size
	u.services, u.console = newServicesScreen(), newServiceConsole()
	u.git, u.extPanel, u.settings = &gitPanel{}, &extensionPanel{}, &settingsScreen{}
	u.palette, u.worktree = &commandPalette{}, &worktreeDialog{}
	u.model.projects = []backend.Project{{ID: "p", Name: "lich"}}
	u.model.activeProject = "p"
	u.model.services.set("", list)
	u.model.openServices("p")
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			id := u.model.consoleShown()
			v := stageView{hasConsole: true}
			v.console, v.hasService = u.model.services.byID(id)
			if err := u.island(gtx, v, 0, 0); err != nil {
				t.Fatal(err)
			}
			return D{Size: gtx.Constraints.Max}
		})
	}
	return u, r
}

func manyServices(n int) []backend.Service {
	var list []backend.Service
	for i := range n {
		state := api.ServiceStopped
		if i == 0 {
			state = api.ServiceRunning
		}
		if i == 1 {
			state = api.ServiceFailed
		}
		list = append(list, svc(fmt.Sprintf("s%02d", i), "p", state))
	}
	return list
}

// Services is its list and the picked service, each an island.
func TestServicesIsTwoIslands(t *testing.T) {
	for name, look := range islandLooks {
		t.Run(name, func(t *testing.T) {
			_, r := servicesStage(t, image.Pt(1000, 600), svc("web", "p", api.ServiceStopped), svc("worker", "p", api.ServiceFailed))
			lookIn(r, look.palette, look.blend)
			r.settle(t)
			writeShot(t, r, "islands-services.png")
			wantIslands(t, r, int(servicesListWidth), look.blend)
			// It opens on the failed one, whose head is on the right island.
			edit := buttonBox(t, r, i18n.T("sidebar.services.editShort"))
			if edit.Min.X < int(servicesListWidth+gutter) || !r.shows(i18n.T("sidebar.services.failed")) {
				t.Errorf("the failed service's head is not on the right island: %s", r.drawn())
			}
		})
	}
}

// Start all and Stop all stay at the list's foot however long the list is,
// under New service and the title at its head.
func TestTheServicesFootStaysUnderALongList(t *testing.T) {
	const height = 400
	_, r := servicesStage(t, image.Pt(1000, height), manyServices(40)...)
	r.settle(t)
	writeShot(t, r, "islands-services-long.png")
	start := buttonBox(t, r, i18n.T("sidebar.services.startAll"))
	stop := buttonBox(t, r, i18n.T("sidebar.services.stopAll"))
	add := buttonBox(t, r, i18n.T("sidebar.services.newService"))
	edge := int(ui.Space(2))
	if start.Min.X != edge || start.Max.Y != height-edge || stop.Max.Y != height-edge || stop.Max.X > int(servicesListWidth)-edge {
		t.Errorf("Start all at %v, Stop all at %v, want the list island's foot", start, stop)
	}
	if add.Max.X != int(servicesListWidth)-edge || add.Min.Y != edge {
		t.Errorf("New service at %v, want the list island's top right", add)
	}
}

// With no service, and where the list does not fit at its width, the screen is
// one island.
func TestServicesIsOneIslandWithNoServiceOrNoRoom(t *testing.T) {
	split := int(servicesSplitMin)
	for name, c := range map[string]struct {
		width int
		list  []backend.Service
		two   bool
	}{
		"no service":       {1000, nil, false},
		"a narrow stage":   {split - 1, manyServices(2), false},
		"the split's edge": {split, manyServices(2), true},
	} {
		t.Run(name, func(t *testing.T) {
			_, r := servicesStage(t, image.Pt(c.width, 600), c.list...)
			lookIn(r, ui.Dark, false)
			r.settle(t)
			writeShot(t, r, "islands-services-"+name+".png")
			got := renderRig(t, r).RGBAAt(int(servicesListWidth)+2, 0)
			if two := got.R == r.theme.Canvas.R; two != c.two {
				t.Errorf("two islands %v, want %v: %v over the list's edge", two, c.two, got)
			}
		})
	}
}

// In every language New service keeps its width and icon beside a title that
// gives way, and the foot's buttons stay inside the list.
func TestTheServicesListsButtonsFitEveryLanguage(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	for _, l := range i18n.Locales {
		i18n.SetCurrent(l)
		_, r := servicesStage(t, image.Pt(1000, 400), manyServices(2)...)
		r.settle(t)
		add := buttonBox(t, r, i18n.T("sidebar.services.newService"))
		alone := newServicesScreen()
		natural := newFrameRig(image.Pt(1000, 100), func(gtx C, th *ui.Theme) {
			var act sidebarAction
			alone.header(gtx, th, "p", servicesTally{total: 1}, &act)
		})
		natural.frame()
		if want := buttonBox(t, natural, i18n.T("sidebar.services.newService")).Dx(); add.Dx() != want {
			t.Errorf("%s: New service is %d wide, want %d", l, add.Dx(), want)
		}
		stop := buttonBox(t, r, i18n.T("sidebar.services.stopAll"))
		start := buttonBox(t, r, i18n.T("sidebar.services.startAll"))
		if end := int(servicesListWidth - ui.Space(2)); stop.Max.X > end || add.Max.X != end || start.Overlaps(stop) {
			t.Errorf("%s: New service %v, Start all %v, Stop all %v, past %d", l, add, start, stop, end)
		}
	}
}
