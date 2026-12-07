package main

import (
	"image"
	"image/color"
	"math"
)

// pictureLevels is how many steps each channel of a Picture dot takes: with
// fewer, the dither swapped neighbouring dots between far colours and the
// picture read as noise (the user compared it with sikemux's).
const pictureLevels = 16

// Glow is the picture's parts brighter than glowFrom, blurred over up to
// glowReach cells at Glow size 1, and glowGain bright at Glow 1.
const (
	glowFrom  = 0.6
	glowReach = 24
	glowGain  = 1.5
)

var (
	bayer2 = bayerOf(2)
	bayer4 = bayerOf(4)
)

// bayerOf is the n x n Bayer threshold, n a power of two, each entry
// centred in its 1/n² step.
func bayerOf(n int) [][]float64 {
	k := [][]int{{0}}
	for s := 1; s < n; s *= 2 {
		next := make([][]int, 2*s)
		for y := range next {
			next[y] = make([]int, 2*s)
			for x := range next[y] {
				next[y][x] = 4*k[y%s][x%s] + [2][2]int{{0, 2}, {3, 1}}[y/s][x/s]
			}
		}
		k = next
	}
	m := make([][]float64, n)
	for y := range m {
		m[y] = make([]float64, n)
		for x := range m[y] {
			m[y][x] = (float64(k[y][x]) + 0.5) / float64(n*n)
		}
	}
	return m
}

// noiseSeed sets the Noise pattern apart from the Grain field's own hashes.
const noiseSeed = 7

// threshold is the dither's cut at cell x, y for pattern.
func threshold(pattern string, x, y int) float64 {
	switch pattern {
	case patternBayer2:
		return bayer2[y&1][x&1]
	case patternBayer4:
		return bayer4[y&3][x&3]
	case patternBayer8:
		return bayer8[y&7][x&7]
	}
	return hash2(x, y, noiseSeed)
}

// picturePaint is what a Picture is painted with: its look, the pane's
// ground, and the ink Theme or Custom dither in, which goes toward hot at
// its brightest.
type picturePaint struct {
	look        pictureLook
	ground, ink color.NRGBA
	hot         color.NRGBA
}

// paintPicture paints the first paintRows of cells, cols x rows of them, into
// img, a pixel a cell, lit cells in their colour and the rest transparent.
// cover is 1 for a pane's band, faded by backdropFade, and 0 for all of it.
func paintPicture(img *image.RGBA, cells []cellSample, cols, rows, paintRows int, pp picturePaint, cover float64) {
	glow := glowOf(cells, cols, rows, pp.look)
	ramp := [3]color.NRGBA{pp.ground, pp.ink, pp.hot}
	for y := range paintRows {
		keep := 1 - cover*(1-backdropFade((float64(y)+0.5)/float64(rows)))
		row := img.Pix[y*img.Stride:]
		for x := range cols {
			i := y*cols + x
			s := cells[i]
			var gl float64
			if glow != nil {
				gl = float64(glow[i]) * keep
			}
			p := row[4*x : 4*x+4 : 4*x+4]
			c, lit := pp.dot(s, float64(s.a)*keep, gl, threshold(pp.look.Pattern, x, y), &ramp)
			if !lit {
				p[0], p[1], p[2], p[3] = 0, 0, 0, 0
				continue
			}
			p[0], p[1], p[2], p[3] = c.R, c.G, c.B, 255
		}
	}
}

// dot is the colour of a cell showing s at alpha a with gl of glow, cut at
// t; a cell the dither leaves on the ground is not lit.
func (pp picturePaint) dot(s cellSample, a, gl, t float64, ramp *[3]color.NRGBA) (color.NRGBA, bool) {
	if pp.look.Colours != coloursPicture {
		v := min(1, pp.adjust(cellLuminance(s))*a+gl)
		k := min(2, int(math.Floor(v*2+t)))
		return ramp[k], k > 0
	}
	ch := func(src float32, ground uint8) (uint8, bool) {
		g := float64(ground) / 255
		q := max(0, min(1, (pp.adjust(float64(src))-g)*a+gl)/(1-g))
		n := min(pictureLevels-1, int(math.Floor(q*(pictureLevels-1)+t)))
		return uint8(math.Round((g + float64(n)/(pictureLevels-1)*(1-g)) * 255)), n > 0
	}
	r, lr := ch(s.r, pp.ground.R)
	g, lg := ch(s.g, pp.ground.G)
	b, lb := ch(s.b, pp.ground.B)
	return color.NRGBA{R: r, G: g, B: b, A: 255}, lr || lg || lb
}

// adjust applies Contrast and Brightness to v, from 0 to 1.
func (pp picturePaint) adjust(v float64) float64 {
	return clampUnit((v-0.5)*(1+pp.look.Contrast) + 0.5 + pp.look.Brightness)
}

func cellLuminance(s cellSample) float64 {
	return 0.2126*float64(s.r) + 0.7152*float64(s.g) + 0.0722*float64(s.b)
}

// glowOf is how much glow each cell gets, nil with Glow at 0: the parts past
// glowFrom, box-blurred twice.
func glowOf(cells []cellSample, cols, rows int, l pictureLook) []float32 {
	if l.Glow == 0 {
		return nil
	}
	g := make([]float32, len(cells))
	for i, s := range cells {
		g[i] = float32(max(0, cellLuminance(s)-glowFrom) / (1 - glowFrom) * float64(s.a))
	}
	r := 1 + int(math.Round(l.GlowSize*glowReach))
	for range 2 {
		boxBlur(g, cols, rows, r, 1, cols)
		boxBlur(g, rows, cols, r, cols, 1)
	}
	gain := float32(l.Glow * glowGain)
	for i := range g {
		g[i] *= gain
	}
	return g
}

// boxBlur blurs g over a radius of r along lines of length cells, step
// apart, the lines stride apart; past an end it repeats the end.
func boxBlur(g []float32, length, lines, r, step, stride int) {
	line := make([]float32, length)
	at := func(o, k int) float32 { return g[o+min(length-1, max(0, k))*step] }
	n := float32(2*r + 1)
	for l := range lines {
		o := l * stride
		var sum float32
		for k := -r; k <= r; k++ {
			sum += at(o, k)
		}
		for k := range length {
			line[k] = sum / n
			sum += at(o, k+r+1) - at(o, k-r)
		}
		for k := range length {
			g[o+k*step] = line[k]
		}
	}
}
