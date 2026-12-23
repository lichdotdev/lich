package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/internal/webview"
	"github.com/lichdotdev/lich/native/ui"
)

// A native page covers everything outside the box cut for a surface, so the
// surface's line has to stand whole inside it: its first row is the line's own
// color, where a stroke centered on the edge left half of it. The four wear
// the same line, the popover color's own, in both themes.
func TestAFloatingSurfacesLineStandsInsideItsCut(t *testing.T) {
	draws := map[string]func(u *window, p *browserPaneUI, gtx C){
		"dialog": func(u *window, p *browserPaneUI, gtx C) {
			p.dialog.sync(&api.BrowserDialog{Type: "confirm", Message: "Delete this list?"}, false)
			u.dialogCardAt(gtx, p, "s", image.Point{})
		},
		"tray": func(u *window, p *browserPaneUI, gtx C) {
			p.notes.list = []*browserNote{{text: "one"}}
			u.notesDock(gtx, p, "s")
		},
		"pill": func(u *window, p *browserPaneUI, gtx C) {
			p.notes.picking = true
			u.notesDock(gtx, p, "s")
		},
		"popover": func(u *window, p *browserPaneUI, gtx C) {
			p.notes.picking = true
			if !p.notes.open {
				p.notes.openNote(api.BrowserElement{Label: "h1", Selector: "h1", Box: api.BrowserRect{X: 10, Y: 10, W: 100, H: 20}}, -1)
			}
			u.notePopover(gtx, p, 1)
		},
	}
	for name, draw := range draws {
		for mode, palette := range map[string]ui.Palette{"dark": ui.Dark, "light": ui.Light} {
			t.Run(name+" "+mode, func(t *testing.T) {
				u := &window{browserZoom: defaultZoom}
				p := &browserPaneUI{queue: newBrowserQueue(), notes: newBrowserNotes()}
				var edge = ui.Dark.Foreground
				size := image.Pt(700, 400)
				rig := newFrameRig(size, func(gtx C, th *ui.Theme) {
					u.theme = th
					edge = th.On(th.Popover).FloatEdge()
					p.notes.cuts = p.notes.cuts[:0]
					draw(u, p, gtx)
				})
				rig.theme.Palette, rig.theme.Surface = palette, palette.Background
				rig.settle(t)
				rig.play(60) // past the surfaces' growing in
				var box image.Rectangle
				for _, cut := range p.notes.cuts {
					box = box.Union(cut)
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
				got := img.RGBAAt((box.Min.X+box.Max.X)/2, box.Min.Y)
				if got.R != edge.R || got.G != edge.G || got.B != edge.B {
					t.Errorf("the first row inside %v is %v, want the line's %v", box, got, edge)
				}
			})
		}
	}
}

func TestTheAgentsBadgeHidesWhereANativePageWouldCutIt(t *testing.T) {
	card := image.Rect(0, 50, 700, 400)
	for name, tc := range map[string]struct {
		at    f32.Point
		shown bool
	}{
		"across the page's top": {f32.Pt(300, 30), false},
		"past its right side":   {f32.Pt(690, 200), false},
		"whole inside it":       {f32.Pt(300, 200), true},
	} {
		t.Run(name, func(t *testing.T) {
			now := time.Unix(100, 0)
			u := &window{model: newModel(nil, func() {}), theme: &ui.Theme{Palette: ui.Dark, Shaper: newFrameRig(image.Pt(1, 1), nil).theme.Shaper, Surface: ui.Dark.Background}}
			p := &browserPaneUI{native: new(webview.Page)}
			p.cursor = agentCursor{shown: true, busy: true, action: "navigate", from: tc.at, to: tc.at, moved: now.Add(-time.Second), last: now}
			gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(700, 400)), Now: now}
			u.paintAgentCursor(gtx, p, "s", card)
			if p.pageCursor == nil || (p.pageCursor.Badge != nil) != tc.shown {
				t.Errorf("the page's cursor is %+v, want the badge shown %v", p.pageCursor, tc.shown)
			}
		})
	}
}

// The menu's rows are a menu's 26, under the Zoom row's 28.
func TestTheBrowserMenusRowsAreAMenus(t *testing.T) {
	u := &window{browserZoom: defaultZoom}
	p := &browserPaneUI{}
	var height int
	rig := newFrameRig(image.Pt(int(browserMenuWidth), 300), func(gtx C, th *ui.Theme) {
		u.theme = th
		gtx.Constraints.Min = image.Point{}
		height = u.browserMenuPanel(gtx, th, p, "s", nil).Size.Y
	})
	rig.settle(t)
	if want := 28 + 2 + 2*26; height != want {
		t.Errorf("the menu is %d high, want %d", height, want)
	}
}
