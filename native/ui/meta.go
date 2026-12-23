package ui

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui/icons"
)

const pillPadY unit.Dp = 3

// PillStyle is Content in a pill's room, with no edge.
type PillStyle struct {
	Content           layout.Widget
	PadLeft, PadRight unit.Dp
	theme             *Theme
}

func (th *Theme) Pill(content layout.Widget, padLeft, padRight unit.Dp) PillStyle {
	return PillStyle{Content: content, PadLeft: padLeft, PadRight: padRight, theme: th}
}

// Layout draws the content in the pill's room with no edge: a badge is text
// and glyph, never a box.
func (p PillStyle) Layout(gtx C) D {
	gtx.Constraints.Min = image.Point{}
	return layout.Inset{Left: p.PadLeft, Right: p.PadRight, Top: pillPadY, Bottom: pillPadY}.Layout(gtx, p.Content)
}

const (
	keyCapHeight unit.Dp = 16
	keyCapPadX   unit.Dp = 4
)

// keyCapInkFill and keyCapInkText are the opacities of a button's ink in the
// cap it wears: its face, and its letters where they stand back.
const (
	keyCapInkFill = 0.12
	keyCapInkText = 0.65
)

// KeyCapStyle is Keys on one cap ("Ctrl+1", Enter reading ↵): mono on the
// lifted fill, no border. With Wash set it belongs to a filled button: Ink on a
// faint wash of the button's own ink, so it reads on any fill.
type KeyCapStyle struct {
	Keys      string
	Ink, Wash color.NRGBA
	theme     *Theme
}

func (th *Theme) KeyCap(keys string) KeyCapStyle { return KeyCapStyle{Keys: keys, theme: th} }

func (k KeyCapStyle) Layout(gtx C) D {
	th := k.theme
	label := strings.ReplaceAll(k.Keys, "Enter", "↵")
	ink, fill := th.MutedForeground, th.Lifted()
	if k.Wash.A != 0 {
		ink, fill = k.Ink, Alpha(k.Wash, keyCapInkFill)
	}
	gtx.Constraints.Min = image.Point{}
	macro := op.Record(gtx.Ops)
	t := th.Text(Text2XS, label).Mono().In(ink).Leading(Text2XS).Layout(gtx)
	text := macro.Stop()
	h := gtx.Dp(keyCapHeight)
	size := image.Pt(max(t.Size.X+2*gtx.Dp(keyCapPadX), h), h)
	box := gtx
	box.Constraints = layout.Exact(size)
	// A reader hears the chord as written, not the glyph.
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	semantic.LabelOp(k.Keys).Add(gtx.Ops)
	Fill(box, fill, RadiusSM)
	off := op.Offset(size.Sub(t.Size).Div(2)).Push(gtx.Ops)
	text.Add(gtx.Ops)
	off.Pop()
	area.Pop()
	return D{Size: size, Baseline: (size.Y-t.Size.Y)/2 + t.Baseline}
}

// MetaGlyphStyle is a size-3 glyph and its text-xs words, gap-1.
type MetaGlyphStyle struct {
	Icon  *icons.Icon
	Text  string
	Color color.NRGBA
	theme *Theme
}

func (th *Theme) MetaGlyph(ic *icons.Icon, text string, fg color.NRGBA) MetaGlyphStyle {
	return MetaGlyphStyle{Icon: ic, Text: text, Color: fg, theme: th}
}

func (m MetaGlyphStyle) Layout(gtx C) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return m.Icon.Layout(gtx, Space(3), m.Color) }),
		Gap(1),
		layout.Rigid(m.theme.Text(TextXS, m.Text).In(m.Color).Layout),
	)
}
