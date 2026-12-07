package main

import (
	"image"
	"testing"

	"gioui.org/f32"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The Services button stands first among the top bar's buttons while a
// project is on screen, and a click on it asks for the screen.
func TestTheTopBarsServicesButtonOpensTheScreen(t *testing.T) {
	f := topbarFrame{brandWidth: 200, stripX: 240}
	// widthOf is how wide the bar's buttons stand for frame f, drawn on a bar
	// of its own so its clicks stay apart from the bar under test.
	widthOf := func(f topbarFrame) (w int) {
		measured := newTopbar(&ui.Root{})
		newFrameRig(image.Pt(1200, 60), func(gtx C, th *ui.Theme) { w = measured.rightSide(gtx, th, f, new(topbarAction)) }).frame()
		return w
	}
	without := widthOf(f)
	f.project, f.services = true, servicesTally{up: 1, total: 2}
	right := widthOf(f)
	// The rig draws at one pixel a dp.
	button := int(ui.BarButtonSize)
	if grew := right - without; grew <= button {
		t.Fatalf("a project on screen grew the buttons by %dpx, want a %dpx button and its gap", grew, button)
	}
	bar := newTopbar(&ui.Root{})
	var act topbarAction
	r := newFrameRig(image.Pt(1200, 60), func(gtx C, th *ui.Theme) {
		if a := bar.layout(gtx, th, f); a.services {
			act = a
		}
	})
	r.frame()
	r.click(t, f32.Pt(float32(1200-int(gutter)-right+button/2), float32(int(topbarHeight)/2)))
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
