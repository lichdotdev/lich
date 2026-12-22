package main

import (
	"image"
	"maps"
	"slices"
	"sort"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// tabButtonsOf are the centres of the dock's tabs, left to right: the
// clickables in its header as tall as a tab, which the actions are not, each
// once: the semantic tree lists a button twice, under the tooltip's trigger
// and its own.
func tabButtonsOf(r *frameRig) []f32.Point {
	strip := image.Rect(rigWindow.X/2, 0, rigWindow.X, 60)
	var found []image.Rectangle
	for _, n := range r.nodes() {
		if b := n.Desc.Bounds; n.Desc.Gestures&input.ClickGesture != 0 && b.In(strip) && b.Dy() == int(ui.BarButtonSize) && !slices.Contains(found, b) {
			found = append(found, b)
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].Min.X < found[j].Min.X })
	out := make([]f32.Point, len(found))
	for i, b := range found {
		out[i] = centre(b)
	}
	return out
}

func TestDockTabButtonOpensItsTabInTheFrameThatTookTheClick(t *testing.T) {
	u, r := stageFrames(t, dockCode)
	r.settle(t)
	if got := len(tabButtonsOf(r)); got != dockBuiltinTabs {
		t.Fatalf("%d tabs in the dock's header, want %d", got, dockBuiltinTabs)
	}
	for i, want := range []dockTab{dockArtifacts, dockBot, dockCode} {
		// The open tab is wider than the others, so each click moves them.
		r.queueClick(tabButtonsOf(r)[int(want)-1])
		r.frame()
		if u.dock.tab != want {
			t.Fatalf("click %d: dock on %v, want %v", i, u.dock.tab, want)
		}
		if got := u.dock.selectedTab(nil); got != int(want)-1 {
			t.Errorf("click %d: header lights tab %d, want %d", i, got, int(want)-1)
		}
	}
}

func TestDockTabButtonNamesItsTabInATooltip(t *testing.T) {
	_, r := stageFrames(t, dockCode)
	r.settle(t)
	artifacts := tabButtonsOf(r)[1]
	name := i18n.T("dock.rightDock.tabArtifacts")
	if r.shows(name) {
		t.Fatalf("%q drawn before the pointer came", name)
	}
	r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: artifacts})
	r.frame()
	r.now = r.now.Add(time.Second)
	r.frame()
	r.settle(t)
	if !r.shows(name) {
		t.Errorf("no tooltip %q over the Artifacts button:\n%s", name, r.drawn())
	}
}

// headerSays is the text in the dock's header, left to right.
func headerSays(r *frameRig) []string {
	strip := image.Rect(rigWindow.X/2, 0, rigWindow.X, 60)
	at := map[string]int{}
	for _, n := range r.nodes() {
		if n.Desc.Label != "" && n.Desc.Bounds.In(strip) {
			at[n.Desc.Label] = n.Desc.Bounds.Min.X
		}
	}
	says := slices.Collect(maps.Keys(at))
	sort.Slice(says, func(i, j int) bool { return at[says[i]] < at[says[j]] })
	return says
}

var changedInput = footerInput{path: "/repo", checkout: "/repo", isGit: true, git: backend.DiffStats{Files: 2, Added: 9, Deleted: 1}}

func TestOpenDockTabSaysItsName(t *testing.T) {
	_, r := stageFrames(t, dockArtifacts)
	r.waitFor(t, i18n.T("dock.artifacts.empty"))
	want := []string{i18n.T("dock.rightDock.tabArtifacts")}
	if got := headerSays(r); !slices.Equal(got, want) {
		t.Errorf("the header says %q, want %q", got, want)
	}
}

func TestOpenDockTabDropsTheCountBeforeItsName(t *testing.T) {
	spec := dockTabSpec{glyph: icDockArtifacts, label: "Artifacts", count: 2}
	says := func(width int) []string {
		r := newFrameRig(rigWindow, func(gtx C, th *ui.Theme) {
			gtx.Constraints = layout.Constraints{Max: image.Pt(width, rigWindow.Y)}
			if d := openDockTab(gtx, th, new(dockTabButton), spec); d.Size.X > width {
				t.Errorf("a tab %dpx wide in %dpx", d.Size.X, width)
			}
		})
		r.frame()
		var out []string
		for _, n := range r.nodes() {
			if n.Desc.Label != "" && !slices.Contains(out, n.Desc.Label) {
				out = append(out, n.Desc.Label)
			}
		}
		return out
	}
	for _, c := range []struct {
		width int
		want  []string
	}{
		{300, []string{"Artifacts", "2"}},
		{int(dockTabOpenMin) - 20, []string{"Artifacts"}},
	} {
		if got := says(c.width); !slices.Equal(got, c.want) {
			t.Errorf("in %dpx the tab says %q, want %q", c.width, got, c.want)
		}
	}
}
