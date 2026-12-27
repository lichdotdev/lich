package main

import (
	"image"
	"image/color"
	"math"
	"sync"
	"time"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
)

// pictureGap is the ground between two of a Picture's dots, whatever their
// size: the gap Grain's 2dp dots leave in their 3dp cells.
const pictureGap unit.Dp = 1

// pictures is the Picture backdrop: the look, the picture it names once
// read, and each pane's painting of it.
type pictures struct {
	mu      sync.Mutex
	look    pictureLook
	src     *pictureFrames
	err     error
	read    string // the path src or err came from
	reading string // the path being read
	byID    map[string]*pictureEntry
	// invalidate asks for a frame once a picture is read.
	invalidate func()
}

// pictureEntry is one pane's painting between frames.
type pictureEntry struct {
	size, cells image.Point
	cell, dot   int
	ground      color.NRGBA
	samples     []cellSample
	sampled     int // the frame samples are of, -1 for none
	img         *image.RGBA
	op          paint.ImageOp
	painted     pictureStamp
	fresh       bool
	gaps        op.Ops
	gapCall     op.CallOp
	seenAt      time.Time
	clock       backdropClock
}

// pictureStamp is what an entry's op was painted for.
type pictureStamp struct {
	look   pictureLook
	frame  int
	cover  float32
	ink    color.NRGBA
	frames *pictureFrames
}

// setLook takes l, reading its picture when it names another.
func (p *pictures) setLook(l pictureLook) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.look = l
	if l.Path == "" {
		p.src, p.err, p.read, p.reading = nil, nil, "", ""
		return
	}
	if l.Path == p.read || l.Path == p.reading {
		return
	}
	p.reading = l.Path
	go p.load(l.Path)
}

func (p *pictures) load(path string) {
	src, err := decodePicture(path)
	p.mu.Lock()
	if p.reading == path {
		p.src, p.err, p.read, p.reading = src, err, path, ""
	}
	inv := p.invalidate
	p.mu.Unlock()
	if inv != nil {
		inv()
	}
}

// state is the look, the picture read for it, and why it could not be.
func (p *pictures) state() (pictureLook, *pictureFrames, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.look.Path != p.read {
		return p.look, nil, nil
	}
	return p.look, p.src, p.err
}

// strength is how much of the picture shows behind a pane's text.
func (p *pictures) strength() float32 {
	l, _, _ := p.state()
	return float32(l.Strength)
}

// layout paints id's picture at strength, size big on a pane already filled
// with ground, at gtx's origin: its band
// for cover 1, all of it for 0; an animated one plays while moving, as
// Grain's field does, and holds its frame otherwise.
func (p *pictures) layout(gtx C, th *ui.Theme, id string, size image.Point, ground color.NRGBA, cover, strength float32, moving bool) {
	look, src, _ := p.state()
	if src == nil || size.X <= 0 || size.Y <= 0 {
		return
	}
	if look.Covers == coversWhole {
		cover = 0
	}
	e := p.entry(gtx, id, size, ground, look.Dot)
	frame := e.frame(gtx, src, moving)
	if e.sampled != frame || e.samples == nil {
		e.samples, e.sampled = sampleCover(src.frames[frame], e.cells.X, e.cells.Y), frame
	}
	ink := ui.Over(ground, th.Primary)
	if look.Colours == coloursCustom {
		ink, _ = parseHex(look.Custom)
	}
	rows := e.cells.Y
	if cover == 1 {
		rows = min(rows, int(math.Ceil(float64(rows)*backdropBand)))
	}
	key := pictureStamp{look: look, frame: frame, cover: cover, ink: ink, frames: src}
	if !e.fresh || key != e.painted {
		pp := picturePaint{look: look, ground: ground, ink: ink, hot: mixSRGB(ink, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, backdropHot)}
		paintPicture(e.img, e.samples, e.cells.X, e.cells.Y, rows, pp, float64(cover))
		e.op = paint.NewImageOp(e.img)
		e.op.Filter = paint.FilterNearest
		e.painted, e.fresh = key, true
	}
	defer clip.Rect{Max: image.Pt(min(size.X, e.cells.X*e.cell), min(size.Y, rows*e.cell))}.Push(gtx.Ops).Pop()
	scale := op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(float32(e.cell), float32(e.cell)))).Push(gtx.Ops)
	cells := clip.Rect{Max: image.Pt(e.cells.X, rows)}.Push(gtx.Ops)
	dots := paint.PushOpacity(gtx.Ops, strength)
	e.op.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	dots.Pop()
	cells.Pop()
	scale.Pop()
	e.gapCall.Add(gtx.Ops)
}

// frame is the frame of src the entry shows at gtx.Now, asking, while it
// moves, for the frame that shows the next one.
func (e *pictureEntry) frame(gtx C, src *pictureFrames, moving bool) int {
	if len(src.frames) == 1 {
		return 0
	}
	moving = moving && !ui.ReduceMotion
	e.clock.advance(gtx.Now, moving)
	i, left := src.frameAt(e.clock.moved)
	if moving {
		// the clock moves at most backdropCatchUp a frame, so a longer delay
		// is waited out in steps of it
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(min(left, backdropCatchUp))})
	}
	return i
}

// entry is id's painting for size on ground with dots dot dp wide, built
// again when any of them changed.
func (p *pictures) entry(gtx C, id string, size image.Point, ground color.NRGBA, dot int) *pictureEntry {
	if p.byID == nil {
		p.byID = map[string]*pictureEntry{}
	}
	d := max(1, gtx.Dp(unit.Dp(dot)))
	cell := d + max(1, gtx.Dp(pictureGap))
	e, ok := p.byID[id]
	if !ok || e.size != size || e.cell != cell || e.dot != d || e.ground != ground {
		clock := backdropClock{}
		if ok {
			clock = e.clock
		}
		e = &pictureEntry{size: size, cell: cell, dot: d, ground: ground, sampled: -1, clock: clock}
		e.cells = image.Pt(ceilDiv(size.X, cell), ceilDiv(size.Y, cell))
		e.img = image.NewRGBA(image.Rectangle{Max: e.cells})
		e.gapCall = recordDotGaps(&e.gaps, e.cells, cell, d, ground)
		p.byID[id] = e
	}
	e.seenAt = gtx.Now
	return e
}

// sweep forgets the paintings no frame drew in the backdropKeep before now.
func (p *pictures) sweep(now time.Time) {
	for id, e := range p.byID {
		if now.Sub(e.seenAt) > backdropKeep {
			delete(p.byID, id)
		}
	}
}
