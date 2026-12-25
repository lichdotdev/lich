package ui

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui/icons"
)

// A toast's content: the glyph, the title over its description, and the
// buttons on a row of their own under the text.
var (
	toastItemGap     = Space(2) // glyph to text
	toastContentGap  = Space(0.5)
	toastProgressGap = Space(2)
	toastButtonsGap  = Space(2)
	toastButtonGap   = Space(1.5)
	toastButtonPadX  = Space(2.5)
	// A line under the title: its glyph size-3 with gap-1.
	toastLineGap     = Space(0.5)
	toastLineIcon    = Space(3)
	toastLineIconGap = Space(1)
)

const (
	toastButtonRadius         = RadiusLG
	toastIconSize     unit.Dp = 14
	toastCloseGlyph   unit.Dp = 12
	toastCloseBleed   unit.Dp = 5
	toastTitleLeading unit.Sp = 20 // text-sm's line
)

var toastIcons = map[ToastVariant]*icons.Icon{
	ToastSuccess: icons.Lucide("circle-check"),
	ToastInfo:    icons.Lucide("info"),
	ToastWarning: icons.Lucide("triangle-alert"),
	ToastError:   icons.Lucide("circle-alert"),
}

// toastSlot is where a toast stands in the stack this frame, in pixels.
type toastSlot struct {
	index      int
	own, front float32 // its natural height and the front toast's
	gap        float32
	expanded   bool
	// hidden is one an open pile has no room for.
	hidden bool
}

// toastTarget is the state a toast's CSS transitions head for.
type toastTarget struct {
	y, scale, alpha, height, inside float32
	move, fade                      time.Duration
}

// targetOf is sonner's data-* rules for a toast in slot: collapsed, the
// ones behind the front peek out gap lower and a step smaller at the front
// one's height, their content hidden; expanded, each sits at its offset.
func targetOf(e *toastEntry, s toastSlot) toastTarget {
	behind := s.index > 0
	t := toastTarget{scale: 1, alpha: 1, height: s.own, inside: 1, move: toastTransition, fade: toastTransition}
	switch {
	case s.expanded:
		t.y = e.view.offset
	case behind:
		t.y = s.gap * float32(s.index)
		t.scale = 1 - toastScaleStep*float32(s.index)
		t.height, t.inside = s.front, 0
	}
	if s.hidden || !s.expanded && !visible(s.index) {
		t.alpha = 0
	}
	if !e.removed() || e.view.swipedOut {
		return t
	}
	t.alpha = 0
	switch {
	case !behind:
		t.y = -t.height
	case s.expanded:
		t.y = e.view.offset - t.height
	default:
		t.y, t.scale = toastBehindExitLift*t.height, 1
		t.move, t.fade = toastBehindExit, toastBehindFade
	}
	return t
}

// place measures every toast and moves it toward its target.
func (s ToasterStyle) place(gtx C) {
	t := s.State
	inset := gtx.Dp(toastBorder) + gtx.Dp(toastPadding)
	width := gtx.Dp(toastWidth)
	front := -1
	for _, e := range t.stack.entries {
		s.measure(gtx, e, width-2*inset)
		if front < 0 && !e.removed() {
			front = e.view.bodySize.Y + 2*inset
		}
	}
	expanded := t.hovered || s.Expand || t.stack.focused(gtx)
	slot := toastSlot{front: float32(max(front, 0)), gap: float32(gtx.Dp(toastGap)), expanded: expanded}
	room := float32(s.room(gtx))
	var before float32
	live := 0
	for i, e := range t.stack.entries {
		slot.index, slot.own = i, float32(e.view.bodySize.Y+2*inset)
		slot.hidden = false
		if expanded {
			// one that shows at rest shows open, however little room there is
			slot.hidden = !visible(i) && before+float32(live)*slot.gap+slot.own > room
		}
		if !e.removed() {
			e.view.offset = float32(live)*slot.gap + before
			before += slot.own
			live++
		}
		center, scale, y, h := e.view.animate(gtx, targetOf(e, slot), width, inset, e.Description != "" || e.Progress != nil)
		e.view.place = s.Position.placeOf(center, scale, y, h)
		e.view.canHit = !slot.hidden && (expanded || visible(i)) && !e.removed()
	}
}

// room is how tall an open pile may be: from where it stands to Top, or to the
// window's top, never past it onto what it stands over.
func (s ToasterStyle) room(gtx C) int {
	if !s.Position.bottom() {
		return gtx.Constraints.Max.Y - gtx.Dp(toastOffsetTop)
	}
	floor := s.Bottom
	if floor == 0 {
		floor = gtx.Dp(toastOffsetBottom)
	}
	return gtx.Constraints.Max.Y - floor - s.Top
}

// animate runs the toast's transitions toward tg and works out its box, and
// returns what placing it takes: its center, scale, distance from the stack's
// edge and height. A toast drawn for the first time enters from
// translateY(-100%).
func (v *toastView) animate(gtx C, tg toastTarget, width, inset int, wrapped bool) (center f32.Point, scale, y, h float32) {
	if !v.seeded {
		v.seeded = true
		v.y.seed(-tg.height)
		v.opacity.seed(0)
		v.scale.seed(tg.scale)
		v.height.seed(tg.height)
		v.content.seed(tg.inside)
	}
	y = v.y.at(gtx, tg.y, tg.move, ease)
	scale = v.scale.at(gtx, tg.scale, tg.move, ease)
	h = v.height.at(gtx, tg.height, toastTransition, ease)
	v.alpha = v.opacity.at(gtx, tg.alpha, tg.fade, ease)
	v.inside = v.content.at(gtx, tg.inside, toastTransition, ease)
	if v.drag.active {
		v.swipeX.seed(v.drag.amount.X)
		v.swipeY.seed(v.drag.amount.Y)
	}
	v.swipe = f32.Pt(v.swipeX.at(gtx, 0, toastTransition, ease), v.swipeY.at(gtx, 0, toastTransition, ease))
	if v.drag.active {
		v.swipe = v.drag.amount
	}
	v.boxSize = image.Pt(width, int(h+0.5))
	v.bodyAt = image.Pt(inset, inset)
	if !wrapped {
		v.bodyAt.Y = (v.boxSize.Y - v.bodySize.Y) / 2
	}
	return f32.Pt(float32(width)/2, h/2), scale, y, h
}

// measure records the toast's content at the inner width.
func (s ToasterStyle) measure(gtx C, e *toastEntry, inner int) {
	gtx.Constraints = layout.Constraints{Max: image.Pt(inner, gtx.Constraints.Max.Y)}
	macro := op.Record(gtx.Ops)
	d := s.body(gtx, e)
	e.view.body, e.view.bodySize = macro.Stop(), d.Size
}

// drawBox paints the toast's box at the origin: the middle elevation,
// popover fill, the floating surfaces' ring and the content.
func (s ToasterStyle) drawBox(gtx C, v *toastView) {
	th := s.theme
	r := gtx.Dp(RadiusXL)
	ElevationMid.Paint(gtx, th, v.boxSize, r)
	rect := clip.UniformRRect(image.Rectangle{Max: v.boxSize}, r)
	paint.FillShape(gtx.Ops, th.Popover, rect.Op(gtx.Ops))
	border := th.On(th.Popover).FloatEdge()
	paint.FillShape(gtx.Ops, border, clip.Stroke{Path: rect.Path(gtx.Ops), Width: float32(gtx.Dp(toastBorder))}.Op())
	if v.inside <= 0 {
		return
	}
	defer paint.PushOpacity(gtx.Ops, v.inside).Pop()
	defer op.Offset(v.bodyAt).Push(gtx.Ops).Pop()
	v.body.Add(gtx.Ops)
}

// recorded is a widget drawn once to be measured and placed after.
type recorded struct {
	call op.CallOp
	size image.Point
}

func record(gtx C, w layout.Widget) recorded {
	macro := op.Record(gtx.Ops)
	d := w(gtx)
	return recorded{call: macro.Stop(), size: d.Size}
}

func (r recorded) at(gtx C, p image.Point) {
	defer op.Offset(p).Push(gtx.Ops).Pop()
	r.call.Add(gtx.Ops)
}

// body lays the toast's content out: the glyph, the title and description
// beside it, and cancel, secondary and action on a row under the text, starting
// where it starts and taking another row when one is full.
func (s ToasterStyle) body(gtx C, e *toastEntry) D {
	th := s.theme.On(s.theme.Popover)
	gtx.Constraints.Min = image.Point{}
	ic := toastGlyphOf(th, e)
	lead, height := 0, 0
	if ic != nil {
		lead = gtx.Dp(toastIconSize) + gtx.Dp(toastItemGap)
		height = gtx.Dp(toastIconSize)
		ic.layout(gtx, th, (gtx.Sp(toastTitleLeading)-height)/2)
	}
	inner := gtx.Constraints.Max.X
	cgtx := gtx
	cgtx.Constraints.Max.X = max(inner-lead, 0)
	tgtx := cgtx
	e.view.closeAt = image.Rectangle{}
	if closable(e.Toast) {
		e.view.closeAt = toastCloseAt(gtx, inner)
		tgtx.Constraints.Max.X = max(e.view.closeAt.Min.X-lead-gtx.Dp(toastItemGap), 0)
		toastClose(gtx, th, &e.view.close, e.view.closeAt)
	}
	content := record(tgtx, func(gtx C) D { return s.content(gtx, th, e) })
	buttons, rects := s.buttons(cgtx, th, e)
	content.at(gtx, image.Pt(lead, 0))
	height = max(height, content.size.Y)
	if len(buttons) > 0 {
		row := height + gtx.Dp(toastButtonsGap)
		x := lead
		for _, b := range buttons {
			if x > lead && x+b.size.X > inner {
				x, row = lead, height+gtx.Dp(toastButtonGap)
			}
			b.at = image.Pt(x, row)
			b.recorded.at(gtx, b.at)
			x += b.size.X + gtx.Dp(toastButtonGap)
			height = max(height, row+b.size.Y)
		}
	}
	e.view.cancelAt, e.view.secondaryAt, e.view.actionAt = rects(e.Cancel), rects(e.Secondary), rects(e.Action)
	return D{Size: image.Pt(inner, height)}
}

// toastCloseAt is the ×'s box in a body inner wide: level with the title, out
// into the padding, so it takes no height.
func toastCloseAt(gtx C, inner int) image.Rectangle {
	side := gtx.Dp(SizeIconXS.Height())
	at := image.Pt(inner+gtx.Dp(toastCloseBleed)-side, (gtx.Sp(toastTitleLeading)-side)/2)
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}
}

// toastClose draws the ×, a ghost SizeIconXS button; areas lays its click.
func toastClose(gtx C, th *Theme, click *Clickable, at image.Rectangle) {
	defer op.Offset(at.Min).Push(gtx.Ops).Pop()
	click.ring.radius, click.ring.ground = RadiusMD, th.Popover
	ink := th.MutedForeground
	if click.Hovered() {
		ink = th.Foreground
		paint.FillShape(gtx.Ops, th.Raised(), clip.UniformRRect(image.Rectangle{Max: at.Size()}, gtx.Dp(RadiusMD)).Op(gtx.Ops))
	}
	side := gtx.Dp(toastCloseGlyph)
	defer op.Offset(at.Size().Sub(image.Pt(side, side)).Div(2)).Push(gtx.Ops).Pop()
	icons.Lucide("x").Layout(gtx, toastCloseGlyph, ink)
}

// placedButton is a recorded button and where the body put it.
type placedButton struct {
	recorded
	of *ToastButton
	at image.Point
}

// buttons records cancel, secondary and action, in that order, and returns a lookup
// of where each landed once the body placed them.
func (s ToasterStyle) buttons(gtx C, th *Theme, e *toastEntry) ([]*placedButton, func(*ToastButton) image.Rectangle) {
	var out []*placedButton
	cancelBg := th.Lifted()
	for _, b := range []*ToastButton{e.Cancel, e.Secondary} {
		if b != nil {
			r := record(gtx, func(gtx C) D { return toastButton(gtx, th, b.Label, cancelBg, th.PopoverForeground, font.Medium) })
			out = append(out, &placedButton{recorded: r, of: b})
		}
	}
	if e.Action != nil {
		r := record(gtx, func(gtx C) D {
			return toastButton(gtx, th, e.Action.Label, th.Strong(), th.PopoverForeground, font.SemiBold)
		})
		out = append(out, &placedButton{recorded: r, of: e.Action})
	}
	return out, func(b *ToastButton) image.Rectangle {
		for _, p := range out {
			if b != nil && p.of == b {
				return image.Rectangle{Min: p.at, Max: p.at.Add(p.size)}
			}
		}
		return image.Rectangle{}
	}
}

// content is [data-content]: the title with its lines, and the description
// under it.
func (s ToasterStyle) content(gtx C, th *Theme, e *toastEntry) D {
	title := th.Text(TextSM, e.Title).Weight(font.Medium).Leading(toastTitleLeading).In(th.PopoverForeground)
	title.MaxLines = 0
	head := title.Layout
	if len(e.Lines) > 0 {
		head = func(gtx C) D { return toastLines(gtx, th, title.Layout, e.Lines) }
	}
	if e.Description == "" && e.Progress == nil {
		return head(gtx)
	}
	rows := []layout.FlexChild{layout.Rigid(head)}
	if e.Progress != nil {
		rows = append(rows, layout.Rigid(layout.Spacer{Height: toastProgressGap}.Layout),
			layout.Rigid(th.Progress(e.Progress.Percent).Layout))
	}
	if e.Description != "" {
		desc := th.Text(TextXS, e.Description).Muted()
		desc.MaxLines = 0
		rows = append(rows, layout.Rigid(layout.Spacer{Height: toastContentGap}.Layout), layout.Rigid(desc.Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// toastLines stacks the title over its muted lines, each truncated to one.
func toastLines(gtx C, th *Theme, title layout.Widget, lines []ToastLine) D {
	children := []layout.FlexChild{layout.Rigid(title)}
	for _, l := range lines {
		children = append(children, layout.Rigid(layout.Spacer{Height: toastLineGap}.Layout), layout.Rigid(func(gtx C) D {
			text := th.Text(TextXS, l.Text).In(th.MutedForeground)
			if l.Icon == nil {
				return text.Layout(gtx)
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return l.Icon.Layout(gtx, toastLineIcon, th.MutedForeground) }),
				layout.Rigid(layout.Spacer{Width: toastLineIconGap}.Layout),
				layout.Rigid(text.Layout),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// toastGlyph is the toast's leading glyph: the variant's, or the icon
// option's.
type toastGlyph struct {
	icon  *icons.Icon
	color color.NRGBA
	spin  bool
	track color.NRGBA
}

// toastGlyphOf is the icon option over the variant's, nil for neither.
func toastGlyphOf(th *Theme, e *toastEntry) *toastGlyph {
	if e.Icon != nil || e.Spin {
		g := &toastGlyph{icon: e.Icon, color: th.PopoverForeground, spin: e.Spin}
		if e.IconColor != nil {
			g.color = e.IconColor(th)
		}
		if e.Spin {
			g.track = th.On(th.Popover).RingTrack(g.color)
		}
		return g
	}
	ic := toastIcons[e.Variant]
	if ic == nil {
		return nil
	}
	c := th.MutedForeground
	switch e.Variant {
	case ToastSuccess:
		c = th.TonePass
	case ToastWarning:
		c = th.ToneWait
	case ToastError:
		c = th.Destructive
	}
	return &toastGlyph{icon: ic, color: c}
}

// layout draws the glyph top pixels down.
func (g *toastGlyph) layout(gtx C, th *Theme, top int) {
	defer op.Offset(image.Pt(0, top)).Push(gtx.Ops).Pop()
	if g.spin {
		th.BusyRing(gtx, toastIconSize, g.color, g.track)
		return
	}
	g.icon.Layout(gtx, toastIconSize, g.color)
}

// toastButton is a toast's button: a SizeSM button's box and label.
func toastButton(gtx C, th *Theme, label string, bg, fg color.NRGBA, weight font.Weight) D {
	text := record(gtx, th.Text(TextXS, label).Weight(weight).In(fg).Layout)
	size := image.Pt(text.size.X+2*gtx.Dp(toastButtonPadX), gtx.Dp(RowHeight))
	paint.FillShape(gtx.Ops, bg, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(toastButtonRadius)).Op(gtx.Ops))
	text.at(gtx, image.Pt(gtx.Dp(toastButtonPadX), (size.Y-text.size.Y)/2))
	return D{Size: size}
}

func abs32(v float32) float32 { return float32(math.Abs(float64(v))) }

func sign(v float32) float32 {
	if v < 0 {
		return -1
	}
	return 1
}
