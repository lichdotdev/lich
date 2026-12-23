package markdown

import (
	"context"
	"encoding/binary"
	"image"
	"slices"
	"testing"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/font/opentype"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/math/fixed"

	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/ui"
)

// A color emoji font is a bitmap font (CBDT): it has no outline, so prose
// that only fills glyph outlines draws nothing where the emoji is.
func TestProseDrawsAColorEmoji(t *testing.T) {
	if !drawsColor(t, emojiTheme(t), "🚀") {
		t.Fatal("🚀 drew no colored pixel")
	}
}

// Each emoji sequence is one glyph of the emoji font, even when the text font
// before it in the collection draws its first rune: a keycap starts with a
// digit, and only the selector after it asks for the emoji.
func TestAnEmojiSequenceIsOneGlyph(t *testing.T) {
	th := emojiTheme(t)
	for _, seq := range []string{"1️⃣", "⚠️", "👍🏽", "🇧🇷", "👨‍👩‍👧‍👦"} {
		th.Shaper.LayoutString(text.Parameters{Font: font.Font{Typeface: "Go"}, PxPerEm: fixed.I(32), MaxWidth: 1000, MaxLines: 1}, seq)
		glyphs := 0
		for _, ok := th.Shaper.NextGlyph(); ok; _, ok = th.Shaper.NextGlyph() {
			glyphs++
		}
		if glyphs != 1 {
			t.Errorf("%q shaped as %d glyphs, want 1", seq, glyphs)
		}
	}
}

// A line after one with accents stands right under it: styledtext counted the
// runes of a line in bytes and put an empty line between them.
func TestAccentsLeaveNoEmptyLine(t *testing.T) {
	th := markdownTheme()
	height := func(src string) int {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(selectWidth, 400)}}
		return (Cache{}).Layout(gtx, th, "test", src, nil).Size.Y
	}
	if got, want := height("ação ãé  \nlinha"), height("acao ae  \nlinha"); got != want {
		t.Errorf("two lines with accents are %dpx tall, want %dpx", got, want)
	}
}

// The words after an emoji are drawn in the text's ink, however long the
// line: the shaper hands glyphs over 32 at a time, and the emoji's image was
// left as the paint of the next ones.
func TestTextAfterAnEmojiIsDrawn(t *testing.T) {
	th := emojiTheme(t)
	src := "Lorem ipsum dolor sit amet, consectetur adipiscing elit 🚀 sed do eiusmod tempor incididunt ut labore 🌿 et dolore magna aliqua"
	size := image.Pt(1600, 60)
	img := drawProse(t, th, src, size)
	cell := renderBlocks(th, src)[0].prose
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: size}}
	runes := []rune(cell.cellText())
	inked := func(b runeBox) bool {
		for y := b.top; y < b.top+b.height; y++ {
			for x := b.x0; x < b.x1; x++ {
				if img.RGBAAt(x, y).G > 128 {
					return true
				}
			}
		}
		return false
	}
	for i, b := range cell.geometry(gtx, th.Shaper).boxes {
		if runes[i] != ' ' && !inked(b) {
			t.Fatalf("rune %d %q drew no ink", i, runes[i])
		}
	}
}

// The space after an emoji is the text's own.
func TestTheSpaceAfterAnEmojiIsTheTexts(t *testing.T) {
	th := emojiTheme(t)
	cell := renderBlocks(th, "aa 🚀 bb cc")[0].prose
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(selectWidth, 60)}}
	b := cell.geometry(gtx, th.Shaper).boxes
	if before, after := b[2].x1-b[2].x0, b[4].x1-b[4].x0; after > before+1 {
		t.Errorf("the space after the emoji is %dpx wide, the one before %dpx", after, before)
	}
}

// The space between an emoji's text and the bold or italic after it stays.
func TestTheSpaceBeforeAStyledWordStays(t *testing.T) {
	th := emojiTheme(t)
	cell := renderBlocks(th, "aa 🚀 bb *cc*")[0].prose
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(selectWidth, 60)}}
	width := func() (w int) {
		styledFrom(th, cell).Layout(gtx, func(_ layout.Context, i int, d layout.Dimensions) {
			if i == 0 {
				w = d.Size.X
			}
		})
		return w
	}
	spaced := width()
	b := cell.geometry(gtx, th.Shaper).boxes
	if b[7].x1-b[7].x0 < 3 {
		t.Errorf("the space before cc is %dpx wide", b[7].x1-b[7].x0)
	}
	if b[8].x0 != spaced {
		t.Errorf("cc is selected from %d and drawn from %d", b[8].x0, spaced)
	}
	cell.spans[0].Content = "aa 🚀 bb"
	if tight := width(); spaced <= tight {
		t.Errorf("the text before cc is %dpx wide with its space and %dpx without", spaced, tight)
	}
}

// Spans of different fonts stand on one baseline: an emoji's font is taller
// than the text's, and the words after it stood higher than those before.
func TestSpansOfALineShareABaseline(t *testing.T) {
	th := emojiTheme(t)
	size := image.Pt(400, 60)
	cell := renderBlocks(th, "H *H*")[0].prose
	cell.spans[0].Size, cell.spans[1].Size = 30, 15
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	ops := new(op.Ops)
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: size}}
	paint.Fill(ops, th.Background)
	styledFrom(th, cell).Layout(gtx, nil)
	if err := win.Frame(ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	foot := func(b runeBox) int {
		for y := size.Y - 1; y >= 0; y-- {
			for x := b.x0; x < b.x1; x++ {
				if img.RGBAAt(x, y).G > 128 {
					return y
				}
			}
		}
		return -1
	}
	b := cell.geometry(gtx, th.Shaper).boxes
	if big, small := foot(b[0]), foot(b[2]); big != small {
		t.Errorf("the first H stands at %d and the second at %d", big, small)
	}
}

// A character from a taller font moves no line: it pushed its own line down,
// out of the cell, which cut the last line's letters.
func TestATallerFontMovesNoLine(t *testing.T) {
	faces, err := fonts.Faces()
	if err != nil {
		t.Fatal(err)
	}
	th := emojiTheme(t)
	th.Sans, th.Shaper = fonts.Sans, text.NewShaper(text.NoSystemFonts(), text.WithCollection(append(faces, tallFace(t))))
	size := image.Pt(400, 80)
	foot := func(second string) int {
		img := drawProse(t, th, "H  \nH"+second, size)
		for y := size.Y - 1; y >= 0; y-- {
			for x := range 11 {
				if img.RGBAAt(x, y).G > 128 {
					return y
				}
			}
		}
		return -1
	}
	if plain, beside := foot(""), foot("╬"); beside != plain {
		t.Errorf("the last line stands at %d beside a taller font, want %d", beside, plain)
	}
}

// tallFace is Go Regular rising twice its em over the baseline. It has the box
// drawing characters Onest lacks.
func tallFace(t *testing.T) font.FontFace {
	t.Helper()
	data := slices.Clone(goregular.TTF)
	// Where the ascent is written: hhea's ascender, OS/2's sTypoAscender and
	// usWinAscent.
	ascents := map[string][]uint32{"hhea": {4}, "OS/2": {68, 74}}
	const ascent = 2 * 2048
	for i := range int(binary.BigEndian.Uint16(data[4:])) {
		entry := data[12+16*i:]
		table := binary.BigEndian.Uint32(entry[8:])
		for _, at := range ascents[string(entry[:4])] {
			binary.BigEndian.PutUint16(data[table+at:], ascent)
		}
	}
	face, err := opentype.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return font.FontFace{Font: font.Font{Typeface: "Tall"}, Face: face}
}

func drawProse(t *testing.T, th *ui.Theme, src string, size image.Point) *image.RGBA {
	t.Helper()
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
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
	return img
}

// emojiTheme draws with lich's own emoji font, fetched the way the window
// fetches it, so the test reads the same on every system whatever emoji font
// it has installed.
func emojiTheme(t *testing.T) *ui.Theme {
	t.Helper()
	dir, err := fonts.DownloadDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := fonts.Fetch(context.Background(), []fonts.RemoteFile{fonts.NotoColorEmoji}, dir, func(int64, int64) {}); err != nil {
		t.Fatal(err)
	}
	emoji, err := fonts.Emoji()
	if err != nil {
		t.Fatal(err)
	}
	if len(emoji) == 0 {
		t.Fatal("no emoji font after the download")
	}
	th := &ui.Theme{Palette: ui.Dark, Shaper: text.NewShaper(text.NoSystemFonts(), text.WithCollection(append(gofont.Collection(), emoji...)))}
	return th.On(th.Background)
}

func drawsColor(t *testing.T, th *ui.Theme, src string) bool {
	t.Helper()
	size := image.Pt(120, 60)
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	ops := new(op.Ops)
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Constraints: layout.Constraints{Max: size}}
	paint.Fill(ops, th.Background)
	(Cache{}).Layout(gtx, th, "test", src, nil)
	if err := win.Frame(ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	// The theme's grays lean a step or two toward blue; an emoji's color is far past that.
	const colored = 48
	for i := 0; i < len(img.Pix); i += 4 {
		p := img.Pix[i : i+3]
		if max(p[0], p[1], p[2])-min(p[0], p[1], p[2]) > colored {
			return true
		}
	}
	return false
}
