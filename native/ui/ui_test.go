package ui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/font/gofont"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/ui/icons"
)

// The zinc ramp Tailwind publishes as hex for the oklch values the tokens use.
func TestOKLCHMatchesTailwindHex(t *testing.T) {
	cases := []struct {
		l, c, h float64
		want    color.NRGBA
	}{
		{0.141, 0.005, 285.823, color.NRGBA{0x09, 0x09, 0x0b, 0xff}},
		{0.21, 0.006, 285.885, color.NRGBA{0x18, 0x18, 0x1b, 0xff}},
		{0.274, 0.006, 286.033, color.NRGBA{0x27, 0x27, 0x2a, 0xff}},
		{0.705, 0.015, 286.067, color.NRGBA{0x9f, 0x9f, 0xa9, 0xff}},
		{0.985, 0, 0, color.NRGBA{0xfa, 0xfa, 0xfa, 0xff}},
	}
	for _, tc := range cases {
		got := OKLCH(tc.l, tc.c, tc.h, 1)
		if !near(got, tc.want) {
			t.Errorf("oklch(%v %v %v) = %v, want %v", tc.l, tc.c, tc.h, got, tc.want)
		}
	}
}

// near allows the one-step rounding gap between Tailwind's published hex and
// an exact conversion.
func near(a, b color.NRGBA) bool {
	d := func(x, y uint8) bool { return int(x)-int(y) <= 1 && int(y)-int(x) <= 1 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && a.A == b.A
}

func testTheme() *Theme {
	return &Theme{Palette: Dark, Shaper: text.NewShaper(text.WithCollection(gofont.Collection())), Surface: Dark.Background}
}

func layoutAt(w layout.Widget, minX, maxX int) layout.Dimensions {
	gtx := layout.Context{
		Ops:         new(op.Ops),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Constraints{Min: image.Pt(minX, 0), Max: image.Pt(maxX, 1000)},
	}
	return w(gtx)
}

func TestButtonSizes(t *testing.T) {
	th, click, ic := testTheme(), new(Clickable), icons.Lucide("plus")
	cases := []struct {
		size Size
		h    int
	}{{SizeMD, 32}, {SizeXS, 24}, {SizeSM, 28}, {SizeLG, 40}}
	if d := layoutAt(th.Button(click, "Shell").Layout, 0, 500); d.Size.Y != 28 {
		t.Errorf("a button with no size set: height %d, want SizeSM's 28", d.Size.Y)
	}
	for _, tc := range cases {
		b := th.Button(click, "Shell")
		b.Size = tc.size
		if d := layoutAt(b.Layout, 0, 500); d.Size.Y != tc.h || d.Size.X >= 500 {
			t.Errorf("size %d: got %v, want height %d at natural width", tc.size, d.Size, tc.h)
		}
	}
	b := th.Button(click, "")
	b.Icon, b.Size = ic, SizeIconSM
	if d := layoutAt(b.Layout, 0, 500); d.Size != image.Pt(28, 28) {
		t.Errorf("icon-sm: got %v, want 28x28", d.Size)
	}
}

// An icon after the label widens the button by the gap and the arrow, less
// what its end gives back, at the same height.
func TestButtonTrailingIconStandsAfterTheLabel(t *testing.T) {
	th, ic := testTheme(), icons.Lucide("chevron-down")
	for _, size := range []Size{SizeXS, SizeSM, SizeMD} {
		b := th.Button(new(Clickable), "Last 30 days")
		b.Size = size
		bare := layoutAt(b.Layout, 0, 500)
		b.TrailingIcon = ic
		with := layoutAt(b.Layout, 0, 500)
		geo := buttonSizes[size]
		want := int(geo.gap + trailingIconSize - (geo.padX - Space(2)))
		if got := with.Size.X - bare.Size.X; got != want || with.Size.Y != bare.Size.Y {
			t.Errorf("size %d: %v over %v, want %d wider", size, with.Size, bare.Size, want)
		}
		if d := layoutAt(b.Layout, 200, 500); d.Size.X != 200 {
			t.Errorf("size %d: width %d under a 200 minimum, want 200", size, d.Size.X)
		}
	}
}

func TestButtonFillsMinimumWidth(t *testing.T) {
	b := testTheme().Button(new(Clickable), "Shell")
	if d := layoutAt(b.Layout, 200, 200); d.Size.X != 200 {
		t.Errorf("w-full: got width %d, want 200", d.Size.X)
	}
}

// w-full inside a flex gives a minimum below the maximum: the padding is part
// of that width, not on top of it.
func TestButtonMinimumWidthBelowMaximumIsTheWidth(t *testing.T) {
	b := testTheme().Button(new(Clickable), "Shell")
	if d := layoutAt(b.Layout, 200, 500); d.Size.X != 200 {
		t.Errorf("got width %d under a 200 minimum, want 200", d.Size.X)
	}
}

// The fills of each variant over the page (#101010): steps of Foreground for
// the gray ones, the white Primary, all composited in sRGB.
func TestButtonVariantFillsAreTheBrowsersColors(t *testing.T) {
	th := testTheme()
	cases := []struct {
		name     string
		variant  Variant
		hovered  bool
		disabled bool
		want     color.NRGBA
	}{
		{"default is strong", VariantDefault, false, false, color.NRGBA{R: 63, G: 63, B: 63, A: 255}},
		{"default hover lifts", VariantDefault, true, false, color.NRGBA{R: 70, G: 70, B: 70, A: 255}},
		{"default disabled is half the fill", VariantDefault, false, true, color.NRGBA{R: 39, G: 39, B: 39, A: 255}},
		{"raised is one step over the raised ground", VariantRaised, false, false, color.NRGBA{R: 22, G: 22, B: 22, A: 255}},
		{"raised hover lifts again", VariantRaised, true, false, color.NRGBA{R: 31, G: 31, B: 31, A: 255}},
		{"secondary is lifted", VariantSecondary, false, false, color.NRGBA{R: 35, G: 35, B: 35, A: 255}},
		{"outline is lifted", VariantOutline, false, false, color.NRGBA{R: 35, G: 35, B: 35, A: 255}},
		{"ghost hover is raised", VariantGhost, true, false, color.NRGBA{R: 23, G: 23, B: 23, A: 255}},
		{"destructive dark:bg-destructive/20", VariantDestructive, false, false, color.NRGBA{R: 61, G: 36, B: 36, A: 255}},
		{"primary is white", VariantPrimary, false, false, Dark.Primary},
		{"primary hover:bg-primary/80", VariantPrimary, true, false, color.NRGBA{R: 198, G: 198, B: 199, A: 255}},
	}
	for _, tc := range cases {
		b := th.Button(new(Clickable), "Shell")
		b.Variant, b.Disabled = tc.variant, tc.disabled
		img := toggleRender(t, image.Pt(80, 36), time.Time{}, func(gtx C) D { return b.draw(gtx, tc.hovered) })
		if !toggleIs(img, image.Pt(4, 14), tc.want) {
			t.Errorf("%s: pixel %v, want %v", tc.name, img.RGBAAt(4, 14), tc.want)
		}
	}
}

func TestSeparatorIsBorderOverThePage(t *testing.T) {
	th := testTheme()
	img := toggleRender(t, image.Pt(40, 4), time.Time{}, th.Separator)
	if want := (color.NRGBA{R: 40, G: 40, B: 42, A: 255}); !toggleIs(img, image.Pt(20, 0), want) {
		t.Errorf("pixel %v, want border (white at 10%%) over the page %v", img.RGBAAt(20, 0), want)
	}
}

// The thumb is currentColor at 25%, 40% hovered.
func TestScrollAreaThumbIsForegroundOverThePage(t *testing.T) {
	list := testTheme().ScrollArea(new(widget.List))
	if want := (color.NRGBA{R: 74, G: 74, B: 75, A: 255}); !near2(list.Indicator.Color, want) {
		t.Errorf("thumb %v, want foreground at 25%% over the page %v", list.Indicator.Color, want)
	}
	if want := (color.NRGBA{R: 110, G: 110, B: 111, A: 255}); !near2(list.Indicator.HoverColor, want) {
		t.Errorf("hovered thumb %v, want foreground at 40%% over the page %v", list.Indicator.HoverColor, want)
	}
}

func near2(a, b color.NRGBA) bool {
	d := func(x, y uint8) bool { return int(x)-int(y) <= 2 && int(y)-int(x) <= 2 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && a.A == b.A
}

func TestLabelTruncatesToOneLine(t *testing.T) {
	th := testTheme()
	long := th.Text(TextSM, "a session label far too long for the card it sits in")
	one := layoutAt(th.Text(TextSM, "a").Layout, 0, 60)
	if d := layoutAt(long.Layout, 0, 60); d.Size.Y != one.Size.Y || d.Size.X > 60 {
		t.Errorf("got %v, want one line (height %d) within 60px", d.Size, one.Size.Y)
	}
}

func TestLayoutTailClipsToWidthOnOneLine(t *testing.T) {
	th := testTheme()
	short := th.Text(TextXS, "~/try")
	natural := layoutAt(short.Layout, 0, 500)
	if d := layoutAt(short.LayoutTail, 0, 500); d.Size != natural.Size {
		t.Errorf("short path: got %v, want its natural %v", d.Size, natural.Size)
	}
	long := th.Text(TextXS, "~/.local/share/lich/worktrees/e48f04f46a4a/quiet-tundra")
	if d := layoutAt(long.LayoutTail, 0, 80); d.Size.X != 80 || d.Size.Y != natural.Size.Y {
		t.Errorf("long path: got %v, want 80 wide and one line (%d)", d.Size, natural.Size.Y)
	}
}

// A card row hands its children Min.X = Max.X: the "…" must not take the whole
// row and leave the tail no room.
func TestLayoutTailDrawsTailUnderExactConstraints(t *testing.T) {
	th := testTheme()
	const w, h = 120, 20
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	ops := new(op.Ops)
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(w, h))}
	th.Text(TextXS, "~/.local/share/lich/worktrees/e48f04f46a4a/quiet-tundra").LayoutTail(gtx)
	if err := win.Frame(ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	ellipsis := layoutAt(th.Text(TextXS, "…").Layout, 0, w).Size.X
	inked := 0
	for y := range h {
		for x := ellipsis + 2; x < w; x++ {
			if img.RGBAAt(x, y).A > 0 {
				inked++
			}
		}
	}
	if inked == 0 {
		t.Error("nothing drawn right of the ellipsis, want the path's tail")
	}
}

func TestMixOKLab(t *testing.T) {
	red, blue := OKLCH(0.637, 0.237, 25.331, 1), OKLCH(0.623, 0.214, 259.815, 1)
	if got := MixOKLab(red, blue, 0); !near(got, red) {
		t.Errorf("weight 0: got %v, want %v", got, red)
	}
	if got := MixOKLab(red, blue, 1); !near(got, blue) {
		t.Errorf("weight 1: got %v, want %v", got, blue)
	}
	// Toward transparent the color keeps its hue and only fades.
	if got := MixOKLab(red, color.NRGBA{}, 0.9); !near(color.NRGBA{R: got.R, G: got.G, B: got.B, A: 255}, red) || got.A < 25 || got.A > 26 {
		t.Errorf("red 10%% over transparent: got %v, want red at alpha 25-26 (10%% of 255)", got)
	}
}

func TestOverCompositesInSRGB(t *testing.T) {
	got := Over(color.NRGBA{R: 0x18, G: 0x18, B: 0x1b, A: 255}, color.NRGBA{R: 255, G: 255, B: 255, A: 26})
	if want := (color.NRGBA{R: 0x2f, G: 0x2f, B: 0x31, A: 255}); !near(got, want) {
		t.Errorf("white at 10%% over zinc-900: got %v, want the browser's %v", got, want)
	}
}

// The line box is CSS's: text-sm is 20px tall a line, text-xs 16px, and a
// wrapped label is that times its lines.
func TestLabelLineHeightIsTheCSSLineBox(t *testing.T) {
	th := testTheme()
	if d := layoutAt(th.Text(TextSM, "Shell 1").Layout, 0, 500); d.Size.Y != 20 {
		t.Errorf("text-sm: got height %d, want 20", d.Size.Y)
	}
	if d := layoutAt(th.Text(TextXS, "main").Layout, 0, 500); d.Size.Y != 16 {
		t.Errorf("text-xs: got height %d, want 16", d.Size.Y)
	}
	wrapped := th.Text(TextSM, "one two three four five six seven")
	wrapped.MaxLines = 0
	if d := layoutAt(wrapped.Layout, 0, 60); d.Size.Y%20 != 0 || d.Size.Y < 40 {
		t.Errorf("wrapped text-sm: got height %d, want a multiple of 20 over several lines", d.Size.Y)
	}
}

func TestThemeOverCompositesOntoItsSurface(t *testing.T) {
	th := testTheme().On(Dark.Sidebar)
	if got, want := th.Over(Alpha(Dark.Accent, 0.6)), Over(Dark.Sidebar, Alpha(Dark.Accent, 0.6)); got != want {
		t.Errorf("accent/60 on the sidebar: got %v, want %v", got, want)
	}
	defer func() {
		if recover() == nil {
			t.Error("Over on a theme with no surface did not panic")
		}
	}()
	(&Theme{Palette: Dark}).Over(Dark.Border)
}

// A Gap inside a baseline row that inherits a cross-axis minimum, as the
// tabs trigger hands its trailing diff stat, must not pull the text down.
func TestGapDoesNotMoveTheBaseline(t *testing.T) {
	th := testTheme()
	text := th.Text(TextXS, "+9").Layout
	tall := func(w layout.Widget) layout.Widget {
		return func(gtx C) D { gtx.Constraints.Min.Y = 16; return w(gtx) }
	}
	want := layoutAt(tall(text), 0, 600).Baseline
	row := func(gtx C) D {
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, layout.Rigid(text), Gap(1.5), layout.Rigid(text))
	}
	if got := layoutAt(tall(row), 0, 600); got.Baseline != want || got.Size.Y != 16 {
		t.Errorf("got %v, want a 16px row with the text's own baseline %d", got, want)
	}
}

// A busy button takes the icon's room for its spinner and no click: the
// action it started is still running.
func TestBusyButtonSpinsInTheIconsPlaceAndTakesNoClick(t *testing.T) {
	th := testTheme()
	icon := th.Button(new(Clickable), "Update")
	icon.Icon, icon.Size = icons.Lucide("plus"), SizeSM
	busy := th.Button(new(Clickable), "Update")
	busy.Busy, busy.Size = true, SizeSM
	if got, want := layoutAt(busy.Layout, 0, 500).Size, layoutAt(icon.Layout, 0, 500).Size; got != want {
		t.Errorf("busy is %v, want the icon button's %v", got, want)
	}
	clicked := 0
	rig := newToggleRig(image.Pt(10, 10), func(gtx C) D {
		if busy.Click.Clicked(gtx) {
			clicked++
		}
		return busy.Layout(gtx)
	})
	rig.click(image.Pt(20, 10))
	rig.frame()
	if clicked != 0 {
		t.Errorf("a busy button took %d clicks", clicked)
	}
	busy.Busy = false
	rig.frame()
	rig.click(image.Pt(20, 10))
	rig.frame()
	if clicked != 1 {
		t.Errorf("the button, no longer busy, took %d clicks, want 1", clicked)
	}
}

// An island wears its line only where its ground cannot be told from the
// canvas.
func TestIslandEdgeOnlyWhereTheGroundIsTheCanvas(t *testing.T) {
	th := testTheme()
	edge := func(ground color.NRGBA) color.RGBA {
		return toggleRender(t, image.Pt(40, 40), time.Time{}, func(gtx C) D {
			th.IslandEdge(gtx, image.Pt(40, 40), ground)
			return D{Size: image.Pt(40, 40)}
		}).RGBAAt(20, 0)
	}
	if got := edge(th.Sidebar); got.A != 0 {
		t.Errorf("an island clear of the canvas has an edge %v", got)
	}
	if got := edge(th.Canvas); got.A == 0 {
		t.Error("an island the color of the canvas has no edge")
	}
}

// A label too long for the button is cut before its arrow is. The key cap, laid
// after the arrow, says where that one ended.
func TestButtonTrailingIconKeepsItsRoomUnderALongLabel(t *testing.T) {
	const room = 160
	th := testTheme()
	b := th.Button(new(Clickable), "a-project-with-a-very-long-name-that-never-fits")
	b.TrailingIcon, b.Size, b.Keys = icons.Lucide("chevron-down"), SizeSM, "K"
	var r input.Router
	ops := new(op.Ops)
	b.content(C{Ops: ops, Source: r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(room, 100)}}, buttonSizes[b.Size], th.Foreground)
	r.Frame(ops)
	// The content's end, then the room before a cap and inside it.
	limit := room + int(Space(2))
	for _, n := range r.AppendSemantics(nil) {
		if n.Desc.Label == "K" {
			if at := n.Desc.Bounds.Min.X; at > limit {
				t.Errorf("the cap starts at %d, past %d: the arrow is past the end", at, limit)
			}
			return
		}
	}
	t.Fatal("no key cap")
}
