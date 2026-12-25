package ui

import (
	"cmp"
	"image"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui/icons"
)

// PopoverRowStyle is a panel's row drawn by hand: RowHeight at least,
// RadiusLG, Accent while the pointer is on it. Content draws on the
// row's own fill.
type PopoverRowStyle struct {
	Click   *Clickable
	Content func(gtx C, th *Theme) D
	// Lit draws it hovered: the row the keyboard's cursor is on.
	Lit   bool
	theme *Theme
}

func (th *Theme) PopoverRow(click *Clickable, content func(gtx C, th *Theme) D) PopoverRowStyle {
	return PopoverRowStyle{Click: click, Content: content, theme: th}
}

func (r PopoverRowStyle) Layout(gtx C) D {
	th, click := r.theme, r.Click
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return click.Layout(gtx, func(gtx C) D {
		bg := th.Surface
		if click.Hovered() || r.Lit {
			bg = th.Accent
		}
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return Fill(gtx, bg, RadiusLG) },
			func(gtx C) D {
				gtx.Constraints.Min.Y = gtx.Dp(RowHeight)
				return layout.W.Layout(gtx, func(gtx C) D {
					return layout.Inset{Left: Space(2), Right: Space(2), Top: Space(1), Bottom: Space(1)}.Layout(gtx, func(gtx C) D {
						// the insets leave the height to the row: a Flex would take the
						// row's own minimum and add them on top
						gtx.Constraints.Min.Y = 0
						return r.Content(gtx, th.On(bg))
					})
				})
			},
		)
	})
}

// SelectTriggerStyle is the outline SelectTrigger, Width wide, naming the
// value, with the mark Lead draws before it when set.
type SelectTriggerStyle struct {
	Value string
	Width unit.Dp
	// Height is 0 for h-8.
	Height unit.Dp
	Lead   layout.Widget
	theme  *Theme
}

func (th *Theme) SelectTrigger(value string, width unit.Dp) SelectTriggerStyle {
	return SelectTriggerStyle{Value: value, Width: width, theme: th}
}

func (s SelectTriggerStyle) Layout(gtx C) D {
	th := s.theme
	size := image.Pt(gtx.Dp(s.Width), gtx.Dp(cmp.Or(s.Height, inputHeight)))
	gtx.Constraints = layout.Exact(size)
	bg := inputFill(th)
	Fill(gtx, bg, RadiusLG)
	InsetBorder(gtx, size, gtx.Dp(RadiusLG), th.Over(th.Palette.Input))
	on := th.On(bg)
	return layout.Inset{Left: Space(2.5), Right: Space(2.5)}.Layout(gtx, func(gtx C) D {
		var children []layout.FlexChild
		if s.Lead != nil {
			children = append(children, layout.Rigid(s.Lead), Gap(2))
		}
		children = append(children,
			layout.Flexed(1, on.Text(TextSM, s.Value).Layout),
			Gap(2),
			layout.Rigid(func(gtx C) D { return selectChevron.Layout(gtx, Space(4), on.MutedForeground) }),
		)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

var selectChevron = icons.Lucide("chevron-down")
