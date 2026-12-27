package main

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// pullsPane is one of the screen's islands, clipped to itself so nothing it
// draws reaches the gutter. What it defers, a menu or a tooltip, is not cut.
func pullsPane(gtx C, th *ui.Theme, w func(gtx C, th *ui.Theme) D) D {
	r := gtx.Dp(ui.RadiusIsland)
	defer clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Max}, r).Push(gtx.Ops).Pop()
	return pullsIsland(gtx, th, th.Sidebar, w)
}

// panes is the list's island beside the pull request's, or the one that holds
// whichever of them a narrow window has room for. page draws the pull request.
func (p *pullsScreen) panes(gtx C, th *ui.Theme, rows pullsRead[[]backend.PRSummary], act *pullsAction, page func(gtx C, th *ui.Theme) D) D {
	list := func(gtx C, th *ui.Theme) D { return p.indexLayout(gtx, th, rows, act) }
	if p.single {
		if p.selected == 0 {
			return pullsPane(gtx, th, list)
		}
		return pullsPane(gtx, th, page)
	}
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(pullsListWidth), gtx.Dp(pullsListWidth)
			return pullsPane(gtx, th, list)
		}),
		layout.Rigid(layout.Spacer{Width: gutter}.Layout),
		layout.Flexed(1, func(gtx C) D {
			return pullsPane(gtx, th, func(gtx C, th *ui.Theme) D {
				if p.selected == 0 {
					return D{Size: gtx.Constraints.Max}
				}
				return page(gtx, th)
			})
		}),
	)
}
