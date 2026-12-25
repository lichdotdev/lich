package markdown

import (
	"image"
	"image/color"
	"math"
	"testing"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// inkRight is the column past the last one draw paints.
func inkRight(t *testing.T, metric unit.Metric, draw func(gtx C)) int {
	t.Helper()
	size := image.Pt(800, 120)
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	ops := new(op.Ops)
	draw(layout.Context{Ops: ops, Metric: metric, Constraints: layout.Constraints{Max: size}})
	if err := win.Frame(ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	for x := size.X - 1; x >= 0; x-- {
		for y := range size.Y {
			if img.RGBAAt(x, y).A > 0 {
				return x + 1
			}
		}
	}
	t.Fatal("nothing drawn")
	return 0
}

func TestAMarkStandsFourBeforeItsNameInAnyFont(t *testing.T) {
	links := Links{
		Paths: listing("src/main.go"),
		Refs: &Refs{Look: func(int) (RefMark, bool) {
			return RefMark{Icon: icons.Lucide("git-merge"), Color: ui.Dark.Foreground}, true
		}},
	}
	for _, face := range []font.Typeface{"", "Go Mono"} {
		for _, scale := range []float32{1, 0.875, 1.5} {
			for name, tc := range map[string]struct{ src, read string }{
				"link":            {"[Home](https://example.com)", "Home"},
				"bold link":       {"**[Home](https://example.com)**", "Home"},
				"link in heading": {"# [Home](https://example.com)", "Home"},
				"code in link":    {"[`Home`](https://example.com)", "Home"},
				"link in list":    {"- [Home](https://example.com)", "Home"},
				"link in table":   {"| [Home](https://example.com) |\n|---|", "Home"},
				"file":            {"`src/main.go`", "src/main.go"},
				"pull request":    {"#1295", "#1295"},
			} {
				th := markdownTheme()
				th.Sans, th.Mono = face, "Go Mono"
				metric := unit.Metric{PxPerDp: scale, PxPerSp: scale}
				var c *markdownCell
				eachCell(Cache{}.text(th, "k", tc.src, links, inlineLook).blocks, func(cell *markdownCell) { c = cell })
				var d decoration
				before := 0
				for i, e := range c.decor {
					if e.icon != nil {
						d = e
						break
					}
					before += utf8.RuneCountInString(c.spans[i].Content)
				}
				side := layout.Context{Metric: metric}.Sp(markSize)
				mark := func(gtx C) {
					if d.icon == icFile {
						th.FileIcon(d.path, metric.PxToDp(side)).Layout(gtx)
						return
					}
					d.icon.Layout(gtx, metric.PxToDp(side), th.Foreground)
				}
				blank := side - inkRight(t, metric, mark)
				flat := *th
				flat.Background, flat.Foreground = color.NRGBA{}, color.NRGBA{} // no ground, which would be measured for the mark
				end := blank + inkRight(t, metric, func(gtx C) { c.decorate(gtx, &flat, Links{}) })
				gtx := layout.Context{Ops: new(op.Ops), Metric: metric, Constraints: layout.Constraints{Max: image.Pt(800, 120)}}
				start := c.geometry(gtx, th.Shaper).boxes[before+d.lead].x0
				if gap, want := float64(start-end), 4*float64(scale); math.Abs(gap-want) > 1 {
					t.Errorf("%s, font %q at %gx: %g px from the mark to the name, want %g", name, face, scale, gap, want)
				}
				if got := c.visibleText(0, len(c.cellText())); got != tc.read {
					t.Errorf("%s, font %q: a copy gives %q, want %q", name, face, got, tc.read)
				}
			}
		}
	}
}
