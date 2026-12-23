package main

import (
	"fmt"
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

func narrowPages(n int) []api.BrowserTab {
	tabs := []api.BrowserTab{{ID: "p1", Title: "Page1", URL: "https://example.com/one", Front: true}}
	for i := 2; i <= n; i++ {
		tabs = append(tabs, api.BrowserTab{ID: fmt.Sprintf("p%d", i), Title: fmt.Sprintf("Page%d", i)})
	}
	return tabs
}

// narrowAt is where the pane stands in the rig's window: a menu is wider than
// the narrowest pane and opens past its left edge.
const narrowAt = 300

// inPane is the window point of a point of the pane's bar.
func inPane(p f32.Point) f32.Point { return p.Add(f32.Pt(narrowAt, 0)) }

// narrowRig is chromeRig in a pane width wide, with room under the bar for a
// menu to open in.
func narrowRig(t *testing.T, width int, st api.BrowserState) (*browserPaneUI, *frameRig) {
	t.Helper()
	u := &window{browserZoom: defaultZoom, model: newModel(nil, func() {})}
	p := &browserPaneUI{queue: newBrowserQueue(), copied: make(chan string, 1), notes: newBrowserNotes()}
	u.browserPanes = map[string]*browserPaneUI{"s": p}
	rig := newFrameRig(image.Pt(narrowAt+width, 700), func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			head := gtx
			head.Constraints = layout.Exact(image.Pt(width, 44))
			defer op.Offset(image.Pt(narrowAt, 0)).Push(gtx.Ops).Pop()
			u.browserBar(head, p, "s", st, true)
			return D{Size: gtx.Constraints.Max}
		})
	})
	rig.settle(t)
	return p, rig
}

// dots is the middle of the ⋯ button of a bar with no other control, and of
// one with the pane's four.
func dots(width int) f32.Point       { return inPane(f32.Pt(float32(width-8-14), 22)) }
func dotsOfFour(width int) f32.Point { return inPane(f32.Pt(float32(width-8-4*28+14), 22)) }

func TestTheNarrowBarKeepsItsPlaceAsPagesOpen(t *testing.T) {
	for _, width := range []int{342, 447, 448} {
		one, _ := narrowRig(t, width, api.BrowserState{Open: true, Tabs: narrowPages(1)})
		seven, rig := narrowRig(t, width, api.BrowserState{Open: true, Tabs: narrowPages(7)})
		if one.tabs.newAt != seven.tabs.newAt {
			t.Errorf("%d wide: the plus is at %v with one page, %v with seven", width, one.tabs.newAt, seven.tabs.newAt)
		}
		if got := seven.tabs.at["p1"].Dx(); got < 120 {
			t.Errorf("%d wide, seven pages: the front capsule is %d wide, want 120 or more", width, got)
		}
		if at := seven.tabs.closeAt["p1"]; at.Empty() {
			t.Errorf("%d wide: the front page has no close button", width)
		}
		rig.click(t, dotsOfFour(width))
		if !seven.menu.panel.Opened() {
			t.Errorf("%d wide: ⋯ is not where it stands with one page", width)
		}
		if got, want := rig.shows("Back"), width < 448; got != want {
			t.Errorf("%d wide: Back in the menu is %v, want %v", width, got, want)
		}
		if rig.shows("Minimize") {
			t.Errorf("%d wide: the pane's controls are in the menu and on the bar", width)
		}
	}
}

func TestEveryPageIsReachableAndClosableByMouseIn150(t *testing.T) {
	p, rig := narrowRig(t, 150, api.BrowserState{Open: true, Tabs: narrowPages(3)})
	if p.tabs.closeAt["p1"].Empty() {
		t.Fatal("the front page has no close button")
	}
	rig.click(t, inPane(middle(p.tabs.closeAt["p1"])))
	if n := len(p.queue.calls); n != 1 {
		t.Fatalf("the capsule's × sent %d calls, want the close", n)
	}
	rig.click(t, dots(150))
	rig.play(30) // past the panel's animation in
	for _, want := range []string{"Page2", "Page3", "New tab", "Back", "Forward", "Reload", "Zoom this pane", "Minimize", "Close the browser"} {
		if !rig.shows(want) {
			t.Fatalf("the menu has no %q:\n%s", want, rig.drawn())
		}
	}
	row := rig.at(t, "Page2")
	rig.hover(row)
	closer := p.tabs.close["p2"]
	box := labelBox(t, rig, "Page2")
	// The × is the row's last 16, 8 in from the menu's row.
	at := row
	for x := float32(box.Max.X + 14); x > row.X && !closer.Hovered(); x -= 2 {
		at.X = x
		rig.hover(at)
		rig.frames(1)
	}
	if !closer.Hovered() {
		t.Fatal("no × on the hovered row")
	}
	calls := len(p.queue.calls)
	rig.click(t, at)
	if n := len(p.queue.calls); n != calls+1 {
		t.Fatalf("the row's × sent %d calls, want one", n-calls)
	}
	rig.click(t, rig.at(t, "Page3"))
	if n := len(p.queue.calls); n != calls+2 || p.menu.panel.Opened() {
		t.Fatalf("a page's row sent %d calls, menu open %v: want one select and the menu shut", n-calls-1, p.menu.panel.Opened())
	}
}

func tabTo(t *testing.T, rig *frameRig, tag event.Tag) {
	t.Helper()
	for range 40 {
		if rig.router.Source().Focused(tag) {
			return
		}
		// What the window does with a Tab nothing took.
		rig.router.MoveFocus(key.FocusForward)
		rig.frames(2)
	}
	t.Fatal("Tab never reached it")
}

func TestEveryPageIsReachableAndClosableByKeyboardIn150(t *testing.T) {
	p, rig := narrowRig(t, 150, api.BrowserState{Open: true, Tabs: narrowPages(3)})
	tabTo(t, rig, &p.menu.button.Click.Clickable)
	rig.press(key.NameReturn)
	rig.frames(2)
	if !p.menu.panel.Opened() {
		t.Fatal("Enter on ⋯ opened nothing")
	}
	pick, closer, _ := p.tabs.widgets("p2")
	tabTo(t, rig, &pick.Clickable)
	tabTo(t, rig, &closer.Clickable)
	rig.press(key.NameReturn)
	rig.frames(2)
	if n := len(p.queue.calls); n != 1 {
		t.Fatalf("Enter on the row's × sent %d calls, want the close", n)
	}
	pick3, _, _ := p.tabs.widgets("p3")
	tabTo(t, rig, &pick3.Clickable)
	rig.press(key.NameReturn)
	rig.frames(2)
	if n := len(p.queue.calls); n != 2 {
		t.Fatalf("Enter on a page's row sent %d calls, want the select", n-1)
	}
}

func TestPagesWithNoTileAreBehindACounter(t *testing.T) {
	p, rig := narrowRig(t, 342, api.BrowserState{Open: true, Tabs: narrowPages(7)})
	if rig.shows("Page7") {
		t.Fatal("a hidden page is on the bar")
	}
	rig.click(t, rig.at(t, "6"))
	if !rig.shows("Page7") {
		t.Fatalf("the counter lists no hidden page:\n%s", rig.drawn())
	}
	rig.click(t, rig.at(t, "Page7"))
	if n := len(p.queue.calls); n != 1 || rig.shows("Page7") {
		t.Fatalf("a listed page sent %d calls, still listed %v", n, rig.shows("Page7"))
	}
}

func TestANarrowCapsuleDropsWhatStandsBesideItsTitle(t *testing.T) {
	st := api.BrowserState{Open: true, URL: "https://example.com/one", KeepsLogins: true, Tabs: narrowPages(1)}
	_, wide := narrowRig(t, 700, st)
	if !wide.shows("example.com/one") {
		t.Fatalf("a wide capsule shows no address:\n%s", wide.drawn())
	}
	p, rig := narrowRig(t, 342, st)
	if rig.shows("example.com/one") {
		t.Errorf("a capsule %d wide still shows the address", p.tabs.at["p1"].Dx())
	}
	rig.click(t, inPane(middle(p.tabs.at["p1"])))
	rig.frames(2)
	if !rig.router.Source().Focused(&p.url) {
		t.Error("a click on the narrow capsule opens no address")
	}
}

// The menu's groups stand apart by space alone, 8 between two 26 rows.
func TestTheBrowserMenuPartsItsGroupsBySpace(t *testing.T) {
	_, rig := narrowRig(t, 150, api.BrowserState{Open: true, Tabs: narrowPages(2)})
	rig.click(t, dots(150))
	rig.play(30)
	if got := labelBox(t, rig, "Zoom this pane").Min.Y - labelBox(t, rig, "Open DevTools").Min.Y; got != 26+8 {
		t.Errorf("Zoom this pane is %d under Open DevTools, want a row and 8", got)
	}
}
