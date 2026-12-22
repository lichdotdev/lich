package main

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/ui"
)

// titleLine is a tabbed pane's title line: the tabs beside the title and the
// actions at its end, or on a line of their own where the island is too narrow
// for them, never cut.
func titleLine(gtx C, th *ui.Theme, label string, tabs, actions layout.Widget) D {
	loose := gtx
	loose.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.ScreenHeaderHeight))}
	left, right := record(loose, tabs), record(loose, actions)
	title := record(loose, th.Text(ui.TextSM, label).Weight(font.SemiBold).Layout)
	// The header's own room: 8 at each edge and around the title, and 8 of air
	// before the actions.
	if title.size.X+left.size.X+right.size.X+gtx.Dp(ui.Space(10)) <= gtx.Constraints.Max.X {
		return th.ScreenHeader(gtx, label, layout.Rigid(left.layout), ui.FlexSpace(), layout.Rigid(right.layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return th.ScreenHeader(gtx, label, layout.Rigid(left.layout)) }),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.E.Layout(gtx, right.layout)
			})
		}),
	)
}

// topOnNewTab takes the pane back to its top once it shows another tab than
// it did: the list keeps its place, which belongs to the tab left.
func (s *settingsScreen) topOnNewTab(tab int) {
	if tab != s.paneTab {
		s.paneTab = tab
		s.pane.ScrollTo(0)
	}
}
