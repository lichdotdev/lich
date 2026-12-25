package ui

import (
	"image"
	"image/color"
	"maps"

	"gioui.org/op"
	"gioui.org/unit"
)

// The keyboard's ring (native/DESIGN.md › The keyboard's focus): one stroke
// outside the button, taking no room.
const (
	focusRingWidth    unit.Dp = 1.5
	focusRingGap      unit.Dp = 1.5
	focusRingContrast         = 3 // WCAG 2.1 SC 1.4.11
	focusValue                = "lich.focus"
)

var (
	focusRingDark  = color.NRGBA{R: 0x7a, G: 0x7a, B: 0x7a, A: 0xff}
	focusRingLight = color.NRGBA{R: 0x8a, G: 0x8a, B: 0x8a, A: 0xff}
)

// focusState is the Root's: whether the keyboard, not a click, moved the focus
// last, and the theme the ring is drawn from.
type focusState struct {
	theme    *Theme
	keyboard bool
}

// provide hands s to every Clickable laid out under gtx.
func (s *focusState) provide(gtx C, th *Theme) C {
	s.theme = th
	values := map[string]any{focusValue: s}
	maps.Copy(values, gtx.Values)
	gtx.Values = values
	return gtx
}

// focusRing is the ring's color around a button standing on ground.
func (th *Theme) focusRing(ground color.NRGBA) color.NRGBA {
	ring := focusRingDark
	if isLight(th) {
		ring = focusRingLight
	}
	return th.reaching(ring, ground, focusRingContrast)
}

// ringLook is the ring's corner and what it stands on; zero is a row's on the
// window's island.
type ringLook struct {
	radius unit.Dp
	ground color.NRGBA
}

// keyRing is one control's side of the ring.
type keyRing struct {
	ringLook
	held bool
}

// draw rings the box of size while the keyboard is on the control. Gaining the
// focus is what brings the ring back after a click, unless the pointer gave it.
func (k *keyRing) draw(gtx C, focused, pointed bool, size image.Point) {
	s, _ := gtx.Values[focusValue].(*focusState)
	if s == nil || s.theme == nil {
		return
	}
	if focused && !k.held && !pointed {
		s.keyboard = true
	}
	k.held = focused
	if !focused || !s.keyboard {
		return
	}
	ground, radius := k.ground, k.radius
	if ground.A == 0 {
		ground = s.theme.Sidebar
	}
	if radius == 0 {
		radius = RadiusLG
	}
	width := gtx.Metric.PxPerDp * float32(focusRingWidth)
	out := gtx.Metric.PxPerDp*float32(focusRingGap) + width/2
	macro := op.Record(gtx.Ops)
	strokeRound(gtx, -out, -out, float32(size.X)+out, float32(size.Y)+out, float32(gtx.Dp(radius))+out, width, s.theme.focusRing(ground))
	// deferred, so no list or bar clips it
	op.Defer(gtx.Ops, macro.Stop())
}
