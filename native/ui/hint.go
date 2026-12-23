package ui

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui/icons"
)

const (
	// dropHintVeil is the ground's opacity over what is dropped on: what
	// stands there fades and the ground keeps its color.
	dropHintVeil = 0.65
	// dropHintDetailMin is the height below which the detail line goes.
	dropHintDetailMin = unit.Dp(120)
)

// DropHintStyle covers what a file drag is over and floats a panel at its
// centre: Icon, the headline Before Label After with Label in its own weight,
// and Detail, which is dropped when the box is too short for it. The headline
// takes a line per part where one line does not hold it. Its theme draws on
// the covered surface.
type DropHintStyle struct {
	Icon                         *icons.Icon
	Before, Label, After, Detail string
	theme                        *Theme
}

func (th *Theme) DropHint(ic *icons.Icon, before, label, after, detail string) DropHintStyle {
	return DropHintStyle{Icon: ic, Before: before, Label: label, After: after, Detail: detail, theme: th}
}

func (h DropHintStyle) Layout(gtx C) D {
	paint.Fill(gtx.Ops, Alpha(h.theme.Surface, dropHintVeil))
	gtx.Constraints.Min = gtx.Constraints.Max
	return layout.Center.Layout(gtx, func(gtx C) D {
		return layout.UniformInset(Space(2)).Layout(gtx, h.panel)
	})
}

// panel is the hint's floating surface, as wide as its widest line.
func (h DropHintStyle) panel(gtx C) D {
	under := h.theme.Floating()
	on := under.On(under.Over(under.Popover))
	pad := gtx.Dp(Space(4))
	width, rows := h.lines(gtx, on, max(gtx.Constraints.Max.X-2*pad, 0))

	macro := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
	content := layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(cgtx, rows...)
	body := macro.Stop()

	size := content.Size.Add(image.Pt(2*pad, 2*pad))
	r := gtx.Dp(RadiusXL)
	ElevationMid.Paint(gtx, under, size, r)
	paint.FillShape(gtx.Ops, on.Surface, clip.UniformRRect(image.Rectangle{Max: size}, r).Op(gtx.Ops))
	InsetBorder(gtx, size, r, under.FloatEdge())
	defer op.Offset(image.Pt(pad, pad)).Push(gtx.Ops).Pop()
	body.Add(gtx.Ops)
	return D{Size: size}
}

// lines is the panel's content in room: the icon, the headline and the detail,
// with the width of the widest of them on one line.
func (h DropHintStyle) lines(gtx C, on *Theme, room int) (int, []layout.FlexChild) {
	showDetail := gtx.Constraints.Max.Y >= gtx.Dp(dropHintDetailMin)
	parts := []LabelStyle{on.Text(TextSM, h.Before), on.Text(TextSM, h.Label).Weight(font.SemiBold), on.Text(TextSM, h.After)}
	detail := on.Text(TextXS, h.Detail).Muted()

	headline := 0
	for _, part := range parts {
		headline += naturalWidth(gtx, part)
	}
	width := headline
	if showDetail {
		width = max(width, naturalWidth(gtx, detail))
	}
	width = min(width, room)

	rows := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return h.Icon.Layout(gtx, Space(5), on.Foreground) }),
		VGap(1.5),
	}
	if headline <= room {
		rows = append(rows, layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.X = 0
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(parts[0].Layout), layout.Rigid(parts[1].Layout), layout.Rigid(parts[2].Layout))
		}))
	} else {
		for _, part := range parts {
			if part.Text = strings.TrimSpace(part.Text); part.Text != "" {
				rows = append(rows, layout.Rigid(part.Centered().Wrapped().Layout))
			}
		}
	}
	if showDetail {
		rows = append(rows, VGap(1.5), layout.Rigid(detail.Centered().Wrapped().Layout))
	}
	return width, rows
}

// naturalWidth is how wide l is on one line with all the room it asks for.
func naturalWidth(gtx C, l LabelStyle) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(unboundedWidth, gtx.Constraints.Max.Y)}
	macro := op.Record(gtx.Ops)
	d := l.Layout(gtx)
	macro.Stop()
	return d.Size.X
}

// KeyHintStyle is a key cap and the word beside it.
type KeyHintStyle struct {
	Keys, Label string
	theme       *Theme
}

func (th *Theme) KeyHint(keys, label string) KeyHintStyle {
	return KeyHintStyle{Keys: keys, Label: label, theme: th}
}

func (k KeyHintStyle) Layout(gtx C) D {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return k.theme.KeyCap(k.Keys).Layout(gtx) }),
		Gap(1.5),
		layout.Rigid(k.theme.Text(TextXS, k.Label).Muted().Layout),
	)
}
