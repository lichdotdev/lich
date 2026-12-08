package ui

import (
	"image"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
)

// textareaPadY is shadcn's textarea py-2; its px is the Input's.
var (
	textareaPadY      = Space(2)
	textareaMinHeight = Space(16) // min-h-16
)

// TextareaStyle draws shadcn's Textarea around a caller-owned Editor. It is
// field-sizing-content: as tall as its text, at least min-h-16, and at most
// MaxHeight or the maximum height constraint, whichever is lower; past it
// the editor scrolls.
type TextareaStyle struct {
	Editor *widget.Editor
	// Resize is resize-y: a grip in the corner that drags the height. nil is
	// resize-none.
	Resize *TextareaResize
	// MaxHeight is max-h-*, the frame's ceiling; 0 leaves the constraint as
	// the only one, which a scrolling list never sets.
	MaxHeight unit.Dp
	// MinHeight is min-h-*, the frame's floor when above min-h-16; the
	// ceiling wins over it.
	MinHeight unit.Dp
	// Scrollbar is the bar shown while the text overflows, draggable as a
	// list's; nil scrolls with the wheel and the caret alone.
	Scrollbar *widget.Scrollbar
	// Head and Foot are drawn inside the frame over and under the text, full
	// width, and their height comes out of MaxHeight.
	Head, Foot func(gtx C) D
	// Radius is the frame's corner, RadiusMD when 0.
	Radius unit.Dp
	// Size and Leading set the text's size and line height, TextSM and its
	// Tailwind leading when 0; PadX and PadY set the room around the text,
	// the Input's and py-2 when 0.
	Size, Leading unit.Sp
	PadX, PadY    unit.Dp
	// PadRight, when wider than PadX, is the room on the right instead: the
	// text wraps short of a control drawn in the frame's corner.
	PadRight unit.Dp

	Placeholder string
	Width       unit.Dp // 0 is w-full
	Mono        bool
	Disabled    bool
	Invalid     bool
	// Bare draws no box at all and gives up the floor of min-h-16: the text
	// field of a box the caller draws, one line tall until it is written in.
	Bare bool
	// Compact gives up the floor of min-h-16 but keeps the box: one line tall
	// until it is written in, growing with the text up to MaxHeight.
	Compact bool
	// Steady draws the frame the same focused and not, with no ring and the
	// resting border: the blinking caret is what says the keyboard is there.
	Steady bool
	// History, when set, gives the field Ctrl+Z, Cmd+Z, and redo.
	History *EditHistory
	theme   *Theme
}

// Textarea is a default textarea over editor.
func (th *Theme) Textarea(editor *widget.Editor, placeholder string) TextareaStyle {
	return TextareaStyle{Editor: editor, Placeholder: placeholder, theme: th}
}

func (s TextareaStyle) Layout(gtx C) D {
	if s.Disabled {
		gtx = gtx.Disabled()
	}
	s.Editor.SingleLine = false
	if s.History != nil {
		s.History.Handle(gtx, s.Editor)
	}
	gtx.Constraints.Max.X = inputWidth(gtx, s.Width)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	if s.MaxHeight > 0 {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(s.MaxHeight))
	}
	field := inputText{theme: s.theme, editor: s.Editor, placeholder: s.Placeholder, size: TextSM, leading: s.Leading,
		font: font.Font{Typeface: s.theme.Sans}, padLeft: inputPadX, padRight: inputPadX, padY: textareaPadY,
		minHeight: max(textareaMinHeight, min(s.MinHeight, gtx.Metric.PxToDp(gtx.Constraints.Max.Y)))}
	if s.Bare || s.Compact {
		field.minHeight = s.MinHeight
	}
	if s.Mono {
		field.font.Typeface = s.theme.Mono
	}
	if s.Size > 0 {
		field.size = s.Size
	}
	if s.PadX > 0 {
		field.padLeft, field.padRight = s.PadX, s.PadX
	}
	if s.PadY > 0 {
		field.padY = s.PadY
	}
	field.padRight = max(field.padRight, s.PadRight)
	r := s.Resize
	if r != nil {
		floor := max(gtx.Dp(textareaMinHeight), gtx.Constraints.Min.Y)
		if h := r.update(gtx, floor, gtx.Constraints.Max.Y); h > 0 {
			gtx.Constraints.Max.Y = h
			field.minHeight = unit.Dp(float32(h) / gtx.Metric.PxPerDp)
		}
	}
	st := inputState{invalid: s.Invalid, disabled: s.Disabled, radius: s.Radius, steady: s.Steady, bare: s.Bare}
	d := inputFrame(gtx, s.theme, s.Editor, st, false, func(gtx C) D { return s.body(gtx, field) })
	if s.History != nil {
		s.History.observe(gtx.Now, s.Editor)
	}
	if s.Scrollbar != nil {
		s.layoutScrollbar(gtx, d.Size)
	}
	if r != nil {
		r.layout(gtx, s.theme, d.Size)
	}
	return d
}

// body is Head, the text, then Foot under it.
func (s TextareaStyle) body(gtx C, field inputText) D {
	if s.Head == nil && s.Foot == nil {
		return field.layout(gtx, 0)
	}
	gtx.Constraints.Min.Y = 0
	head, headCall := recordPart(gtx, s.Head)
	foot, footCall := recordPart(gtx, s.Foot)
	headCall.Add(gtx.Ops)
	gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-head.Y-foot.Y, 0)
	off := op.Offset(image.Pt(0, head.Y)).Push(gtx.Ops)
	d := field.layout(gtx, 0)
	off.Pop()
	defer op.Offset(image.Pt(0, head.Y+d.Size.Y)).Push(gtx.Ops).Pop()
	footCall.Add(gtx.Ops)
	return D{Size: image.Pt(d.Size.X, head.Y+d.Size.Y+foot.Y)}
}

// recordPart lays w out into a macro, nothing for no w.
func recordPart(gtx C, w layout.Widget) (image.Point, op.CallOp) {
	if w == nil {
		return image.Point{}, op.CallOp{}
	}
	macro := op.Record(gtx.Ops)
	d := w(gtx)
	return d.Size, macro.Stop()
}

// layoutScrollbar draws the bar over the right padding of a frame of size,
// which is as wide as it, and applies its drag to the editor. It stops short
// of the resize grip.
func (s TextareaStyle) layoutScrollbar(gtx C, size image.Point) {
	ed := s.Editor
	overflow := ed.ScrollBounds().Max.Y
	if overflow <= 0 {
		return
	}
	view := float32(max(size.Y-2*gtx.Dp(textareaPadY), 1))
	content := view + float32(overflow)
	start := float32(ed.ScrollOff().Y) / content
	bar := s.theme.scrollbar(s.Scrollbar)
	track := size.Y
	if s.Resize != nil {
		track -= gtx.Dp(textareaGrip)
	}
	width := gtx.Dp(bar.Width())
	defer op.Offset(image.Pt(size.X-width, 0)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(width, track))
	bar.Layout(gtx, layout.Vertical, start, start+view/content)
	if delta := s.Scrollbar.ScrollDistance(); delta != 0 {
		ed.ScrollRel(0, int(delta*content))
		gtx.Execute(op.InvalidateCmd{})
	}
}

// textareaGrip is the side of the square in the bottom-right corner that
// takes the resize drag, about Chromium's own resizer.
var textareaGrip = Space(3)

// TextareaResize is a resize-y textarea's grip and the height it was dragged
// to. The caller keeps it beside the Editor; until the first drag the field
// grows with its text, and after it the height holds and the text scrolls,
// as the inline height a drag writes overrides field-sizing-content.
type TextareaResize struct {
	height unit.Dp // 0 until dragged

	dragging bool
	pressY   float32
	// laidOut is the px height the last Layout drew, the box the grip's
	// pointer positions were taken in; pressLaidOut is it at the press.
	laidOut, pressLaidOut int
}

// update reads the frame's drag and returns the px height to lay out, 0
// while the field still sizes to its text, clamped to [floor, ceiling].
func (r *TextareaResize) update(gtx C, floor, ceiling int) int {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: r, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			r.dragging, r.pressY, r.pressLaidOut = true, e.Position.Y, r.laidOut
		case pointer.Drag, pointer.Release:
			if !r.dragging {
				continue
			}
			// The grip travels with the bottom edge, so the positions it
			// reports lag the pointer by how far the edge has moved.
			travel := e.Position.Y - r.pressY + float32(r.laidOut-r.pressLaidOut)
			r.height = unit.Dp(float32(r.pressLaidOut)+travel) / unit.Dp(gtx.Metric.PxPerDp)
			r.dragging = e.Kind != pointer.Release
		case pointer.Cancel:
			r.dragging = false
		}
	}
	if r.height == 0 {
		return 0
	}
	return min(max(gtx.Dp(r.height), floor), ceiling)
}

// layout draws the grip's two diagonal strokes in the corner of a field of
// size and takes the pointer over them, above the field's own handlers.
func (r *TextareaResize) layout(gtx C, th *Theme, size image.Point) {
	r.laidOut = size.Y
	g := gtx.Dp(textareaGrip)
	defer op.Offset(size.Sub(image.Pt(g, g))).Push(gtx.Ops).Pop()
	stroke := float32(gtx.Dp(inputBorderWidth))
	edge := float32(g) - 2*stroke
	var path clip.Path
	path.Begin(gtx.Ops)
	for _, from := range []float32{stroke * 2, float32(g) / 2} {
		path.MoveTo(f32.Pt(edge, from))
		path.LineTo(f32.Pt(from, edge))
	}
	paint.FillShape(gtx.Ops, Alpha(th.Palette.MutedForeground, textareaGripAlpha), clip.Stroke{Path: path.End(), Width: stroke}.Op())
	defer clip.Rect{Max: image.Pt(g, g)}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, r)
	pointer.CursorRowResize.Add(gtx.Ops)
}

// textareaGripAlpha keeps the grip a hint, under the placeholder's weight.
const textareaGripAlpha = 0.6
