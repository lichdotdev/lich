package main

import (
	"image"
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/gioterm"
)

// A session whose process could not start (its CLI missing on that machine)
// keeps a card that offers the start again, as one whose process exited does,
// and the start asked for then spawns it: the card is not left with a terminal
// nothing runs behind and no way to start one.
func TestAFailedStartOffersTheStartAgain(t *testing.T) {
	for _, kind := range []string{"claude", "codex", "opencode", "shell"} {
		t.Run(kind, func(t *testing.T) {
			u, b := newGateWindow(t)
			u.terms.renderer, u.terms.family, u.terms.size = gioterm.RenderRows, "monospace", 14
			u.terms.invalidate = func() {}
			u.terms.toaster = &u.toaster
			s := backend.Session{ID: "s1", Label: "Agent", Kind: kind}
			u.model.projects = []backend.Project{{ID: "p", Path: "/repo", Sessions: []backend.Session{s}}}
			sv := sessionView{Session: s, projectID: "p", path: "/repo"}
			b.failing.Store("terminal.Start", true)

			gtx := layout.Context{Ops: new(op.Ops), Constraints: layout.Exact(image.Pt(800, 600)),
				Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
			u.terms.unzoomed = gtx.Metric
			if _, err := u.terms.show(u.ctx, gtx, sv, ""); err != nil {
				t.Fatal(err)
			}
			b.await(t, "terminal.Start")
			u.syncExitToasts("s1")
			if !u.toaster.Live(exitToastID("s1")) {
				t.Fatal("a session whose start failed offers no way to start it again")
			}

			b.failing.Delete("terminal.Start")
			if !u.terms.restart(u.ctx, sv, "") {
				t.Fatal("the start asked for again reported a failure")
			}
			if args := b.await(t, "terminal.Start"); !strings.Contains(args, `"kind":"`+kind+`"`) {
				t.Errorf("Start %s, want kind %q", args, kind)
			}
			u.syncExitToasts("s1")
			if u.toaster.Live(exitToastID("s1")) {
				t.Error("the toast stayed over a card whose process runs")
			}
		})
	}
}
