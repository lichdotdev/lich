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

// A row reads its glyph, name and end; a click on it shows its console. The
// command and the address left the row for the pane beside it (contract
// changed: the row showed both, and the address opened from there).
func TestAServicesRowIsItsNameAndItsEnd(t *testing.T) {
	s := newServicesScreen()
	web := svc("web", "p", api.ServiceRunning)
	web.Command, web.URL = "pnpm dev", "http://localhost:5173/"
	worker := svc("worker", "p", api.ServiceStopped)
	worker.Command = "go run ./cmd/worker"
	var act sidebarAction
	r := newFrameRig(image.Pt(240, 200), func(gtx C, th *ui.Theme) {
		s.rowList(gtx, th, &ui.Root{}, []backend.Service{web, worker}, "web", &act)
	})
	r.frame()
	writeShot(t, r, "services-rows.png")
	for _, want := range []string{"web", ":5173", "worker"} {
		if !r.shows(want) {
			t.Errorf("the list does not show %q: %s", want, r.drawn())
		}
	}
	for _, gone := range []string{"pnpm dev", "localhost:5173", "go run ./cmd/worker"} {
		if r.shows(gone) {
			t.Errorf("the list still shows %q", gone)
		}
	}
	if d := r.glyph(t, "worker").Y - r.glyph(t, "web").Y; d != int(ui.RowHeight+ui.Space(0.5)) {
		t.Errorf("the rows are %d apart, want a list row and its gap", d)
	}
	r.click(t, r.at(t, "worker"))
	if act.service != (serviceRequest{op: serviceShow, id: "worker"}) {
		t.Errorf("a click on worker asked %+v", act.service)
	}
}

// The end of a row is the port of a service that is up, its host where the
// address has none, or how it failed. One that is down claims no port.
func TestAServicesRowEndsOnItsPortOrItsFailure(t *testing.T) {
	code := 1
	for _, c := range []struct {
		state, url string
		code       *int
		want       string
	}{
		{api.ServiceRunning, "http://localhost:5173/app", nil, ":5173"},
		{api.ServiceRunning, "https://api.example.test/", nil, "api.example.test"},
		{api.ServiceRunning, "", nil, ""},
		{api.ServiceFailed, "http://localhost:5173/", &code, "exit 1"},
		{api.ServiceFailed, "", nil, "failed"},
		{api.ServiceStopped, "http://localhost:5173/", nil, ""},
	} {
		v := svc("web", "p", c.state)
		v.URL, v.ExitCode = c.url, c.code
		if got := serviceEndText(v); got != c.want {
			t.Errorf("%s %q: ends on %q, want %q", c.state, c.url, got, c.want)
		}
	}
}

// The screen opens on the first failed service when one has failed, whatever
// it showed last; a failure while it is up moves nothing, and a click wins.
func TestTheServicesScreenOpensOnTheFirstFailedService(t *testing.T) {
	list := func(failed ...string) []backend.Service {
		var out []backend.Service
		for _, id := range []string{"web", "api", "worker"} {
			state := api.ServiceRunning
			if slices.Contains(failed, id) {
				state = api.ServiceFailed
			}
			out = append(out, svc(id, "p", state))
		}
		return out
	}
	for name, c := range map[string]struct {
		failed []string
		want   string
	}{
		"none failed": {nil, "api"},
		"one failed":  {[]string{"worker"}, "worker"},
		"two failed":  {[]string{"web", "worker"}, "web"},
	} {
		m := newTestModel(nil)
		m.services.set("", list(c.failed...))
		m.openConsole("api")
		m.closeServices()
		m.openServices("p")
		if got := m.consoleShown(); got != c.want {
			t.Errorf("%s: opened on %q, want %q", name, got, c.want)
		}
	}
	m := newTestModel(nil)
	m.services.set("", list())
	m.openServices("p")
	m.services.set("", list("worker"))
	if got := m.consoleShown(); got != "web" {
		t.Errorf("a failure while the screen is up moved the console to %q", got)
	}
	m.openConsole("api")
	if got := m.consoleShown(); got != "api" {
		t.Errorf("a click shows %q, want api", got)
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

// Under the pointer the … takes the end's place, and its menu no longer
// repeats what a click on the row does.
func TestAHoveredServicesRowSwapsItsEndForItsMenu(t *testing.T) {
	s := newServicesScreen()
	web := svc("web", "p", api.ServiceFailed)
	code := 1
	web.ExitCode = &code
	var act sidebarAction
	r := newFrameRig(image.Pt(240, 100), func(gtx C, th *ui.Theme) {
		s.rowList(gtx, th, new(ui.Root), []backend.Service{web}, "", &act)
	})
	r.frame()
	if !r.shows("exit 1") {
		t.Fatalf("a failed row at rest draws %s", r.drawn())
	}
	r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: r.at(t, "web")})
	r.frame()
	r.frame()
	if r.shows("exit 1") {
		t.Errorf("a hovered row draws %s", r.drawn())
	}
}

// consoleRig draws the head of v's console and runs its clicks.
func consoleRig(width int, v backend.Service) (*window, *frameRig) {
	u := &window{model: newTestModel(nil), console: newServiceConsole()}
	u.model.services.set("", []backend.Service{v})
	return u, headRig(u, width, v)
}

func headRig(u *window, width int, v backend.Service) *frameRig {
	return newFrameRig(image.Pt(width, 200), func(gtx C, th *ui.Theme) {
		u.root.Layout(gtx, func(gtx C) D {
			u.consoleClicks(gtx, v)
			return u.consoleBar(gtx, th, v)
		})
	})
}

// Each state offers its own buttons, the address only while the service runs
// and has printed one.
func TestTheConsoleOffersWhatItsStateAllows(t *testing.T) {
	const url, host = "http://localhost:5173/", "localhost:5173"
	address, edit := host, i18n.T("sidebar.services.editShort")
	start, stop := i18n.T("sidebar.services.start"), i18n.T("sidebar.services.stop")
	restart, force := i18n.T("sidebar.services.restart"), i18n.T("sidebar.services.forceStop")
	for _, c := range []struct {
		state, url string
		want       []string
	}{
		{api.ServiceRunning, url, []string{address, edit, restart, stop}},
		{api.ServiceRunning, "", []string{edit, restart, stop}},
		{api.ServiceStopping, url, []string{edit, force}},
		{api.ServiceFailed, url, []string{edit, start}},
		{api.ServiceStopped, "", []string{edit, start}},
	} {
		v := svc("web", "p", c.state)
		v.URL = c.url
		_, r := consoleRig(900, v)
		r.frame()
		for _, label := range []string{address, edit, start, stop, restart, force} {
			if got, want := r.shows(label), slices.Contains(c.want, label); got != want {
				t.Errorf("%s %q: %q shown %v: %s", c.state, c.url, label, got, r.drawn())
			}
		}
	}
}

// The address opens whole from its button, and Edit reaches a running service.
func TestTheRunningConsoleOpensItsAddressAndEdits(t *testing.T) {
	v := svc("web", "p", api.ServiceRunning)
	v.URL = "http://localhost:5173/app"
	u, b := newGateWindow(t)
	u.console = newServiceConsole()
	u.model.services.set("", []backend.Service{v})
	r := headRig(u, 900, v)
	r.frame()
	r.click(t, r.at(t, "localhost:5173"))
	if args := b.await(t, "system.OpenExternal"); args != `[{"url":"`+v.URL+`"}]` {
		t.Errorf("the button opened %s, want %s", args, v.URL)
	}
	r.click(t, r.at(t, i18n.T("sidebar.services.editShort")))
	if !u.settings.services.open {
		t.Error("Edit on a running service opened no dialog")
	}
}

// How to stop it from the keyboard is Stop's tooltip (contract changed: it
// stood on the bar).
func TestStopsTooltipSaysCtrlCStopsIt(t *testing.T) {
	hint := i18n.T("sidebar.services.console.ctrlC")
	_, r := consoleRig(900, svc("web", "p", api.ServiceRunning))
	r.frame()
	if r.shows(hint) {
		t.Fatalf("the bar still says it: %s", r.drawn())
	}
	r.hover(r.at(t, i18n.T("sidebar.services.stop")))
	r.frames(3)
	if !r.shows(hint) {
		t.Errorf("Stop's tooltip is missing: %s", r.drawn())
	}
}

// The command is one line, cut at the end, whole in its tooltip.
func TestTheConsolesCommandIsWholeInItsTooltip(t *testing.T) {
	v := svc("web", "p", api.ServiceRunning)
	v.Command = "go run ./cmd/api --port 8080 --reload --verbose --config ./configs/development.yaml"
	_, r := consoleRig(400, v)
	r.frame()
	commands := func() (n int) {
		for _, node := range r.nodes() {
			if node.Desc.Label == v.Command {
				n++
			}
		}
		return n
	}
	at := r.at(t, v.Command)
	r.hover(at)
	r.frames(3)
	if commands() != 2 {
		t.Errorf("a cut command's tooltip is missing: %s", r.drawn())
	}
}

// A service that never ran says where its output will show; one that did
// shows the output alone.
func TestANeverRunServiceSaysWhereItsOutputShows(t *testing.T) {
	line := i18n.T("sidebar.services.console.waiting")
	for stoppedAt, want := range map[int64]bool{0: true, 1: false} {
		u, r := stageFrames(t, dockArtifacts)
		v := svc("web", "p", api.ServiceStopped)
		v.StoppedAt = stoppedAt
		u.console = newServiceConsole()
		// Read and still out: the frame asks for no second read.
		u.console.tails[v.ID] = consoleTail{stoppedAt: stoppedAt}
		r.draw = func(gtx C, th *ui.Theme) {
			u.theme = th
			u.root.Layout(gtx, func(gtx C) D {
				if err := u.consolePanel(gtx, v); err != nil {
					t.Fatal(err)
				}
				return D{Size: gtx.Constraints.Max}
			})
		}
		r.frame()
		if r.shows(line) != want {
			t.Errorf("stopped at %d: %s", stoppedAt, r.drawn())
		}
	}
}

// narrowPane is what the drawing's 900-wide window leaves beside the rail and
// the list.
const narrowPane = 600

// In every language the buttons keep their width on a narrow console,
// whatever the name and state ask (contract changed: the bar's Ctrl+C hint is
// Stop's tooltip now, and the address alone gives way, to its icon).
func TestTheConsoleBarCutsNoneOfItsButtons(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	const wide, narrow = 900, narrowPane
	for _, l := range i18n.Locales {
		i18n.SetCurrent(l)
		for _, state := range []string{api.ServiceRunning, api.ServiceStopping, api.ServiceStopped} {
			buttons := map[int][]int{}
			for _, width := range []int{wide, narrow} {
				v := svc("a-storybook-with-a-long-name", "p", state)
				v.URL = "http://localhost:6006/"
				_, r := consoleRig(width, v)
				r.frame()
				address := image.Point{X: -1}
				if state == api.ServiceRunning {
					address = r.glyph(t, "localhost:6006")
				}
				for _, n := range r.nodes() {
					if n.Desc.Class == semantic.Button && !address.In(n.Desc.Bounds) {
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

// With no room for both, the service keeps its name and its address is the
// icon alone, still named by the address.
func TestANarrowConsoleKeepsTheNameAndTheAddresssIcon(t *testing.T) {
	v := svc("storybook-preview-server", "p", api.ServiceRunning)
	v.URL = "http://localhost:6006"
	for width, icon := range map[int]bool{900: false, 420: true} {
		_, r := consoleRig(width, v)
		r.frame()
		b := buttonOf(t, r, "localhost:6006")
		if got := b.Dx() == int(ui.RowHeight); got != icon {
			t.Errorf("at %d the address is %v, icon alone %v", width, b, got)
		}
		// A cut name is as wide as its "…".
		if name := r.boundsOf(t, v.Name); name.Dx() < 40 {
			t.Errorf("at %d the name is cut to %v", width, name)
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
				for _, width := range []int{360, 420, narrowPane, 900} {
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

// A service's well takes its terminal's ground, so what lich writes there reads
// under an interface of the other palette (contract changed: the name moved
// off the well onto the island).
func TestTheWellsLineReadsOnItsTerminalsGround(t *testing.T) {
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
		u.console = newServiceConsole()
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
		at := r.glyph(t, i18n.T("sidebar.services.console.waiting"))
		best := 1.0
		for y := at.Y - 8; y < at.Y+8; y++ {
			for x := at.X - 4; x < at.X+80; x++ {
				p := img.RGBAAt(x, y)
				best = max(best, ui.Contrast(color.NRGBA{R: p.R, G: p.G, B: p.B, A: 0xff}, c.ground))
			}
		}
		if best < 4.5 {
			t.Errorf("%s: the well's line reads at %.2f:1, want 4.5", name, best)
		}
	}
}
