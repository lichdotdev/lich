package markdown

import (
	"context"
	"image"
	"testing"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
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
