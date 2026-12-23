package main

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

// A page pane is islands: a bar 44 high whatever is open in it, a gutter, and
// the page under it on the pane's own edges. Nothing in the bar moves or grows
// when another page opens.
func TestPageChromeKeepsItsPlaceAsPagesOpen(t *testing.T) {
	front := api.BrowserTab{ID: "a", Title: "Alpha", Front: true}
	size := image.Pt(700, 400)
	draw := func(tabs ...api.BrowserTab) (*browserPaneUI, image.Rectangle) {
		u := &window{browserZoom: defaultZoom}
		p := &browserPaneUI{queue: newBrowserQueue(), copied: make(chan string, 1), notes: newBrowserNotes()}
		var page image.Rectangle
		rig := newFrameRig(size, func(gtx C, th *ui.Theme) {
			u.theme = th
			var bar int
			bar, page = browserChrome(gtx, size)
			head := gtx
			head.Constraints = layout.Exact(image.Pt(size.X, bar))
			u.browserBar(head, p, "s", api.BrowserState{Open: true, Tabs: tabs}, true)
		})
		rig.settle(t)
		return p, page
	}

	one, page := draw(front)
	if want := image.Rect(0, 50, size.X, size.Y); page != want {
		t.Errorf("the page is at %v, want %v", page, want)
	}
	// The pages island starts past navigation and a gutter, its content 8 in.
	if got, want := one.tabs.at["a"].Min, image.Pt(100+6+8, 8); got != want {
		t.Errorf("the front page's capsule starts at %v, want %v", got, want)
	}
	if got := one.tabs.at["a"].Dy(); got != 28 {
		t.Errorf("the capsule is %d high, want 28", got)
	}
	three, moved := draw(front, api.BrowserTab{ID: "b"}, api.BrowserTab{ID: "c"})
	if moved != page || three.tabs.newAt != one.tabs.newAt || three.tabs.at["a"].Min != one.tabs.at["a"].Min {
		t.Errorf("two more pages moved something: page %v, plus %v, capsule %v", moved, three.tabs.newAt, three.tabs.at["a"])
	}
	if got := three.tabs.at["b"].Size(); got != image.Pt(28, 28) {
		t.Errorf("a page behind is %v, want a 28 square", got)
	}
}

// The bar's islands never cross, and which stand follows the pane's width:
// navigation from 448, the pane's four controls from 342, the ⋯ alone under it.
func TestTheBarsBandsFollowThePaneWidth(t *testing.T) {
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	for width := 140; width <= 500; width++ {
		nav, pages, win := browserIslands(gtx, width)
		if win.Max.X != width || pages.Empty() || nav.Overlaps(win) || pages.Overlaps(win) || pages.Overlaps(nav) {
			t.Fatalf("%d wide: nav %v, pages %v, win %v", width, nav, pages, win)
		}
		if got, want := !nav.Empty(), width >= 448; got != want {
			t.Fatalf("%d wide: navigation on the bar is %v", width, got)
		}
		if got, want := win.Dx(), map[bool]int{true: 128, false: 44}[width >= 342]; got != want {
			t.Fatalf("%d wide: the controls' island is %d wide, want %d", width, got, want)
		}
	}
}

// Tiles keep their 28: the pages that do not fit are left to the counter, and
// the capsule keeps its least width.
func TestTabShareKeepsTheCapsule(t *testing.T) {
	const width, side, gap, capMin, counter = 192, 28, 4, 120, 33
	for n := 1; n <= 10; n++ {
		capsule, tiles := browserTabShare(width, side, gap, capMin, counter, n)
		used := capsule + tiles*(side+gap) + gap + side
		if tiles < n-1 {
			used += counter + gap
		}
		if used > width || capsule < capMin {
			t.Errorf("%d pages: capsule %d, %d tiles, %d of %d used", n, capsule, tiles, used, width)
		}
		if n <= 2 && tiles != n-1 {
			t.Errorf("%d pages: %d tiles with room to spare, want %d", n, tiles, n-1)
		}
	}
}

// The counter's digits move nothing: the plus and the capsule are where they
// were, and the capsule keeps its least width.
func TestTheCounterKeepsItsWidthPastTenPages(t *testing.T) {
	for _, width := range []int{342, 448, 700} {
		one, _ := narrowRig(t, width, api.BrowserState{Open: true, Tabs: narrowPages(1)})
		for _, pages := range []int{10, 11, 101} {
			p, _ := narrowRig(t, width, api.BrowserState{Open: true, Tabs: narrowPages(pages)})
			if p.tabs.newAt != one.tabs.newAt {
				t.Errorf("%d wide, %d pages: the plus is at %v, was at %v", width, pages, p.tabs.newAt, one.tabs.newAt)
			}
			if got := p.tabs.at["p1"].Dx(); got < 120 {
				t.Errorf("%d wide, %d pages: the capsule is %d wide, want 120 or more", width, pages, got)
			}
		}
	}
}
