package lich

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/gockup"
	"github.com/lichdotdev/gockup/dsl"
)

// TestKitLaysOut draws testdata/kit.gockup with no GPU, and holds it to show
// every component the adapter registers.
func TestKitLaysOut(t *testing.T) {
	builtins := gockup.NewRegistry().Names()
	r := gockup.NewRegistry()
	Register(r)
	file, problems, err := r.Load("testdata/kit.gockup")
	if err != nil || len(problems) > 0 {
		t.Fatalf("load: %v %v", err, problems)
	}

	used := map[string]bool{}
	var walk func(n *dsl.Node)
	walk = func(n *dsl.Node) {
		used[n.Type] = true
		for _, child := range n.Children {
			walk(child)
		}
	}
	session := gockup.NewSession(r)
	for _, screen := range file.Screens {
		walk(screen.Root)
		gtx := layout.Context{Ops: new(op.Ops), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(int(screen.Width), int(screen.Height)))}
		for range 2 {
			gtx.Ops.Reset()
			session.Layout(gtx, screen)
		}
	}
	for _, name := range r.Names() {
		if !used[name] && !slices.Contains(builtins, name) {
			t.Errorf("testdata/kit.gockup does not show %s", name)
		}
	}
}
