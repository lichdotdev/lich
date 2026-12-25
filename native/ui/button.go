package ui

import (
	"image/color"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui/icons"
)

// Variant is shadcn's button variant.
type Variant uint8

const (
	VariantDefault Variant = iota
	VariantOutline
	VariantSecondary
	VariantGhost
	VariantDestructive
	// VariantPrimary is the white fill: New, Send, and a screen's one action.
	VariantPrimary
	// VariantRaised is the barely raised fill: the Welcome's per-agent buttons.
	VariantRaised
	// VariantDestructiveGhost is red words with no fill until hovered, as a
	// menu's destructive item, ringed while it holds the keyboard.
	VariantDestructiveGhost
)

// Size is shadcn's button size; the Icon sizes are square.
type Size uint8

// The zero value is SizeSM, the size of an action on a screen
// (native/DESIGN.md › Buttons); SizeMD is the exception beside a 36px input.
const (
	SizeSM Size = iota
	SizeXS
	SizeMD
	SizeLG
	SizeIcon
	SizeIconXS
	SizeIconSM
	SizeIconLG
)

// Height is the height of a button of size s.
func (s Size) Height() unit.Dp { return buttonSizes[s].height }

// PadX is the room between a button's edge and its label.
func (s Size) PadX() unit.Dp { return buttonSizes[s].padX }

type buttonGeometry struct {
	height, padX, gap, icon, radius unit.Dp
	text                            unit.Sp
	square                          bool
}

// buttonSizes are the heights of native/DESIGN.md › Buttons. SizeSM stands
// level with a list row, SizeMD with an input.
var buttonSizes = map[Size]buttonGeometry{
	SizeMD:     {height: inputHeight, padX: Space(2.5), gap: Space(1.5), icon: Space(4), text: TextSM, radius: RadiusLG},
	SizeXS:     {height: Space(6), padX: Space(2), gap: Space(1), icon: Space(3), text: TextXS, radius: RadiusMD},
	SizeSM:     {height: RowHeight, padX: Space(2.5), gap: Space(1.5), icon: Space(3.5), text: TextXS, radius: RadiusLG},
	SizeLG:     {height: Space(10), padX: Space(2.5), gap: Space(1.5), icon: Space(4), text: TextSM, radius: RadiusLG},
	SizeIcon:   {height: inputHeight, icon: Space(4), text: TextSM, square: true, radius: RadiusLG},
	SizeIconXS: {height: Space(6), icon: Space(3), text: TextXS, square: true, radius: RadiusMD},
	SizeIconSM: {height: RowHeight, icon: Space(4), text: TextSM, square: true, radius: RadiusLG},
	SizeIconLG: {height: Space(10), icon: Space(4), text: TextSM, square: true, radius: RadiusLG},
}

// trailingIconSize is the arrow's after a label, under every size's own icon.
var trailingIconSize = Space(3)

// disabledOpacity is the opacity of a disabled button.
const disabledOpacity = 0.5

// fade is the opaque color c as disabled opacity leaves it over the surface.
// Fading each opaque color a widget is made of gives the same pixels as fading
// the finished widget as one layer, since every pixel is the top one's color.
// Transparent stays transparent, so a ghost button at rest paints nothing.
func (th *Theme) fade(c color.NRGBA) color.NRGBA {
	if c.A == 0 {
		return c
	}
	return th.Over(Alpha(c, disabledOpacity))
}

// ButtonStyle draws a shadcn Button around a caller-owned Clickable. It takes
// its natural width, or the minimum constraint when wider (w-full), and
// centers its content either way.
type ButtonStyle struct {
	Click *Clickable
	Text  string
	Icon  *icons.Icon // leading, optional
	// TrailingIcon stands after the label: the chevron of a button that opens
	// a menu or a panel.
	TrailingIcon *icons.Icon
	Keys         string // the key that presses it, in caps after the text
	// AlsoKeys is a second key that presses it, in caps after Keys: a
	// permission's one-time reject takes its digit and Esc.
	AlsoKeys string
	Variant  Variant
	Size     Size
	Disabled bool
	// Radius is the corner of one that sits concentric in a box, 0 the size's.
	Radius unit.Dp
	// IconSize is the icon's, 0 the size's.
	IconSize unit.Dp
	// Lit draws it hovered: a press the window plays for someone else, the
	// agent's cursor on a page's dialog.
	Lit bool
	// Busy draws a spinner in the icon's place and takes no click: the action
	// the button started is still running.
	Busy  bool
	theme *Theme
}

// Button is a default-variant SizeSM button.
func (th *Theme) Button(click *Clickable, text string) ButtonStyle {
	return ButtonStyle{Click: click, Text: text, theme: th}
}

type buttonColors struct{ bg, fg color.NRGBA }

// colors are each variant's at rest, hovered or disabled, every translucent one
// composited onto the surface.
func (b ButtonStyle) colors(hovered bool) buttonColors {
	col := b.enabledColors(hovered)
	th := b.theme
	switch {
	case b.Disabled && b.Variant == VariantDefault:
		// Half faded, its fill would still read as one that takes a click.
		bg := th.Over(Alpha(th.Foreground, strongFill/2))
		col = buttonColors{bg, th.disabledLabel(bg)}
	case b.Disabled:
		col = buttonColors{th.fade(col.bg), th.fade(col.fg)}
	}
	return col
}

// disabledContrast is what th.Dim() reads at on a disabled Default button in
// our own themes, on a dialog: the lower of dark's 2.48 and light's 2.79.
const disabledContrast = 2.47

// disabledLabel is Dim, moved toward Foreground where a theme would leave it
// under disabledContrast on the button's own fill.
func (th *Theme) disabledLabel(bg color.NRGBA) color.NRGBA {
	dim, full := Over(bg, th.Dim()), Over(bg, th.Foreground)
	label := dim
	for mix := inkStep; Contrast(label, bg) < disabledContrast; mix += inkStep {
		if mix >= 1 {
			return full
		}
		label = MixOKLab(dim, full, mix)
	}
	return label
}

func (b ButtonStyle) enabledColors(hovered bool) buttonColors {
	th := b.theme
	p := th.Palette
	// lift is a fill step above the surface, and one more under the pointer.
	lift := func(rest color.NRGBA) color.NRGBA {
		if hovered {
			return Over(rest, Alpha(p.Foreground, buttonHoverLift))
		}
		return rest
	}
	switch b.Variant {
	case VariantOutline:
		return buttonColors{bg: lift(th.Lifted()), fg: p.Foreground}
	case VariantSecondary:
		bg := lift(th.Lifted())
		return buttonColors{bg: bg, fg: th.On(bg).Soft()}
	case VariantGhost:
		if !hovered {
			return buttonColors{fg: th.Soft()}
		}
		bg := th.Raised()
		return buttonColors{bg: bg, fg: th.On(bg).Soft()}
	case VariantDestructive:
		bg := th.Over(Alpha(p.Destructive, 0.2))
		if hovered {
			bg = th.Over(Alpha(p.Destructive, 0.3))
		}
		return buttonColors{bg: bg, fg: p.Destructive}
	case VariantDestructiveGhost:
		if !hovered {
			return buttonColors{fg: p.Destructive}
		}
		return buttonColors{bg: th.Over(Alpha(p.Destructive, menuDestructiveFill)), fg: p.Destructive}
	case VariantRaised:
		return buttonColors{bg: lift(th.Raised()), fg: p.Foreground}
	case VariantPrimary:
		bg := p.Primary
		if hovered {
			bg = th.Over(Alpha(p.Primary, 0.8))
		}
		return buttonColors{bg: bg, fg: p.PrimaryForeground}
	}
	return buttonColors{bg: lift(th.Strong()), fg: p.Foreground}
}

// buttonHoverLift is the Foreground a hovered filled button takes on top.
const buttonHoverLift = 0.04

func (b ButtonStyle) Layout(gtx C) D {
	if b.Disabled || b.Busy {
		return b.draw(gtx, false)
	}
	return b.Click.Layout(gtx, func(gtx C) D { return b.draw(gtx, b.Lit || b.Click.Hovered()) })
}

func (b ButtonStyle) draw(gtx C, hovered bool) D {
	geo := buttonSizes[b.Size]
	if b.Radius > 0 {
		geo.radius = b.Radius
	}
	if b.IconSize > 0 {
		geo.icon = b.IconSize
	}
	col := b.colors(hovered)
	h := gtx.Dp(geo.height)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	if geo.square {
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = h, h
	}
	macro := op.Record(gtx.Ops)
	d := b.face(gtx, geo, col)
	face := macro.Stop()
	defer clip.Rect{Max: d.Size}.Push(gtx.Ops).Pop()
	semantic.Button.Add(gtx.Ops)
	face.Add(gtx.Ops)
	if b.Variant == VariantDestructiveGhost && b.Click.Focused(gtx) {
		InsetRing(gtx, d.Size, gtx.Dp(geo.radius), gtx.Dp(buttonFocusRing), b.theme.Ring)
	}
	return d
}

func (b ButtonStyle) face(gtx C, geo buttonGeometry, col buttonColors) D {
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return Fill(gtx, col.bg, geo.radius) },
		func(gtx C) D {
			end := geo.padX
			if b.TrailingIcon != nil {
				// The arrow's own box carries some of the room to the edge.
				end = Space(2)
			}
			return layout.Inset{Left: geo.padX, Right: end}.Layout(gtx, func(gtx C) D {
				// Inset keeps the minimum whole; w-full counts the padding.
				gtx.Constraints.Min.X = max(gtx.Constraints.Min.X-gtx.Dp(geo.padX)-gtx.Dp(end), 0)
				return layout.Center.Layout(gtx, func(gtx C) D { return b.content(gtx, geo, col.fg) })
			})
		},
	)
}

func (b ButtonStyle) content(gtx C, geo buttonGeometry, fg color.NRGBA) D {
	var children []layout.FlexChild
	switch {
	case b.Busy:
		children = append(children, layout.Rigid(func(gtx C) D { return b.theme.Spinner(gtx, geo.icon, fg) }))
	case b.Icon != nil:
		children = append(children, layout.Rigid(func(gtx C) D { return b.Icon.Layout(gtx, geo.icon, fg) }))
	}
	if (b.Busy || b.Icon != nil) && b.Text != "" {
		children = append(children, layout.Rigid(layout.Spacer{Width: geo.gap}.Layout))
	}
	if b.Text != "" {
		children = append(children, layout.Rigid(func(gtx C) D {
			weight := font.Medium
			if b.Variant == VariantDefault || b.Variant == VariantPrimary {
				weight = font.SemiBold
			}
			if b.TrailingIcon != nil {
				// The arrow is laid after the label: its room comes off first.
				gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-gtx.Dp(geo.gap)-gtx.Dp(trailingIconSize), 0)
				gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
			}
			return b.theme.Text(geo.text, b.Text).In(fg).Weight(weight).Layout(gtx)
		}))
	}
	if b.TrailingIcon != nil {
		ink := fg
		// Dim on the quiet variants: the arrow is a hint, not part of the word.
		switch {
		case b.Disabled:
		case b.Variant == VariantGhost, b.Variant == VariantOutline, b.Variant == VariantSecondary:
			ink = b.theme.Dim()
		}
		children = append(children,
			layout.Rigid(layout.Spacer{Width: geo.gap}.Layout),
			layout.Rigid(func(gtx C) D { return b.TrailingIcon.Layout(gtx, trailingIconSize, ink) }))
	}
	for _, keys := range []string{b.Keys, b.AlsoKeys} {
		if keys == "" {
			continue
		}
		if len(children) > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Width: buttonKeysGap}.Layout))
		}
		children = append(children, layout.Rigid(b.keyCap(keys, fg).Layout))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

const buttonFocusRing unit.Dp = 2

// buttonKeysGap sets a button's keys a little apart from its word, so the
// caps read as a hint after it and not as part of it.
const buttonKeysGap = 6

func (b ButtonStyle) keyCap(keys string, fg color.NRGBA) KeyCapStyle {
	k := b.theme.KeyCap(keys)
	// A ghost button has no fill to sit on: its cap is the standalone one.
	if b.Variant != VariantGhost || b.Disabled {
		k.Ink, k.Wash = Alpha(fg, keyCapInkText), fg
	}
	// Faded on the strong gray, the letters read as a disabled button's.
	if b.Variant == VariantDefault {
		k.Ink = fg
	}
	return k
}
