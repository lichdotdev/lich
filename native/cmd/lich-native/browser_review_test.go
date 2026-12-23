package main

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The logins key keeps its place under the pointer: the × showing beside it
// moved it out from under, which hid the ×, which brought it back.
func TestTheLoginsKeyStaysUnderThePointer(t *testing.T) {
	u, b := newGateWindow(t)
	go func() {
		for range b.calls {
		}
	}()
	u.model.projects = []backend.Project{{ID: "p", Name: "repo", Sessions: []backend.Session{{ID: "s", Label: "s"}}}}
	u.browserZoom = defaultZoom
	p := &browserPaneUI{queue: newBrowserQueue(), copied: make(chan string, 1), notes: newBrowserNotes()}
	st := api.BrowserState{Open: true, KeepsLogins: true, Tabs: []api.BrowserTab{{ID: "a", Title: "Alpha", Front: true}}}
	r := newFrameRig(image.Pt(700, 44), func(gtx C, th *ui.Theme) {
		u.theme = th
		u.browserBar(gtx, p, "s", st, true)
	})
	r.settle(t)
	key := func() image.Rectangle {
		for _, n := range r.nodes() {
			if d := n.Desc; d.Gestures != 0 && d.Bounds.Dx() == int(browserGlyph) && d.Bounds.Min.X > p.tabs.at["a"].Min.X && d.Bounds.Min.X < p.tabs.newAt.Min.X {
				return d.Bounds
			}
		}
		t.Fatalf("no key in the capsule:\n%s", r.drawn())
		return image.Rectangle{}
	}
	rest := key()
	r.hover(f32.Pt(float32(p.tabs.at["a"].Min.X+40), 22))
	if over := key(); over != rest {
		t.Errorf("the pointer on the capsule moved the key from %v to %v", rest, over)
	}
	r.click(t, centre(rest))
	if s := u.settings; !s.open || s.section != sectionBrowser {
		t.Errorf("a click on the key: Settings open %v on section %q", s.open, s.section)
	}
}

func TestEscLeavesTheAddressForThePage(t *testing.T) {
	u := &window{browserZoom: defaultZoom}
	p := &browserPaneUI{queue: newBrowserQueue(), copied: make(chan string, 1), notes: newBrowserNotes()}
	st := api.BrowserState{Open: true, URL: "https://erp.example/lotes", Tabs: []api.BrowserTab{{ID: "a", Title: "Alpha", URL: "https://erp.example/lotes", Front: true}}}
	rig := newFrameRig(image.Pt(700, 100), func(gtx C, th *ui.Theme) {
		u.theme = th
		head := gtx
		head.Constraints = layout.Exact(image.Pt(700, 44))
		u.browserBar(head, p, "s", st, true)
		// The page under the bar, which takes the keys back.
		defer clip.Rect{Min: image.Pt(0, 44), Max: image.Pt(700, 100)}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		gtx.Event(key.FocusFilter{Target: &p.tag})
	})
	rig.settle(t)
	rig.click(t, middle(p.tabs.at["a"]))
	rig.frames(2)
	if !rig.router.Source().Focused(&p.url) {
		t.Fatal("a click on the front capsule did not take the keys to the address")
	}
	p.url.SetText("half typed")
	rig.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	rig.frames(3)
	if src := rig.router.Source(); src.Focused(&p.url) || !src.Focused(&p.tag) {
		t.Errorf("after Esc the keys are on the address %v, on the page %v", src.Focused(&p.url), src.Focused(&p.tag))
	}
	if got := p.url.Text(); got != "erp.example/lotes" {
		t.Errorf("after Esc the address reads %q, want the page's", got)
	}
}

// In the dock at its narrowest the page is 304 wide.
func TestTheNotePopoverStaysInsideANarrowPage(t *testing.T) {
	u := &window{browserZoom: defaultZoom}
	p := &browserPaneUI{queue: newBrowserQueue(), notes: newBrowserNotes()}
	p.notes.picking = true
	p.notes.openNote(api.BrowserElement{Label: "h1", Selector: "h1", Box: api.BrowserRect{X: 10, Y: 10, W: 100, H: 20}}, -1)
	rig := newFrameRig(image.Pt(304, 600), func(gtx C, th *ui.Theme) {
		u.theme = th
		p.notes.cuts = p.notes.cuts[:0]
		u.notesOverlay(gtx, p, "s", "")
	})
	rig.settle(t)
	var box image.Rectangle
	for _, cut := range p.notes.cuts {
		box = box.Union(cut)
	}
	if box.Empty() || box.Min.X < 8 || box.Max.X > 304-8 {
		t.Errorf("the popover is at %v in a page 304 wide, want it 8 or more inside", box)
	}
}

func TestALongTitleLeavesTheAddressHalfTheCapsule(t *testing.T) {
	long := "A title that goes on and on, well past anything the capsule of a tab could ever hold on one line"
	u := &window{browserZoom: defaultZoom}
	p := &browserPaneUI{queue: newBrowserQueue(), copied: make(chan string, 1), notes: newBrowserNotes()}
	st := api.BrowserState{Open: true, URL: "https://erp.example/lotes", Tabs: []api.BrowserTab{{ID: "a", Title: long, URL: "https://erp.example/lotes", Front: true}}}
	var own int
	rig := newFrameRig(image.Pt(700, 44), func(gtx C, th *ui.Theme) {
		u.theme = th
		unseen := op.Record(gtx.Ops)
		probe := gtx
		probe.Constraints.Min = image.Point{}
		own = th.Text(ui.TextXS, "erp.example/lotes").Layout(probe).Size.X
		unseen.Stop()
		u.browserBar(gtx, p, "s", st, true)
	})
	rig.settle(t)
	address, capsule := labelBox(t, rig, "erp.example/lotes"), p.tabs.at["a"]
	if address.Dx() < own || address.Max.X > capsule.Max.X {
		t.Errorf("the address is at %v in %v, want its %d in sight", address, capsule, own)
	}
}

// The lit tool's fill is a step over the bar it stands on, the popover's, not
// over the window's ground, which in the dark theme read as the bar itself.
func TestTheLitToolStandsOutOnTheBar(t *testing.T) {
	u := &window{browserZoom: defaultZoom}
	p := &browserPaneUI{queue: newBrowserQueue(), notes: newBrowserNotes()}
	p.notes.picking = true
	size := image.Pt(700, 400)
	var want color.NRGBA
	rig := newFrameRig(size, func(gtx C, th *ui.Theme) {
		u.theme = th
		want = th.On(th.Popover).Lifted()
		p.notes.cuts = p.notes.cuts[:0]
		u.notesDock(gtx, p, "s")
	})
	rig.settle(t)
	var bar image.Rectangle
	for _, cut := range p.notes.cuts {
		bar = bar.Union(cut)
	}
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	if err := win.Frame(&rig.ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	// Just left of the word is the button's own fill.
	label := labelBox(t, rig, i18n.T("layouts.browser.toolSelect"))
	y := (bar.Min.Y + bar.Max.Y) / 2
	if lit := img.RGBAAt(label.Min.X-2, y); lit.R != want.R || lit.G != want.G || lit.B != want.B {
		t.Errorf("the lit tool is %v, want %v, a step over the bar", lit, want)
	}
}
