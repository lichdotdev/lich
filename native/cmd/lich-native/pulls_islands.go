package main

import (
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// panes is the list's island beside the pull request's, or the one that holds
// whichever of them a narrow window has room for. page draws the pull request.
func (p *pullsScreen) panes(gtx C, th *ui.Theme, rows pullsRead[[]backend.PRSummary], act *pullsAction, page func(gtx C, th *ui.Theme) D) D {
	list := func(gtx C, th *ui.Theme) D { return p.indexLayout(gtx, th, rows, act) }
	if p.single {
		if p.selected == 0 {
			return th.Island(gtx, list)
		}
		return th.Island(gtx, page)
	}
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(pullsListWidth), gtx.Dp(pullsListWidth)
			return th.Island(gtx, list)
		}),
		layout.Rigid(layout.Spacer{Width: gutter}.Layout),
		layout.Flexed(1, func(gtx C) D {
			return th.Island(gtx, func(gtx C, th *ui.Theme) D {
				if p.selected == 0 {
					return D{Size: gtx.Constraints.Max}
				}
				return page(gtx, th)
			})
		}),
	)
}
