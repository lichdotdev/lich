package main

import (
	"image"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/font/gofont"
	"gioui.org/io/input"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
)

func TestTabWidthsCutOnlyTheWidestToTheirFloor(t *testing.T) {
	cases := []struct {
		name    string
		room    int
		natural []int
		want    []int
	}{
		{"room to spare", 1000, []int{60, 164, 100}, []int{60, 164, 100}},
		{"widest give way, the short keep theirs", 300, []int{60, 164, 164}, []int{60, 120, 120}},
		{"the floor; the strip scrolls past it", 200, []int{164, 164, 164}, []int{118, 118, 118}},
		{"none", 200, nil, []int{}},
	}
	for _, c := range cases {
		got := tabWidths(c.room, c.natural, 118)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: tabWidths = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSettingsButtonOpensOnGlobalAfterAProjectScope(t *testing.T) {
	u, _ := newGateWindow(t)
	u.applySettingsAction(topbarAction{projectSettings: "p"})
	if u.settings.scope != "p" {
		t.Fatalf("Project settings… opened on scope %q, want p", u.settings.scope)
	}
	u.applySettingsAction(topbarAction{settings: true})
	u.applySettingsAction(topbarAction{settings: true})
	if !u.settings.open || u.settings.scope != "" {
		t.Errorf("the settings button opened on scope %q (open %v), want Global", u.settings.scope, u.settings.open)
	}
}

// The band's bare background is the window's title bar: past the last tab,
// and in the gaps around the brand and the buttons, a press drags the
// window; a tab keeps its own press.
func TestTopbarBareBandDragsTheWindow(t *testing.T) {
	var router input.Router
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1400, 800))}
	th := &ui.Theme{Palette: ui.Dark, Shaper: text.NewShaper(text.WithCollection(gofont.Collection())), Surface: ui.Dark.Canvas}
	bar := newTopbar(&ui.Root{})
	f := topbarFrame{stripX: 240, tabs: []projectTab{{ID: "a", Name: "a"}}, active: "a"}
	bar.layout(gtx, th, f)
	router.Frame(&ops)
	tab := bar.laid[0].rect
	middle := f32.Pt(0, float32(tab.Min.Y+tab.Dy()/2))
	for _, x := range []int{tab.Max.X + 200, gtx.Dp(gutter) / 2} {
		if a, ok := router.ActionAt(f32.Pt(float32(x), middle.Y)); !ok || a != system.ActionMove {
			t.Errorf("a press at x=%d does not drag the window", x)
		}
	}
	if _, ok := router.ActionAt(f32.Pt(float32(tab.Min.X+tab.Dx()/2), middle.Y)); ok {
		t.Error("a press on the tab drags the window")
	}
}
