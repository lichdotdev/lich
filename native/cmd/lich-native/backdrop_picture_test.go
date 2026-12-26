package main

import (
	"image"
	"image/color"
	"image/gif"
	"testing"
	"time"

	"github.com/lichdotdev/lich/native/ui"
)

// A stored look keeps what is in range and falls back to the default for
// the rest.
func TestPictureLookOf(t *testing.T) {
	if got := pictureLookOf(""); got != defaultPictureLook() {
		t.Errorf("empty = %+v, want the default", got)
	}
	if got := pictureLookOf("{not json"); got != defaultPictureLook() {
		t.Errorf("garbage = %+v, want the default", got)
	}
	got := pictureLookOf(`{"path":"/a.png","strength":2,"covers":"half","colours":"custom","custom":"#zzzzzz","pattern":"4x4","dot":0,"contrast":-3,"brightness":0.5,"glow":-1,"glowSize":0.2}`)
	want := defaultPictureLook()
	want.Path, want.Strength, want.Colours, want.Pattern = "/a.png", 1, coloursCustom, patternBayer4
	want.Dot, want.Contrast, want.Brightness, want.Glow, want.GlowSize = pictureDotMin, -1, 0.5, 0, 0.2
	if got != want {
		t.Errorf("clamped = %+v, want %+v", got, want)
	}
	if back := pictureLookOf(want.stored()); back != want {
		t.Errorf("round trip = %+v, want %+v", back, want)
	}
}

func TestBackdropOfKnowsPicture(t *testing.T) {
	for stored, want := range map[string]string{"picture": backdropPicture, "none": backdropNone, "": backdropGrain, "video": backdropGrain} {
		if got := backdropOf(stored); got != want {
			t.Errorf("backdropOf(%q) = %q, want %q", stored, got, want)
		}
	}
}

func TestParseHex(t *testing.T) {
	if c, ok := parseHex("#F59e0b"); !ok || c != (color.NRGBA{R: 0xf5, G: 0x9e, B: 0x0b, A: 255}) {
		t.Errorf("parseHex = %v, %v", c, ok)
	}
	for _, bad := range []string{"", "f59e0b", "#f59e0", "#f59e0bb", "#g59e0b"} {
		if _, ok := parseHex(bad); ok {
			t.Errorf("parseHex(%q) took it", bad)
		}
	}
}

// Cover sampling fills the cells with the picture's middle, a transparent
// pixel adding no colour.
func TestSampleCoverCropsToTheMiddle(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	red, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	for y := range 2 {
		src.SetNRGBA(0, y, red)
		src.SetNRGBA(1, y, blue)
		src.SetNRGBA(2, y, blue)
		src.SetNRGBA(3, y, red)
	}
	cells := sampleCover(src, 1, 1)
	if c := cells[0]; c.b != 1 || c.r != 0 || c.a != 1 {
		t.Errorf("square crop of a wide picture = %+v, want its blue middle", c)
	}
	src.SetNRGBA(1, 0, color.NRGBA{R: 255})
	if c := average(src, 1, 0, 2, 2); c.b != 1 || c.a != 0.5 {
		t.Errorf("half transparent = %+v, want blue at half alpha", c)
	}
}

func TestFrameAtLoops(t *testing.T) {
	p := &pictureFrames{frames: make([]*image.NRGBA, 2), delays: []time.Duration{100 * time.Millisecond, 300 * time.Millisecond}, total: 400 * time.Millisecond}
	for _, c := range []struct {
		at   time.Duration
		i    int
		left time.Duration
	}{{0, 0, 100 * time.Millisecond}, {150 * time.Millisecond, 1, 250 * time.Millisecond}, {450 * time.Millisecond, 0, 50 * time.Millisecond}} {
		if i, left := p.frameAt(c.at); i != c.i || left != c.left {
			t.Errorf("frameAt(%v) = %d, %v; want %d, %v", c.at, i, left, c.i, c.left)
		}
	}
	still := &pictureFrames{frames: make([]*image.NRGBA, 1)}
	if i, left := still.frameAt(time.Hour); i != 0 || left != 0 {
		t.Errorf("a still asks for frame %d in %v", i, left)
	}
}

// A GIF's frames build on one another, a delay under 2 hundredths shows
// for gifMinDelay, and a frame disposed to the background is gone from the
// next.
func TestGIFFramesComposite(t *testing.T) {
	pal := color.Palette{color.Transparent, color.NRGBA{R: 255, A: 255}, color.NRGBA{G: 255, A: 255}}
	left := image.NewPaletted(image.Rect(0, 0, 1, 1), pal)
	left.SetColorIndex(0, 0, 1)
	right := image.NewPaletted(image.Rect(1, 0, 2, 1), pal)
	right.SetColorIndex(1, 0, 2)
	g := &gif.GIF{Image: []*image.Paletted{left, right, right}, Delay: []int{0, 20, 5},
		Disposal: []byte{gif.DisposalNone, gif.DisposalBackground, gif.DisposalNone}, Config: image.Config{Width: 2, Height: 1}}
	p := gifFrames(g)
	if len(p.frames) != 3 || p.total != 350*time.Millisecond {
		t.Fatalf("%d frames over %v", len(p.frames), p.total)
	}
	if c := p.frames[1].NRGBAAt(0, 0); c.R != 255 {
		t.Errorf("frame 1 lost frame 0: %v", c)
	}
	if c := p.frames[2].NRGBAAt(0, 0); c.R != 255 {
		t.Errorf("frame 2 lost frame 0: %v", c)
	}
}

// Black on a black ground lights no dot; white lights every one, in the
// theme's hot colour when Colours is Theme.
func TestPaintPictureLightsWhatIsAboveTheGround(t *testing.T) {
	ground := color.NRGBA{A: 255}
	for _, colours := range []string{coloursPicture, coloursTheme} {
		look := defaultPictureLook()
		look.Colours, look.Glow = colours, 0
		pp := picturePaint{look: look, ground: ground, ink: color.NRGBA{R: 200, A: 255}, hot: color.NRGBA{R: 255, G: 255, B: 255, A: 255}}
		for _, c := range []struct {
			sample cellSample
			lit    bool
		}{{cellSample{a: 1}, false}, {cellSample{r: 1, g: 1, b: 1, a: 1}, true}} {
			img := image.NewRGBA(image.Rect(0, 0, 4, 4))
			cells := make([]cellSample, 16)
			for i := range cells {
				cells[i] = c.sample
			}
			paintPicture(img, cells, 4, 4, 4, pp, 0)
			for i := 3; i < len(img.Pix); i += 4 {
				if lit := img.Pix[i] != 0; lit != c.lit {
					t.Fatalf("%s: %+v lit = %v at pixel %d", colours, c.sample, lit, i/4)
				}
			}
			if c.lit && colours == coloursTheme && (img.Pix[0] != 255 || img.Pix[1] != 255) {
				t.Errorf("white in Theme painted %v, want hot", img.Pix[:4])
			}
		}
	}
}

// A GIF plays only while its pane's backdrop moves, as Grain's field does:
// held still it keeps its frame, and moving again it goes on from there.
func TestPictureGIFHoldsStillAndGoesOn(t *testing.T) {
	frame := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src := &pictureFrames{frames: []*image.NRGBA{frame, frame}, delays: []time.Duration{time.Second, time.Second}, total: 2 * time.Second}
	p := &pictures{look: pictureLook{Path: "a.gif"}, src: src, read: "a.gif"}
	moving := true
	r := newFrameRig(image.Pt(400, 300), func(gtx C, th *ui.Theme) {
		p.layout(gtx, th, "p", image.Pt(300, 200), th.Background, 1, 1, moving)
	})
	r.frame()
	moving = false
	for range 12 {
		r.now = r.now.Add(ui.StillFrame)
		r.frame()
	}
	if got := p.byID["p"].painted.frame; got != 0 {
		t.Fatalf("a still pane's GIF showed frame %d, want 0", got)
	}
	moving = true
	r.frame()
	for range 8 {
		r.now = r.now.Add(ui.StillFrame)
		r.frame()
	}
	if got := p.byID["p"].painted.frame; got != 1 {
		t.Fatalf("moving again for a second it showed frame %d, want 1", got)
	}
}
