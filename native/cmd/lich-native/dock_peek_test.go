package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// collapseButton is the dock header's collapse, left of full screen.
var collapseButton = image.Rect(rigWindow.X-72, 0, rigWindow.X-36, 48)

func TestDockCollapseTakesItOffTheStageInTheFrameAfterTheClick(t *testing.T) {
	u, r := stageFrames(t, dockArtifacts)
	r.waitFor(t, i18n.T("dock.artifacts.empty"))
	r.click(t, r.smallestClickIn(t, collapseButton))
	if !u.dock.collapsed {
		t.Fatal("the click missed collapse")
	}
	r.hover(f32.Pt(100, 300))
	r.settle(t)
	if u.dock.slide.shown != 0 || u.dock.visible() {
		t.Fatalf("still on the stage once collapsed: %v of it out", u.dock.slide.shown)
	}
	if u.dock.tab != dockArtifacts {
		t.Errorf("collapsing closed the dock: on %v", u.dock.tab)
	}
}

// peekDockFrames is the stage row with the dock collapsed on Artifacts, the
// window's right gutter left free beside it as the window leaves it.
func peekDockFrames(t *testing.T) (*window, *frameRig) {
	t.Helper()
	u, r := stageFrames(t, dockArtifacts)
	u.dock.collapsed, u.dock.peek.tab = true, dockArtifacts
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			row := gtx
			row.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X-gtx.Dp(gutter), gtx.Constraints.Max.Y))
			if err := u.stageRow(row, stageView{}); err != nil {
				t.Fatal(err)
			}
			return D{Size: gtx.Constraints.Max}
		})
	}
	return u, r
}

// edgePoint is a point in the window's right gutter, where a pointer thrown
// to the side lands.
var edgePoint = f32.Pt(float32(rigWindow.X-2), 300)

func TestCollapsedDockComesOutFromTheWindowEdge(t *testing.T) {
	u, r := peekDockFrames(t)
	r.settle(t)
	if u.dock.visible() {
		t.Fatal("out before the pointer came to the edge")
	}
	r.hover(edgePoint)
	if !u.dock.peek.shown {
		t.Fatal("still in the moment the pointer touched the window's edge")
	}
	r.waitFor(t, i18n.T("dock.artifacts.empty"))
	r.hover(f32.Pt(100, 300))
	r.now = r.now.Add(peekCloseDelay)
	r.settle(t)
	if u.dock.peek.shown {
		t.Fatal("still out once the pointer left it")
	}
}

func TestDockExpandFromThePeekPutsItBackOnTheStage(t *testing.T) {
	u, r := peekDockFrames(t)
	r.settle(t)
	r.hover(edgePoint)
	r.now = r.now.Add(peekOpenDelay)
	r.waitFor(t, i18n.T("dock.artifacts.empty"))
	r.click(t, r.smallestClickIn(t, image.Rect(rigWindow.X-72-6, 0, rigWindow.X-36-6, 48)))
	if u.dock.collapsed {
		t.Fatal("the click missed expand")
	}
	if u.dock.slide.shown != 1 {
		t.Errorf("slid in from the edge, though it already stands where it lands: share %v", u.dock.slide.shown)
	}
}

func TestCollapsedDockStaysAtTheEdgeWhenTheWindowOpens(t *testing.T) {
	u, r := stageFrames(t, dockClosed)
	u.dock.collapsed = true
	u.dock.restore(dockArtifacts)
	r.settle(t)
	if u.dock.visible() {
		t.Error("the stored tab brought the collapsed dock out at start")
	}
}

func TestBalloonBringsTheCollapsedDockOutAndNeverClosesIt(t *testing.T) {
	d := &dock{collapsed: true}
	d.show(dockArtifacts)
	if !d.showing(dockArtifacts) {
		t.Fatal("the balloon's tab did not bring the collapsed dock out")
	}
	d.show(dockCode)
	if !d.showing(dockCode) {
		t.Fatal("Code did not switch the dock that is out")
	}
	d.show(dockCode)
	if !d.showing(dockCode) {
		t.Fatalf("Code again left the dock on %v", d.tab)
	}
}

func TestBalloonBringsOutTheCollapsedDockItsTabIsHiddenIn(t *testing.T) {
	d := &dock{collapsed: true, tab: dockArtifacts}
	d.show(dockArtifacts)
	if d.tab != dockArtifacts || !d.visible() {
		t.Fatalf("the hidden tab, shown again, closed it: on %v, visible %v", d.tab, d.visible())
	}
}

func TestDockCollapsedIsStored(t *testing.T) {
	_, client := newSidebarBackend(t)
	if got, err := loadDockCollapsed(t.Context(), client); err != nil || got {
		t.Fatalf("unset reads %v, %v; want docked", got, err)
	}
	if err := saveDockCollapsed(t.Context(), client, true); err != nil {
		t.Fatal(err)
	}
	if got, err := loadDockCollapsed(t.Context(), client); err != nil || !got {
		t.Fatalf("stored collapsed reads %v, %v", got, err)
	}
}

func TestDockShownFromElsewhereComesOutOnTheTabItIsHiddenIn(t *testing.T) {
	u, r := peekDockFrames(t)
	r.settle(t)
	u.dock.show(dockArtifacts)
	r.waitFor(t, i18n.T("dock.artifacts.empty"))
	if !u.dock.peek.shown {
		t.Fatal("a path opened in the hidden Code tab left the collapsed dock in")
	}
}

func TestDockComesOutForAPointerThatOnlyCrossesTheEdge(t *testing.T) {
	u, r := peekDockFrames(t)
	r.settle(t)
	// Both moves land in one frame, as a flick past the edge does.
	r.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: edgePoint},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(900, 300)},
	)
	r.frame()
	r.frame()
	if !u.dock.peek.shown {
		t.Fatal("a pointer that crossed the edge brought nothing out")
	}
}

func TestDockStaysOutWhileThePointerIsOutOfTheWindowPastTheEdge(t *testing.T) {
	u, r := peekDockFrames(t)
	r.settle(t)
	r.hover(edgePoint)
	r.router.Queue(pointer.Event{Kind: pointer.Leave, Source: pointer.Mouse, Position: edgePoint})
	r.frame()
	r.now = r.now.Add(time.Minute)
	r.settle(t)
	if !u.dock.peek.shown {
		t.Fatal("went back while the pointer was out of the window past the edge")
	}
	r.hover(f32.Pt(100, 300))
	r.now = r.now.Add(peekCloseDelay)
	r.settle(t)
	if u.dock.peek.shown {
		t.Fatal("still out once the pointer came back onto the stage")
	}
}

func TestDockCollapsedUnderThePointerStaysIn(t *testing.T) {
	u, r := stageFrames(t, dockArtifacts)
	r.waitFor(t, i18n.T("dock.artifacts.empty"))
	r.click(t, r.smallestClickIn(t, collapseButton))
	r.now = r.now.Add(time.Minute)
	r.settle(t)
	if u.dock.visible() {
		t.Fatal("came straight back out under the pointer that collapsed it")
	}
}
