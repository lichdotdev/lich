package main

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The Services button is the app rail's fourth while a project is on screen,
// and a click on it asks for the screen.
func TestTheRailsServicesButtonOpensTheScreen(t *testing.T) {
	f := topbarFrame{project: true, services: servicesTally{up: 1, total: 2}}
	bar := newTopbar(&ui.Root{})
	var act topbarAction
	r := newFrameRig(image.Pt(400, 600), func(gtx C, th *ui.Theme) {
		var a topbarAction
		bar.rail(gtx, th, f, &a)
		if a.services {
			act = a
		}
	})
	r.frame()
	// The rig draws at one pixel a dp.
	row := float32(ui.RowHeight + appRailGap)
	r.click(t, f32.Pt(float32(appRailWidth)/2, float32(topbarHeight+appRailPad)+3*row+float32(ui.RowHeight)/2))
	if !act.services {
		t.Error("a click on the Services button asked for nothing")
	}
}

// A service's row reads its name, command and address; a click on it shows
// its console and a click on the address opens it.
func TestAServicesRowShowsItsCommandAndOpensItsAddress(t *testing.T) {
	s := newServicesScreen()
	web := svc("web", "p", api.ServiceRunning)
	web.Command, web.URL = "pnpm dev", "http://localhost:5173/"
	worker := svc("worker", "p", api.ServiceStopped)
	worker.Command = "go run ./cmd/worker"
	var act sidebarAction
	var opened string
	r := newFrameRig(image.Pt(320, 200), func(gtx C, th *ui.Theme) {
		s.rowList(gtx, th, &ui.Root{}, []backend.Service{web, worker}, "web", func(u string) { opened = u }, &act)
	})
	r.frame()
	writeShot(t, r, "services-rows.png")
	for _, want := range []string{"web", "pnpm dev", "localhost:5173", "worker", "go run ./cmd/worker"} {
		if !r.shows(want) {
			t.Errorf("the list does not show %q: %s", want, r.drawn())
		}
	}
	r.click(t, r.at(t, "localhost:5173"))
	if opened != web.URL || act.service.op != serviceNone {
		t.Errorf("the address opened %q and asked %+v", opened, act.service)
	}
	r.click(t, r.at(t, "worker"))
	if act.service != (serviceRequest{op: serviceShow, id: "worker"}) {
		t.Errorf("a click on worker asked %+v", act.service)
	}
}

// The screen opens on the console it showed last when that service is the
// project's, else on the project's first; showing the project again closes
// it.
func TestTheServicesScreenOpensOnAServiceOfTheProject(t *testing.T) {
	m := newTestModel(nil)
	m.services.set("", []backend.Service{svc("web", "p", api.ServiceRunning), svc("db", "p", api.ServiceStopped), svc("other", "q", api.ServiceStopped)})
	m.openServices("p")
	if !m.servicesShown() || m.consoleShown() != "web" {
		t.Fatalf("opened %v on %q, want web", m.servicesShown(), m.consoleShown())
	}
	m.openConsole("db")
	m.closeServices()
	if m.consoleShown() != "" {
		t.Errorf("a closed screen still shows %q", m.consoleShown())
	}
	m.openServices("p")
	if m.consoleShown() != "db" {
		t.Errorf("reopened on %q, want db, the one it showed last", m.consoleShown())
	}
	m.openConsole("other")
	m.openServices("p")
	if m.consoleShown() != "web" {
		t.Errorf("opened on %q, another project's service", m.consoleShown())
	}
	m.setActiveProject("p")
	if m.servicesShown() {
		t.Error("putting the project back on screen left the Services screen on the stage")
	}
}

// A project with no service shows what one is and offers New service.
func TestTheServicesScreenOfAProjectWithNone(t *testing.T) {
	s := newServicesScreen()
	var act sidebarAction
	r := newFrameRig(image.Pt(640, 300), func(gtx C, th *ui.Theme) { s.empty(gtx, th, "p", &act) })
	r.frame()
	writeShot(t, r, "services-empty.png")
	if !r.shows(i18n.T("sidebar.services.screen.emptyTitle")) {
		t.Fatalf("the empty screen drew %s", r.drawn())
	}
	r.click(t, r.at(t, i18n.T("sidebar.services.newService")))
	if act.service != (serviceRequest{op: serviceAdd, project: "p"}) {
		t.Errorf("New service asked %+v", act.service)
	}
}

// With no service, New service is the empty screen's button alone.
func TestTheServicesHeaderLeavesNewServiceToTheEmptyScreen(t *testing.T) {
	label := i18n.T("sidebar.services.newService")
	for total, want := range map[int]bool{0: false, 1: true} {
		s := newServicesScreen()
		var act sidebarAction
		r := newFrameRig(image.Pt(640, 100), func(gtx C, th *ui.Theme) {
			s.header(gtx, th, "p", servicesTally{total: total}, &act)
		})
		r.frame()
		if r.shows(label) != want {
			t.Errorf("with %d services the header draws %s", total, r.drawn())
		}
	}
}

// Under the pointer the … takes the readout's place, and leaves the address.
func TestAHoveredServicesRowSwapsItsReadoutForItsMenu(t *testing.T) {
	s := newServicesScreen()
	web := svc("web", "p", api.ServiceFailed)
	code := 1
	web.ExitCode, web.URL = &code, "http://localhost:5173/"
	var act sidebarAction
	r := newFrameRig(image.Pt(320, 100), func(gtx C, th *ui.Theme) {
		s.rowList(gtx, th, new(ui.Root), []backend.Service{web}, "", func(string) {}, &act)
	})
	r.frame()
	if !r.shows("exit 1") {
		t.Fatalf("a failed row at rest draws %s", r.drawn())
	}
	r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: r.at(t, "web")})
	r.frame()
	r.frame()
	if r.shows("exit 1") || !r.shows("localhost:5173") {
		t.Errorf("a hovered row draws %s", r.drawn())
	}
}

// In every language the Ctrl+C hint is whole or absent, and the buttons keep
// their width on the narrow window's console, whatever the name and state ask.
func TestTheConsoleBarCutsNeitherItsHintNorItsButtons(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	const wide, narrow = 900, 300
	for _, l := range i18n.Locales {
		i18n.SetCurrent(l)
		hint := i18n.T("sidebar.services.console.ctrlC")
		for _, state := range []string{api.ServiceRunning, api.ServiceStopped} {
			buttons := map[int][]int{}
			for _, width := range []int{wide, narrow} {
				u := &window{model: newTestModel(nil), console: newServiceConsole()}
				r := newFrameRig(image.Pt(width, 60), func(gtx C, th *ui.Theme) {
					u.consoleBar(gtx, th, svc("a-storybook-with-a-long-name", "p", state))
				})
				r.frame()
				if running := state == api.ServiceRunning; r.shows(hint) != (running && width == wide) {
					t.Errorf("%s %s at %d: the bar draws %s", l, state, width, r.drawn())
				}
				for _, n := range r.nodes() {
					if n.Desc.Class == semantic.Button {
						buttons[width] = append(buttons[width], n.Desc.Bounds.Dx())
					}
				}
			}
			slices.Sort(buttons[wide])
			slices.Sort(buttons[narrow])
			if len(buttons[wide]) == 0 || !slices.Equal(buttons[wide], buttons[narrow]) {
				t.Errorf("%s %s: buttons %v wide, %v narrow", l, state, buttons[wide], buttons[narrow])
			}
		}
	}
}

// The terminal is not zoomed, so its own padding is taken off at its scale and
// its text stays on the bar's column at any zoom.
func TestTheConsolesTextStaysOnTheBarsColumnWhenZoomed(t *testing.T) {
	unzoomed := unit.Metric{PxPerDp: 1, PxPerSp: 1}
	for _, zoom := range []float32{0.75, 1, 1.5, 2} {
		gtx := C{Metric: unit.Metric{PxPerDp: zoom, PxPerSp: zoom}}
		if got, want := consoleLead(gtx, unzoomed)+unzoomed.Dp(terminalPadding.Left), gtx.Dp(consolePadX); got != want {
			t.Errorf("zoom %v: the text starts at %d, the bar's at %d", zoom, got, want)
		}
	}
}

// The state's dot keeps its room: the name yields before the buttons reach it.
func TestTheConsoleBarsDotIsNeverUnderItsButtons(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	for _, l := range i18n.Locales {
		i18n.SetCurrent(l)
		for _, state := range []string{api.ServiceRunning, api.ServiceStopped, api.ServiceFailed} {
			for _, name := range []string{"web", "a-storybook-with-a-long-name"} {
				for _, width := range []int{260, 300, 420, 900} {
					u := &window{model: newTestModel(nil), console: newServiceConsole()}
					r := newFrameRig(image.Pt(width, 60), func(gtx C, th *ui.Theme) {
						u.consoleBar(gtx, th, svc(name, "p", state))
					})
					r.frame()
					var dot image.Rectangle
					button := width
					for _, n := range r.nodes() {
						if n.Desc.Description != "" {
							dot = n.Desc.Bounds
						}
						if n.Desc.Class == semantic.Button {
							button = min(button, n.Desc.Bounds.Min.X)
						}
					}
					if dot.Empty() || dot.Max.X > button {
						t.Errorf("%s %s %q at %d: the dot is at %v, the buttons start at %d", l, state, name, width, dot, button)
					}
				}
			}
		}
	}
}

// A service's console takes its terminal's ground, so its bar reads there under
// an interface of the other palette.
func TestTheConsoleBarReadsOnItsTerminalsGround(t *testing.T) {
	for name, c := range map[string]struct {
		palette ui.Palette
		ground  color.NRGBA
	}{
		"light terminal, dark interface": {ui.Dark, rgb(0xffffff)},
		"dark terminal, light interface": {ui.Light, rgb(0x141414)},
	} {
		u, r := stageFrames(t, dockArtifacts)
		v := svc("web", "p", api.ServiceStopped)
		u.terms.byID[v.Terminal] = &termView{id: v.Terminal, background: c.ground}
		r.draw = func(gtx C, th *ui.Theme) {
			on := *th
			on.Palette, on.Surface = c.palette, c.palette.Sidebar
			u.theme = &on
			if err := u.consolePanel(gtx, v); err != nil {
				t.Fatal(err)
			}
		}
		r.frame()
		img := renderRig(t, r)
		at := r.glyph(t, "web")
		best := 1.0
		for y := at.Y - 8; y < at.Y+8; y++ {
			for x := at.X - 4; x < at.X+24; x++ {
				p := img.RGBAAt(x, y)
				best = max(best, ui.Contrast(color.NRGBA{R: p.R, G: p.G, B: p.B, A: 0xff}, c.ground))
			}
		}
		if best < 4.5 {
			t.Errorf("%s: the service's name reads at %.2f:1, want 4.5", name, best)
		}
	}
}
