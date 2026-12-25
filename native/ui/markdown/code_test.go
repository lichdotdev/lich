package markdown

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
)

func TestMarkdownInlineCodeAndFencedCodeAreDistinct(t *testing.T) {
	blocks := renderBlocks(markdownTheme(), "Before `go test ./...` after.\n\n```go\ngo test ./...\n```")
	inline := blocks[0].prose
	marked := 0
	for _, code := range inline.code {
		if code {
			marked++
		}
	}
	if marked == 0 {
		t.Fatal("inline code has no background spans")
	}
	for _, code := range blocks[1].prose.code {
		if code {
			t.Fatal("a fenced code block was treated as inline code")
		}
	}
}

func TestMarkdownInlineCodeBackgroundWrapsWithText(t *testing.T) {
	win, err := headless.NewWindow(180, 150)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	th := markdownTheme()
	th.Surface = th.Background
	ops := new(op.Ops)
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(180, 150)}}
	paint.Fill(ops, th.Background)
	(Cache{}).Layout(gtx, th, "test", "`one two three four five six seven eight nine`", nil)
	if err := win.Frame(ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 180, 150))
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	background := ui.MixOKLab(th.Background, th.Foreground, markdownCodeBackgroundMix)
	first, last := -1, -1
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if img.RGBAAt(x, y).R == background.R && img.RGBAAt(x, y).G == background.G && img.RGBAAt(x, y).B == background.B {
				if first < 0 {
					first = y
				}
				last = y
			}
		}
	}
	if first < 0 || last-first < gtx.Sp(BodySize)*2 {
		t.Errorf("background extends from %d to %d, want backgrounds on multiple lines", first, last)
	}
}

func TestAQuoteBarAndACodePanelAreDrawn(t *testing.T) {
	size := image.Pt(240, 200)
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	th := markdownTheme()
	ops := new(op.Ops)
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: size}}
	paint.Fill(ops, th.Background)
	(Cache{}).Layout(gtx, th, "test", "> quoted\n\n```\ncode\n```", nil)
	if err := win.Frame(ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	ground := img.RGBAAt(size.X-1, size.Y-1)
	if bar := img.RGBAAt(1, 6); bar == ground {
		t.Error("no bar at the left of the blockquote")
	}
	if beside := img.RGBAAt(size.X-2, 6); beside != ground {
		t.Errorf("the blockquote is filled at its right edge (%v), want only a bar", beside)
	}
	quote := gtx.Sp(BodySize)*3/2 + gtx.Dp(ui.Space(BlockGap))
	if panel := img.RGBAAt(size.X-gtx.Dp(codePanelPad), quote+gtx.Dp(codePanelPad)); panel == ground {
		t.Error("no panel behind the fenced code block")
	}
}

func TestATabInCodeExpandsToTheCodeViewsTabStops(t *testing.T) {
	blocks := renderBlocks(markdownTheme(), "```go\n\tindented\nab\tc\n\t\tdeep\n```\n\nInline `a\tb` here.")
	if got, want := proseText(blocks[0]), "    indented\nab  c\n        deep"; got != want {
		t.Errorf("code block reads %q, want its tabs expanded to stops of 4: %q", got, want)
	}
	if got := proseText(blocks[1]); strings.Contains(got, "\t") {
		t.Errorf("inline code keeps a tab, which the mono font has no glyph for: %q", got)
	}
}

func TestACodeBlockUsesTheCodeLineHeight(t *testing.T) {
	th := markdownTheme()
	blocks := renderBlocks(th, "one\\\ntwo\\\nthree\n\n```\none\ntwo\nthree\n```")
	gtx, _ := markdownFrame(400)
	prose := blocks[0].layout(gtx, th, Links{}).Size.Y
	code := blocks[1].layout(gtx, th, Links{}).Size.Y - 2*gtx.Dp(codePanelPad)
	if code >= prose {
		t.Errorf("three lines of code are %dpx tall and three of prose %dpx, want code set tighter than prose", code, prose)
	}
}

// nestedPixels draws src and returns the frame with the ground's color.
func nestedPixels(t *testing.T, src string) (*image.RGBA, layout.Context) {
	t.Helper()
	size := image.Pt(320, 320)
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	th := markdownTheme()
	ops := new(op.Ops)
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: size}}
	paint.Fill(ops, th.Background)
	(Cache{}).Layout(gtx, th, "test", src, nil)
	if err := win.Frame(ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	return img, gtx
}

// hasColor reports whether any pixel of img is c.
func hasColor(img *image.RGBA, c color.NRGBA) bool {
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			if p := img.RGBAAt(x, y); p.R == c.R && p.G == c.G && p.B == c.B {
				return true
			}
		}
	}
	return false
}

func TestACodeBlockAndAQuoteInsideAListItemAreDrawn(t *testing.T) {
	th := markdownTheme()
	img, _ := nestedPixels(t, "- item\n\n  ```\n  code\n  ```\n")
	if !hasColor(img, codeFill(th)) {
		t.Error("no panel behind a code block inside a list item")
	}
	top, _ := nestedPixels(t, "> quoted")
	bar := top.RGBAAt(1, 6)
	img, _ = nestedPixels(t, "- item\n\n  > quoted\n")
	if !hasColor(img, color.NRGBA(bar)) {
		t.Error("no bar beside a quote inside a list item")
	}
}

func TestBlocksInsideAQuoteKeepTheirOwnDrawing(t *testing.T) {
	th := markdownTheme()
	blocks := renderBlocks(th, "> said\n>\n> ```\n> code\n> ```\n>\n> - item\n>\n> > deeper")
	if len(blocks) != 1 || !blocks[0].quote {
		t.Fatalf("blocks = %+v, want one quote", blocks)
	}
	inner := blocks[0].blocks
	if len(inner) != 4 || !inner[1].panel || inner[2].list == nil || !inner[3].quote {
		t.Fatalf("a quote holds %+v, want a paragraph, a code panel, a list and a quote", inner)
	}
	for _, span := range inner[0].prose.spans {
		if span.Color != th.MutedForeground {
			t.Errorf("quoted span %q color = %v, want muted %v", span.Content, span.Color, th.MutedForeground)
		}
	}
	img, gtx := nestedPixels(t, "> said\n>\n> ```\n> code\n> ```")
	if !hasColor(img, codeFill(th)) {
		t.Error("no panel behind a code block inside a quote")
	}
	ground := img.RGBAAt(img.Bounds().Dx()-1, img.Bounds().Dy()-1)
	if bar := img.RGBAAt(1, gtx.Sp(BodySize)*3); bar == ground {
		t.Error("the quote's bar stops above the code block it holds")
	}
}

func numberedCode(n int) string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i+1)
	}
	return "```\n" + strings.Join(lines, "\n") + "\n```"
}

// A long code block shows codeShown lines and a way to the rest, and opens
// whole; its copy button copies all of it either way.
func TestALongCodeBlockFoldsPastItsShownLines(t *testing.T) {
	th := markdownTheme()
	short := renderBlocks(th, numberedCode(codeShown))
	long := renderBlocks(th, numberedCode(codeShown+10))
	gtx, _ := markdownFrame(2000)
	shown := short[0].layout(gtx, th, Links{}).Size.Y
	folded := long[0].layout(gtx, th, Links{}).Size.Y
	more := layoutCodeMore(gtx, th, long[0].copy, 10).Size.Y
	if folded != shown+more {
		t.Errorf("a folded block of %d lines is %dpx, want the %dpx of %d lines and the %dpx under them", codeShown+10, folded, shown, codeShown, more)
	}
	long[0].copy.open = true
	if opened := long[0].layout(gtx, th, Links{}).Size.Y; opened <= folded {
		t.Errorf("the opened block is %dpx, want past the folded %dpx", opened, folded)
	}
	if !strings.HasSuffix(long[0].code, fmt.Sprintf("line %d", codeShown+10)) {
		t.Errorf("the copied code ends %q, want every line", long[0].code[len(long[0].code)-10:])
	}
}

// A folded block scrolls its hidden lines under the wheel without growing,
// and stops at its last line, the rest of the wheel left to the conversation.
func TestAFoldedCodeBlockScrollsItsHiddenLines(t *testing.T) {
	th := markdownTheme()
	block := renderBlocks(th, numberedCode(codeShown+10))[0]
	var r input.Router
	frame := func() D {
		gtx, ops := markdownFrame(2000)
		gtx.Source = r.Source()
		d := block.layout(gtx, th, Links{})
		r.Frame(ops)
		return d
	}
	wheel := func(dy float32) {
		r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(50, 50), Scroll: f32.Pt(0, dy)})
		frame()
	}
	folded := frame()
	wheel(40)
	if block.copy.offset <= 0 {
		t.Fatalf("offset = %d after a wheel down, want the hidden lines moving up", block.copy.offset)
	}
	if d := frame(); d.Size != folded.Size {
		t.Errorf("a scrolled block is %v, want the folded %v", d.Size, folded.Size)
	}
	wheel(1 << 20)
	block.copy.open = true
	opened := frame()
	block.copy.open = false
	frame()
	if want := opened.Size.Y - folded.Size.Y; block.copy.offset != want {
		t.Errorf("offset = %d after a long wheel, want it held at the last line, %d", block.copy.offset, want)
	}
	wheel(-(1 << 20))
	if block.copy.offset != 0 {
		t.Errorf("offset = %d after a long wheel up, want back at the first line", block.copy.offset)
	}
}

// A line wrapped on screen is one line of code: the fold counts lines as
// written.
func TestTheFoldCountsAWrappedLineOnce(t *testing.T) {
	th := markdownTheme()
	src := strings.Replace(numberedCode(codeShown+1), "line 1\n", strings.Repeat("wrapping words ", 40)+"\n", 1)
	blocks := renderBlocks(th, src)
	gtx, _ := markdownFrame(2000)
	gtx.Constraints.Max.X = 300
	tops := blocks[0].prose.lineTops(gtx, th.Shaper, 0)
	if len(tops) != codeShown+2 {
		t.Fatalf("%d tops, want one per line and the end", len(tops))
	}
	line := int(float32(gtx.Sp(ui.TextSM)) * markdownCodeLineHeightScale)
	if tops[1] < 2*line || tops[2]-tops[1] != line {
		t.Errorf("tops start %v, want the wrapped first line taller than the next", tops[:3])
	}
}
