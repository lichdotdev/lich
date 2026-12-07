package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
)

// The Picture backdrop dithers the user's own picture onto the same lattice
// of dots as Grain (backdrop-picture mockup, dots-mvp.html): every dot is lit,
// and the dither picks its colour, not whether it shows.

// pictureLook is the Picture backdrop's setting, stored as one JSON value.
type pictureLook struct {
	Path       string  `json:"path,omitempty"`
	Strength   float64 `json:"strength"`
	Covers     string  `json:"covers"`
	Colours    string  `json:"colours"`
	Custom     string  `json:"custom"`
	Pattern    string  `json:"pattern"`
	Dot        int     `json:"dot"`
	Contrast   float64 `json:"contrast"`
	Brightness float64 `json:"brightness"`
	Glow       float64 `json:"glow"`
	GlowSize   float64 `json:"glowSize"`
}

// The values Covers, Colours and Pattern take.
const (
	coversTop       = "top"
	coversWhole     = "whole"
	coloursTheme    = "theme"
	coloursPicture  = "picture"
	coloursCustom   = "custom"
	patternBayer2   = "2x2"
	patternBayer4   = "4x4"
	patternBayer8   = "8x8"
	patternNoise    = "noise"
	pictureDotMin   = 1
	pictureDotMax   = 6
	defaultCustom   = "#f59e0b"
	pictureSliderLo = -1 // contrast and brightness
)

// The look a new Picture starts from, the values the user settled on in the
// mockup.
const (
	defaultPictureStrength = 0.6
	defaultPictureDot      = 2
	defaultPictureGlow     = 0.4
	defaultPictureGlowSize = 0.4
)

func defaultPictureLook() pictureLook {
	return pictureLook{
		Strength: defaultPictureStrength, Covers: coversTop, Colours: coloursPicture, Custom: defaultCustom,
		Pattern: patternNoise, Dot: defaultPictureDot, Glow: defaultPictureGlow, GlowSize: defaultPictureGlowSize,
	}
}

// pictureLookOf reads the stored look: what is missing or out of range, or
// does not parse, is the default's.
func pictureLookOf(stored string) pictureLook {
	l := defaultPictureLook()
	if stored != "" {
		_ = json.Unmarshal([]byte(stored), &l)
	}
	d := defaultPictureLook()
	l.Strength = clampUnit(l.Strength)
	l.Covers = oneOf(l.Covers, d.Covers, coversTop, coversWhole)
	l.Colours = oneOf(l.Colours, d.Colours, coloursTheme, coloursPicture, coloursCustom)
	if _, ok := parseHex(l.Custom); !ok {
		l.Custom = d.Custom
	}
	l.Pattern = oneOf(l.Pattern, d.Pattern, patternBayer2, patternBayer4, patternBayer8, patternNoise)
	l.Dot = min(pictureDotMax, max(pictureDotMin, l.Dot))
	l.Contrast = min(1, max(pictureSliderLo, l.Contrast))
	l.Brightness = min(1, max(pictureSliderLo, l.Brightness))
	l.Glow, l.GlowSize = clampUnit(l.Glow), clampUnit(l.GlowSize)
	return l
}

// stored is l as the setting's value.
func (l pictureLook) stored() string {
	b, err := json.Marshal(l)
	if err != nil {
		return ""
	}
	return string(b)
}

func clampUnit(v float64) float64 { return min(1, max(0, v)) }

// oneOf is v when it is one of allowed, else fallback.
func oneOf(v, fallback string, allowed ...string) string {
	if slices.Contains(allowed, v) {
		return v
	}
	return fallback
}

// parseHex reads #rrggbb.
func parseHex(s string) (color.NRGBA, bool) {
	var r, g, b uint8
	if len(s) != 7 || s[0] != '#' {
		return color.NRGBA{}, false
	}
	if _, err := fmt.Sscanf(strings.ToLower(s[1:]), "%02x%02x%02x", &r, &g, &b); err != nil {
		return color.NRGBA{}, false
	}
	return color.NRGBA{R: r, G: g, B: b, A: 255}, true
}

// pictureLongest is the longest side a picture is kept at once read: a cell
// is a few pixels of a pane, so more only costs every repaint.
const pictureLongest = 1024

// pictureFrames is a decoded picture: one frame for a still, a GIF's frames
// composited in order with how long each shows.
type pictureFrames struct {
	frames []*image.NRGBA
	delays []time.Duration
	total  time.Duration
}

// gifMinDelay is the shortest a GIF frame shows: browsers read 0 and 1
// hundredths as 10, and so does this.
const gifMinDelay = 100 * time.Millisecond

// decodePicture reads the PNG, JPEG or GIF at path.
func decodePicture(path string) (*pictureFrames, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if strings.EqualFold(pathExt(path), ".gif") {
		g, err := gif.DecodeAll(f)
		if err != nil {
			return nil, err
		}
		return gifFrames(g), nil
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	return &pictureFrames{frames: []*image.NRGBA{shrink(img)}, delays: []time.Duration{0}}, nil
}

func pathExt(path string) string {
	if i := strings.LastIndexByte(path, '.'); i >= 0 {
		return path[i:]
	}
	return ""
}

// gifFrames composites g's frames over one another, as its disposal says.
func gifFrames(g *gif.GIF) *pictureFrames {
	bounds := image.Rect(0, 0, g.Config.Width, g.Config.Height)
	canvas := image.NewNRGBA(bounds)
	p := &pictureFrames{}
	for i, fr := range g.Image {
		var prev *image.NRGBA
		disposal := byte(0)
		if i < len(g.Disposal) {
			disposal = g.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			prev = image.NewNRGBA(bounds)
			copy(prev.Pix, canvas.Pix)
		}
		draw.Draw(canvas, fr.Bounds(), fr, fr.Bounds().Min, draw.Over)
		p.frames = append(p.frames, shrink(canvas))
		d := gifMinDelay
		if i < len(g.Delay) && g.Delay[i] > 1 {
			d = time.Duration(g.Delay[i]) * 10 * time.Millisecond
		}
		p.delays = append(p.delays, d)
		p.total += d
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, fr.Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			canvas = prev
		}
	}
	return p
}

// shrink is a copy of img no longer than pictureLongest on either side.
func shrink(img image.Image) *image.NRGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if s := float64(pictureLongest) / float64(max(w, h)); s < 1 {
		w, h = max(1, int(float64(w)*s)), max(1, int(float64(h)*s))
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	xdraw.ApproxBiLinear.Scale(out, out.Bounds(), img, b, draw.Src, nil)
	return out
}

// frameAt is the frame showing t into the picture's loop.
func (p *pictureFrames) frameAt(t time.Duration) (int, time.Duration) {
	if len(p.frames) == 1 || p.total <= 0 {
		return 0, 0
	}
	t %= p.total
	for i, d := range p.delays {
		if t < d {
			return i, d - t
		}
		t -= d
	}
	return 0, p.delays[0]
}

// cellSample is a cell's colour, the picture's pixels under it averaged:
// channels from 0 to 1, colour not premultiplied.
type cellSample struct{ r, g, b, a float32 }

// sampleCover averages src under each of cols x rows cells, the picture
// scaled to cover them all and centred.
func sampleCover(src *image.NRGBA, cols, rows int) []cellSample {
	out := make([]cellSample, cols*rows)
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	s := math.Max(float64(cols)/float64(sw), float64(rows)/float64(sh))
	ox, oy := (float64(sw)*s-float64(cols))/2, (float64(sh)*s-float64(rows))/2
	for y := range rows {
		y0 := min(sh-1, int((float64(y)+oy)/s))
		y1 := max(y0+1, min(sh, int((float64(y+1)+oy)/s)))
		for x := range cols {
			x0 := min(sw-1, int((float64(x)+ox)/s))
			x1 := max(x0+1, min(sw, int((float64(x+1)+ox)/s)))
			out[y*cols+x] = average(src, x0, y0, x1, y1)
		}
	}
	return out
}

// average is the mean of src over [x0,x1) x [y0,y1), its colour weighted by
// alpha.
func average(src *image.NRGBA, x0, y0, x1, y1 int) cellSample {
	var r, g, b, a float32
	for y := y0; y < y1; y++ {
		row := src.Pix[y*src.Stride:]
		for x := x0; x < x1; x++ {
			p := row[4*x : 4*x+4 : 4*x+4]
			w := float32(p[3])
			r, g, b, a = r+float32(p[0])*w, g+float32(p[1])*w, b+float32(p[2])*w, a+w
		}
	}
	n := float32((x1 - x0) * (y1 - y0))
	if a == 0 {
		return cellSample{}
	}
	return cellSample{r: r / a / 255, g: g / a / 255, b: b / a / 255, a: a / n / 255}
}
