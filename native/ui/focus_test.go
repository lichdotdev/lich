package ui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

var ringRigSize = image.Pt(200, 100)

// ringRig is one button at 20,20 under a Root, clipped to its own box as a
// list clips its rows.
type ringRig struct {
	t      *testing.T
	th     *Theme
	root   Root
	router input.Router
	click  Clickable
	other  Clickable
	v      Variant
	size   image.Point
	ops    *op.Ops
}

func newRingRig(t *testing.T, p Palette, v Variant) *ringRig {
	th := testTheme()
	th.Palette, th.Surface = p, p.Sidebar
	r := &ringRig{t: t, th: th, v: v}
	r.root.Theme = th
	r.frame()
	return r
}

func (r *ringRig) frame() {
	r.ops = new(op.Ops)
	gtx := layout.Context{Ops: r.ops, Now: time.Unix(0, 0), Source: r.router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(ringRigSize)}
	paint.Fill(gtx.Ops, r.th.Surface)
	r.root.Layout(gtx, func(gtx C) D {
		defer op.Offset(image.Pt(20, 20)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Constraints{Max: image.Pt(120, 40)}
		b := r.th.Button(&r.click, "Commit")
		b.Variant = r.v
		macro := op.Record(gtx.Ops)
		r.size = b.Layout(gtx).Size
		button := macro.Stop()
		area := clip.Rect{Max: r.size}.Push(gtx.Ops)
		button.Add(gtx.Ops)
		area.Pop()
		return D{}
	})
	r.router.Frame(r.ops)
}

func (r *ringRig) tab() {
	r.router.MoveFocus(key.FocusForward)
	r.frame()
	r.frame()
}

func (r *ringRig) press(at f32.Point) {
	r.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	r.frame()
	r.frame()
}

// beside is the pixel 3 left of the button, at half its height.
func (r *ringRig) beside() color.RGBA {
	r.t.Helper()
	win, err := headless.NewWindow(ringRigSize.X, ringRigSize.Y)
	if err != nil {
		r.t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	if err := win.Frame(r.ops); err != nil {
		r.t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: ringRigSize})
	if err := win.Screenshot(img); err != nil {
		r.t.Fatal(err)
	}
	return img.RGBAAt(17, 20+r.size.Y/2)
}

func TestTheKeyboardsRingStandsOutsideEveryButtonVariant(t *testing.T) {
	variants := []Variant{VariantDefault, VariantOutline, VariantSecondary, VariantGhost, VariantDestructive, VariantPrimary, VariantRaised, VariantDestructiveGhost}
	for name, p := range map[string]Palette{"dark": Dark, "light": Light} {
		for _, v := range variants {
			r := newRingRig(t, p, v)
			rest, size := r.beside(), r.size
			r.tab()
			want := r.th.focusRing(r.th.Surface)
			if got := r.beside(); !toggleRGBAIs(got, want) {
				t.Errorf("%s variant %d: beside the focused button %v, want the ring %v over %v", name, v, got, want, rest)
			}
			if r.size != size {
				t.Errorf("%s variant %d: the ring moved the button from %v to %v", name, v, size, r.size)
			}
		}
	}
}

func TestOnlyTheKeyboardDrawsTheRing(t *testing.T) {
	r := newRingRig(t, Dark, VariantSecondary)
	rest := r.beside()
	r.press(f32.Pt(30, 30))
	if got := r.beside(); got != rest {
		t.Errorf("a click left %v beside the button, want %v", got, rest)
	}
	r.tab()
	if r.beside() == rest {
		t.Fatal("Tab drew no ring")
	}
	r.press(f32.Pt(180, 80))
	if got := r.beside(); got != rest {
		t.Errorf("after a click elsewhere %v, want the ring gone", got)
	}
}

func TestTheRingReadsAtThreeToOne(t *testing.T) {
	published := &Theme{Palette: Light}
	published.Foreground = color.NRGBA{R: 0x4c, G: 0x4f, B: 0x69, A: 255}
	published.Sidebar = color.NRGBA{R: 0xcc, G: 0xd0, B: 0xda, A: 255}
	themes := map[string]*Theme{"dark": {Palette: Dark}, "light": {Palette: Light}, "catppuccin-latte": published}
	for name, th := range themes {
		for ground, c := range map[string]color.NRGBA{
			"island": th.Sidebar, "active row": Over(th.Sidebar, th.SidebarAccent), "canvas": th.Canvas, "dialog": th.Popover,
		} {
			if c.A == 0 {
				continue
			}
			if got := Contrast(th.focusRing(c), c); got < focusRingContrast {
				t.Errorf("%s on the %s: %.2f:1", name, ground, got)
			}
		}
	}
	light := &Theme{Palette: Light}
	if got, want := light.focusRing(light.Sidebar), focusRingLight; got != want {
		t.Errorf("light on its island %v, want the drawn gray %v", got, want)
	}
	if light.focusRing(Over(light.Sidebar, light.Accent)) == focusRingLight {
		t.Error("light on its active row kept the island's gray")
	}
}

func toggleRGBAIs(got color.RGBA, want color.NRGBA) bool {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, got)
	return toggleIs(img, image.Point{}, want)
}
