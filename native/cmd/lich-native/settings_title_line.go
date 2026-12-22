package main

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/native/ui"
)

// titleLine is a tabbed pane's title line: the tabs beside the title and the
// actions at its end. Where the island is too narrow the actions take lines of
// their own, and the tabs one under the title, so nothing is cut.
func titleLine(gtx C, th *ui.Theme, label string, tabs layout.Widget, actions []layout.Widget) D {
	loose := gtx
	loose.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.ScreenHeaderHeight))}
	gap := gtx.Dp(ui.Space(2))
	left := record(loose, tabs)
	title := record(loose, th.Text(ui.TextSM, label).Weight(font.SemiBold).Layout)
	// The header's inset at each edge and its gap around the title.
	head := title.size.X + left.size.X + 4*gap
	right := make([]recorded, len(actions))
	// The air before the actions, and between them.
	need := head
	for i, a := range actions {
		right[i] = record(loose, a)
		need += right[i].size.X + gap
	}
	if need <= gtx.Constraints.Max.X {
		line := []layout.FlexChild{layout.Rigid(left.layout), ui.FlexSpace()}
		for i, a := range right {
			if i > 0 {
				line = append(line, ui.Gap(2))
			}
			line = append(line, layout.Rigid(a.layout))
		}
		return th.ScreenHeader(gtx, label, line...)
	}
	under := func(w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, w)
		})
	}
	var lines []layout.FlexChild
	if head <= gtx.Constraints.Max.X {
		lines = append(lines, layout.Rigid(func(gtx C) D { return th.ScreenHeader(gtx, label, layout.Rigid(left.layout)) }))
	} else {
		// The tabs give up their inset before they give up a letter.
		inset := min(gap, max(0, gtx.Constraints.Max.X-left.size.X))
		lines = append(lines, layout.Rigid(func(gtx C) D { return th.ScreenHeader(gtx, label) }),
			layout.Rigid(func(gtx C) D {
				defer op.Offset(image.Pt(inset, 0)).Push(gtx.Ops).Pop()
				d := left.layout(gtx)
				d.Size.Y += gap
				return d
			}))
	}
	items := make([]ui.WrapChild, len(right))
	for i, a := range right {
		items[i] = ui.WrapItem(a.layout)
	}
	lines = append(lines, under(func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return ui.Wrap{GapX: ui.Space(2), GapY: ui.Space(2), Justify: ui.JustifyEnd}.Layout(gtx, items...)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

// topOnNewTab takes the pane back to its top once it shows another tab than
// it did: the list keeps its place, which belongs to the tab left.
func (s *settingsScreen) topOnNewTab(tab int) {
	if tab != s.paneTab {
		s.paneTab = tab
		s.pane.ScrollTo(0)
	}
}
