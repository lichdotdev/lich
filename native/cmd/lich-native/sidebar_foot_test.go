package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// fullSidebar is the open sidebar of a project with sessions in and out of
// folders, its services and an account, on a 600px window.
func fullSidebar(t *testing.T) (*sidebar, *model, *frameRig, *sidebarAction) {
	t.Helper()
	_, m, _ := profileFooterRig(t)
	child := backend.Session{ID: "child", Label: "Review the queue", Kind: codexKind, Path: "/wt/queue", OriginSessionID: "queue"}
	m.mu.Lock()
	m.projects[0].Path = "/src/lich"
	m.projects[0].Sessions = []backend.Session{
		{ID: "pin", Label: "Plan the release", Kind: claudeKind, Pinned: true},
		{ID: "lsp", Label: "Fix the LSP hover", Kind: claudeKind, Path: "/wt/lsp-hover"},
		{ID: "queue", Label: "Queue messages", Kind: claudeKind, Path: "/wt/queue"}, child,
		{ID: "docs", Label: "Docs", Kind: "opencode"},
		{ID: "log", Label: "Changelog", Kind: "kiro", Folder: "Release", Color: "green", Path: "/wt/log"},
		{ID: "tr", Label: "Translate", Kind: "antigravity", Folder: "Release", Color: "green"},
		{ID: "later", Label: "Later on", Kind: claudeKind, Folder: "Later"},
	}
	m.active = "lsp"
	m.folds[foldKey("p", folderKey("Later"))] = true
	now := time.Now()
	m.git["/wt/lsp-hover"] = backend.DiffStats{Branch: "fix/lsp", Files: 2, Added: 7, Deleted: 1}
	m.git["/wt/queue"] = backend.DiffStats{Branch: "feat/queue", Files: 3, Added: 120, Deleted: 14}
	m.git["/wt/log"] = backend.DiffStats{Branch: "feat/changelog"}
	m.git["/src/lich"] = backend.DiffStats{Branch: "main"}
	m.base["/wt/lsp-hover"] = &backend.BaseStatus{Base: "origin/main", Behind: 4, Conflicts: []string{"CHANGELOG.md", "native/DESIGN.md"}}
	m.mu.Unlock()
	reportStatus(m, "lsp", statusWaiting)
	reportStatus(m, "queue", statusBusy)
	m.services.set("", []backend.Service{
		{ID: "web", ProjectID: "p", Name: "web", State: api.ServiceRunning, StartedAt: now.Add(-12 * time.Minute).UnixMilli()},
		{ID: "worker", ProjectID: "p", Name: "worker", State: api.ServiceStopped},
	})
	root := new(ui.Root)
	s := newSidebar(root)
	m.quota.seed(profileQuotaKey(m.profiles.provider, personalProfile), []backend.QuotaPlan{quotaPlan(backend.QuotaWindow{Label: "Session", Seconds: 5 * hour, Percent: 72})})
	s.open, s.widthRem = true, 15
	act := new(sidebarAction)
	r := newFrameRig(image.Pt(600, 640), func(gtx C, th *ui.Theme) {
		s.morph.advance(gtx)
		root.Layout(gtx, func(gtx C) D {
			if _, a := s.layout(gtx, th, m, "lsp"); a.service.op != serviceNone {
				*act = a
			}
			return D{Size: gtx.Constraints.Max}
		})
		s.morph.capture(gtx.Ops)
	})
	r.now = now
	drawFrames(r)
	return s, m, r, act
}

// drawFrames draws a few frames: a working session's spinner never goes still,
// so settle would wait for ever.
func drawFrames(r *frameRig) {
	for range 4 {
		r.now = r.now.Add(200 * time.Millisecond)
		r.frame()
	}
}

// The services are one glyph at the end of the foot, and their panel stands
// over the line, as wide as it.
func TestTheSidebarsFootOpensTheServices(t *testing.T) {
	s, _, r, act := fullSidebar(t)
	writeShot(t, r, "sidebar.png")
	if r.shows("web") {
		t.Fatal("a service's row shows with the panel shut")
	}
	r.click(t, f32.Pt(218, 615))
	r.now = r.now.Add(time.Second)
	drawFrames(r)
	writeShot(t, r, "sidebar-services.png")
	if !s.services.panel.Opened() || !r.shows("web") || !r.shows("worker") {
		t.Fatalf("a click on the glyph opened no services: %s", r.drawn())
	}
	if box := s.services.panel.Box(); box.Min.X != 8 || box.Max.X != 232 || box.Max.Y > 601 {
		t.Errorf("the panel stands at %v, want it over the foot from 8 to 232", box)
	}
	r.click(t, r.at(t, "web"))
	if act.service != (serviceRequest{op: serviceShow, id: "web"}) || s.services.panel.Opened() {
		t.Errorf("a click on web asked %+v, panel open %v", act.service, s.services.panel.Opened())
	}
}

// The rail's filter opens the sidebar with the keyboard in the field.
func TestTheRailsFilterOpensTheSidebarOnIt(t *testing.T) {
	s, _, r, _ := fullSidebar(t)
	s.open = false
	drawFrames(r)
	writeShot(t, r, "sidebar-rail.png")
	r.click(t, f32.Pt(25, 562))
	r.now = r.now.Add(time.Second)
	drawFrames(r)
	if !s.open || !s.header.open || !r.router.Source().Focused(&s.header.query) {
		t.Errorf("open %v, filter %v, focused %v: want all", s.open, s.header.open, r.router.Source().Focused(&s.header.query))
	}
	writeShot(t, r, "sidebar-filter.png")
}

// A card's tooltip says where the session works once the pointer rests on it.
func TestACardsTooltipSaysWhereItWorks(t *testing.T) {
	_, _, r, _ := fullSidebar(t)
	for _, c := range []struct {
		card, shot string
		says       []string
	}{
		{"Fix the LSP hover", "sidebar-tip-conflict.png", []string{"Waiting on you", "fix/lsp", "lsp-hover", "+7", "4 commits behind origin/main", "CHANGELOG.md"}},
		{"Queue messages", "sidebar-tip.png", []string{"Working", "feat/queue", "queue", "+120"}},
	} {
		r.hover(r.at(t, c.card))
		r.now = r.now.Add(2 * time.Second)
		drawFrames(r)
		for _, want := range c.says {
			if !r.shows(want) {
				t.Errorf("%s: the tooltip leaves out %q", c.card, want)
			}
		}
		writeShot(t, r, c.shot)
	}
}

// The foot's right edge is the rows' right edge: the account and the
// services stand in one track as wide as a row.
func TestTheSidebarsFootEndsWhereTheRowsEnd(t *testing.T) {
	_, _, r, _ := fullSidebar(t)
	img := renderGrounded(t, r)
	rowY := int(r.at(t, "Fix the LSP hover").Y)
	if row, foot := inkEnd(img, rowY), inkEnd(img, 615); row != foot {
		t.Errorf("the active row ends at x=%d, the foot at x=%d: want one edge", row, foot)
	}
}

// inkEnd is the last x on line y, scanning in from the island's padding, that
// differs from the island.
func inkEnd(img *image.RGBA, y int) int {
	island := img.RGBAAt(236, y)
	for x := 235; x > 0; x-- {
		if img.RGBAAt(x, y) != island {
			return x
		}
	}
	return 0
}
