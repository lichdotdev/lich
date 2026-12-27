package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"image"
	"image/draw"
	"image/png"
	"log"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
)

// A bot's look is a pixel-art character (api.Looks), one sprite sheet per
// look: a row per pose, frames left to right, as botlooks/<look>.json lays it.

//go:embed botlooks
var lookFiles embed.FS

// The poses a sheet carries; idle's first frame is the still a look rests on.
const (
	poseIdle    = "idle"
	poseWorking = "working"
	poseWaiting = "waiting"
	poseQuiet   = "quiet"
	posePaused  = "paused"
	poseDone    = "done"
)

// lookSize and lookLarge are the two sizes a look is drawn at: a sheet's frame
// is 32 px, and only a whole multiple of it keeps every pixel square.
var (
	lookSize  = unit.Dp(32)
	lookLarge = unit.Dp(64)
)

type lookPose struct {
	Row    int  `json:"row"`
	Frames int  `json:"frames"`
	MS     int  `json:"ms"`
	Loop   bool `json:"loop"`
}

type lookSheet struct {
	Frame struct {
		W int `json:"w"`
		H int `json:"h"`
	} `json:"frame"`
	States map[string]lookPose `json:"states"`
	// Variants are the rows the eyes play outside a state: the glances a
	// bot's row rests on and the blink and wink its hover plays.
	Variants map[string]lookPose `json:"idle_variants"`
	op       paint.ImageOp
}

// lookSheets are the decoded sheets by look, nil for a look the set lacks;
// only the UI goroutine touches it.
var lookSheets = map[string]*lookSheet{}

func sheetOf(look string) *lookSheet {
	if s, ok := lookSheets[look]; ok {
		return s
	}
	s, err := readSheet(look)
	if err != nil {
		log.Printf("bots: look %q: %v", look, err)
	}
	lookSheets[look] = s
	return s
}

func readSheet(look string) (*lookSheet, error) {
	meta, err := lookFiles.ReadFile("botlooks/" + look + ".json")
	if err != nil {
		return nil, err
	}
	var s lookSheet
	if err := json.Unmarshal(meta, &s); err != nil {
		return nil, err
	}
	data, err := lookFiles.ReadFile("botlooks/" + look + ".png")
	if err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	s.op = paint.NewImageOp(rgba)
	s.op.Filter = paint.FilterNearest
	return &s, nil
}

// pose is the row named name, a state's or a variant's.
func (s *lookSheet) pose(name string) (lookPose, bool) {
	if p, ok := s.States[name]; ok {
		return p, true
	}
	p, ok := s.Variants[name]
	return p, ok
}

// botPose is what a bot's look plays: the pose, and since when, from frame
// from on; still is a pose held on frame from, which asks for no frames.
type botPose struct {
	name  string
	since time.Time
	still bool
	from  int
}

// poseOf is the pose of a bot whose session has status, held for age; the
// turn ended idle ago (idled false when the window never saw it end), paused
// when its routines are, and quietAt the last routine run that ended with
// nothing to say.
func poseOf(status string, age time.Duration, paused bool, idle time.Duration, idled bool, quietAt, now time.Time) botPose {
	switch {
	case status == statusWaiting:
		return botPose{name: poseWaiting, since: now.Add(-age)}
	case status == statusBusy:
		return botPose{name: poseWorking, since: now.Add(-age)}
	case paused:
		// A pause lasts hours: its pose holds still rather than redraw the
		// window all that time.
		return botPose{name: posePaused, still: true}
	case !quietAt.IsZero() && now.Sub(quietAt) < ui.MotionSpan(posePlay):
		return botPose{name: poseQuiet, since: quietAt}
	case status == statusDone && idled && idle < ui.MotionSpan(posePlay):
		return botPose{name: poseDone, since: now.Add(-idle)}
	}
	return botPose{name: poseIdle, still: true}
}

// posePlay is how long a pose that marks a moment (done, quiet) plays before
// the look rests: one pass of the longest such row.
const posePlay = 2 * time.Second

// pickedPose is rest, or the done hop from at while a pick made at at still
// plays: a look answers the click that chose it.
func pickedPose(at, now time.Time, rest botPose) botPose {
	if !at.IsZero() && now.Sub(at) >= 0 && now.Sub(at) < ui.MotionSpan(posePlay) {
		return botPose{name: poseDone, since: at}
	}
	return rest
}

// lookFrame is the frame of pose p at now, and when the next one is due; a
// zero next is a frame held.
func lookFrame(pose lookPose, p botPose, now time.Time) (frame int, next time.Time) {
	if p.still || ui.ReduceMotion || pose.Frames < 2 || pose.MS <= 0 {
		return p.from, time.Time{}
	}
	step := time.Duration(pose.MS) * time.Millisecond
	n := int(now.Sub(p.since) / step)
	if !pose.Loop && p.from+n >= pose.Frames {
		return 0, time.Time{}
	}
	return (p.from + n) % pose.Frames, p.since.Add(time.Duration(n+1) * step)
}

// drawLook paints look in pose p, size square at lookScale of the frame,
// centred in what is left over; a look the set lacks paints nothing.
func drawLook(gtx C, look string, p botPose, size unit.Dp) D {
	return drawSprite(gtx, look, p, size, lookScale)
}

// drawFullLook is drawLook filling its box whatever the scale, the drawing's
// choice for a chat's 48dp face: uneven pixels at 1x, never smoothed.
func drawFullLook(gtx C, look string, p botPose, size unit.Dp) D {
	return drawSprite(gtx, look, p, size, func(box, frame int) float32 { return float32(box) / float32(frame) })
}

func drawSprite(gtx C, look string, p botPose, size unit.Dp, scale func(box, frame int) float32) D {
	box := gtx.Dp(size)
	d := D{Size: image.Pt(box, box)}
	s := sheetOf(look)
	if s == nil || s.Frame.W == 0 {
		return d
	}
	pose, ok := s.pose(p.name)
	if !ok || pose.Frames == 0 {
		p, pose = botPose{name: poseIdle, still: true}, s.States[poseIdle]
	}
	frame, next := lookFrame(pose, p, gtx.Now)
	if !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: next})
	}
	k := scale(box, s.Frame.W)
	w, h := int(float32(s.Frame.W)*k), int(float32(s.Frame.H)*k)
	defer op.Offset(image.Pt((box-w)/2, (box-h)/2)).Push(gtx.Ops).Pop()
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(k, k))).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(s.Frame.W, s.Frame.H)}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(-frame*s.Frame.W, -pose.Row*s.Frame.H)).Push(gtx.Ops).Pop()
	s.op.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	return d
}

// lookScale is how much a frame side px wide grows to fill box: a whole
// multiple, so the pixels stay square, or under one when the box is smaller
// than a frame, as a 22dp face on a 1x screen is, so the face never spills
// past its box onto the line around it.
func lookScale(box, frame int) float32 {
	if box < frame {
		return float32(box) / float32(frame)
	}
	return float32(box / frame)
}

// lookWidget is drawLook as a widget.
func lookWidget(look string, p botPose, size unit.Dp) layout.Widget {
	return func(gtx C) D { return drawLook(gtx, look, p, size) }
}
