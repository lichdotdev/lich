package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

const (
	// base-ui's OPEN_DELAY and closeDelay: lich mounts no TooltipProvider,
	// so every trigger waits the full delay and closes at once.
	tooltipOpenDelay = 600 * time.Millisecond
	// tw-animate-css's animate-in/animate-out default.
	tooltipDuration = 150 * time.Millisecond
	// The border's share of PopoverForeground over the popover: a 10% theme
	// Border on the popover's own fill would not set the bubble apart.
	tooltipBorderMix = 0.08
)

var (
	tooltipSideOffset         = Space(1)  // sideOffset = 4
	tooltipMaxWidth           = Space(80) // max-w-xs
	tooltipPadX               = Space(2.5)
	tooltipPadY               = Space(1.5)
	tooltipSlide              = Space(2) // slide-in-from-*-2
	tooltipBorder     unit.Dp = 1        // the bubble's border
)

// Tooltip is the caller-owned state of one trigger's tooltip.
type Tooltip struct {
	hovered bool
	// pressed holds the tooltip shut after a press until the pointer leaves,
	// as base-ui's trigger does.
	pressed bool
	hoverAt time.Time
	shown   transition
	// origin is the trigger's top-left in window space, read off events
	// that carry a position: a Cancel's is zero. Enter carries it, so the
	// trigger takes no motion and moving over it draws no frame.
	origin image.Point
}

func (t *Tooltip) update(gtx C) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: t, Kinds: pointer.Enter | pointer.Leave | pointer.Press | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter:
			t.origin = windowOrigin(e)
			t.hovered, t.hoverAt = true, gtx.Now
		case pointer.Leave, pointer.Cancel:
			t.hovered, t.pressed = false, false
			t.shown.set(gtx, false)
		case pointer.Press:
			t.origin = windowOrigin(e)
			t.pressed = true
			t.shown.set(gtx, false)
		}
	}
	if !t.hovered || t.pressed || t.shown.open {
		return
	}
	if due := t.hoverAt.Add(tooltipOpenDelay); gtx.Now.Before(due) {
		gtx.Execute(op.InvalidateCmd{At: due})
		return
	}
	t.shown.set(gtx, true)
}

// TooltipStyle draws a shadcn Tooltip over a trigger widget.
type TooltipStyle struct {
	State *Tooltip
	Root  *Root
	Side  Side
	// Offset is the room between the trigger and the bubble, 4 when 0: past a
	// control that stands on that side of the trigger.
	Offset unit.Dp
	// Within, in the trigger's coordinates, keeps the bubble inside it as well
	// as inside the window; empty is the window alone.
	Within image.Rectangle
	align  align
	// Content is the bubble's body, at most max-w-xs wide inside the
	// padding; nil draws the trigger bare, as Hint does for an empty label.
	Content layout.Widget
	theme   *Theme
}

// AtStart lines the bubble's start up with the trigger's, not their middles.
func (t TooltipStyle) AtStart() TooltipStyle { t.align = alignStart; return t }

// Tooltip is Hint: a few words on a popover bubble on top of the trigger.
func (th *Theme) Tooltip(root *Root, state *Tooltip, label string) TooltipStyle {
	th = th.Floating()
	t := TooltipStyle{State: state, Root: root, theme: th}
	if label != "" {
		text := th.On(th.Popover).Text(TextXS, label)
		text.MaxLines = 0
		t.Content = text.Layout
	}
	return t
}

// TooltipCard is a tooltip with several lines; content draws its own text, in
// PopoverForeground at TextXS to match, with th.On(th.Popover).
func (th *Theme) TooltipCard(root *Root, state *Tooltip, content layout.Widget) TooltipStyle {
	return TooltipStyle{State: state, Root: root, Content: content, theme: th.Floating()}
}

// Layout draws trigger, then the bubble deferred above everything else.
func (t TooltipStyle) Layout(gtx C, trigger layout.Widget) D {
	if t.Content == nil {
		return trigger(gtx)
	}
	t.State.update(gtx)
	dims := trigger(gtx)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	// Passes so the trigger's own Clickable, laid out below, still gets
	// its presses.
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, t.State)
	pass.Pop()
	area.Pop()
	if p, ok := t.State.shown.progress(gtx, tooltipDuration); ok {
		t.drawBubble(gtx, dims.Size, p)
	}
	return dims
}

func (t TooltipStyle) colors() (bg, border color.NRGBA) {
	if isLight(t.theme) {
		return t.theme.Popover, t.theme.On(t.theme.Popover).FloatEdge()
	}
	return t.theme.Popover, MixOKLab(t.theme.Popover, t.theme.PopoverForeground, tooltipBorderMix)
}

func (t TooltipStyle) drawBubble(gtx C, triggerSize image.Point, progress float32) {
	if t.Offset == 0 {
		t.Offset = tooltipSideOffset
	}
	m := tooltipMetrics{offset: gtx.Dp(t.Offset), border: gtx.Dp(tooltipBorder)}
	inset := image.Pt(m.border+gtx.Dp(tooltipPadX), m.border+gtx.Dp(tooltipPadY))
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(tooltipMaxWidth)-2*inset.X, t.Root.window.Y)}
	macro := op.Record(gtx.Ops)
	content := t.Content(cgtx)
	body := macro.Stop()

	size := content.Size.Add(inset.Mul(2))
	window := image.Rectangle{Max: t.Root.window}.Sub(t.State.origin)
	if !t.Within.Empty() {
		window = window.Intersect(t.Within)
	}
	place := popupPlace{side: t.Side, align: t.align, sideOffset: t.Offset}
	box, side := place.box(gtx, image.Rectangle{Max: triggerSize}, size, window)
	pl := m.anchor(side, box, triggerSize)
	bg, border := t.colors()

	macro = op.Record(gtx.Ops)
	op.Offset(pl.box.Min).Add(gtx.Ops)
	slide := pl.towardTrigger.Mul(float32(gtx.Dp(tooltipSlide)) * (1 - progress))
	scale := zoomFrom + (1-zoomFrom)*progress
	motion := f32.Affine2D{}.Scale(pl.origin, f32.Pt(scale, scale)).Offset(slide)
	op.Affine(motion).Add(gtx.Ops)
	t.cover(gtx, m, motion, pl, size)
	opacity := paint.PushOpacity(gtx.Ops, progress)
	ElevationLow.Paint(gtx, t.theme, size, gtx.Dp(RadiusMenu))
	rect := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(RadiusMenu))
	paint.FillShape(gtx.Ops, bg, rect.Op(gtx.Ops))
	if m.border > 0 {
		paint.FillShape(gtx.Ops, border, clip.Stroke{Path: rect.Path(gtx.Ops), Width: float32(m.border)}.Op())
	}
	offset := op.Offset(inset).Push(gtx.Ops)
	body.Add(gtx.Ops)
	offset.Pop()
	opacity.Pop()
	op.Defer(gtx.Ops, macro.Stop())
}

// cover leaves the bubble uncovered where it stands this frame.
func (t TooltipStyle) cover(gtx C, m tooltipMetrics, motion f32.Affine2D, pl tooltipPlacement, size image.Point) {
	at := pl.box.Min.Add(t.State.origin)
	ring := (m.border + 1) / 2
	t.Root.popups = append(t.Root.popups, coverOf(motion, at, size, gtx.Dp(RadiusMenu), ring))
}

// tooltipMetrics are the positioner's distances in pixels.
type tooltipMetrics struct {
	offset, border int
}

type tooltipPlacement struct {
	box image.Rectangle // trigger-local
	// origin (base-ui's --transform-origin, the anchor point the zoom grows
	// from) is bubble-local.
	origin        f32.Point
	towardTrigger f32.Point
}

// anchor sets where the bubble grows from: the trigger's center along the
// top and bottom sides, kept inside the bubble, and the middle of the others.
func (m tooltipMetrics) anchor(side Side, box image.Rectangle, trigger image.Point) tooltipPlacement {
	size := box.Size()
	pl := tooltipPlacement{box: box}
	if side.vertical() {
		x := float32(max(min(trigger.X/2-box.Min.X, size.X), 0))
		if side == SideTop {
			pl.origin = f32.Pt(x, float32(size.Y+m.offset))
			pl.towardTrigger = f32.Pt(0, 1)
		} else {
			pl.origin = f32.Pt(x, float32(-m.offset))
			pl.towardTrigger = f32.Pt(0, -1)
		}
		return pl
	}
	y := float32(size.Y) / 2
	if side == SideLeft {
		pl.origin = f32.Pt(float32(size.X+m.offset), y)
		pl.towardTrigger = f32.Pt(1, 0)
	} else {
		pl.origin = f32.Pt(float32(-m.offset), y)
		pl.towardTrigger = f32.Pt(-1, 0)
	}
	return pl
}
