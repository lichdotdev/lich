package main

// Changes in islands: the way back, the tabs and what is picked from at the
// left; the branch, the push or pull and what was picked at the right, a
// gutter apart. With nothing to pick from it is one island.

import (
	"image"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// gitBackFloor is what the way back keeps of itself in the narrowest column:
// its arrow and the start of the session's name.
var gitBackFloor = ui.Space(12)

// gitIsland lays w on an island of its own, size big at at.
func gitIsland(gtx C, th *ui.Theme, at, size image.Point, w func(C, *ui.Theme)) {
	defer op.Offset(at).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(size)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(ui.RadiusIsland)).Push(gtx.Ops).Pop()
	ui.Fill(gtx, th.Sidebar, 0)
	on := th.On(th.Sidebar)
	defer on.IslandEdge(gtx, size, th.Sidebar)
	w(gtx, on)
}

// underHeader is one line of header controls over body.
func underHeader(gtx C, th *ui.Theme, header []layout.FlexChild, body layout.Widget) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return th.ScreenHeader(gtx, "", header...) }),
		layout.Flexed(1, body),
	)
}

// twoIslands is the screen split: files are Changes', none on History, which
// splits around the commit that is open.
func (g *gitPanel) twoIslands(gtx C, th *ui.Theme, view gitLogView, in gitPanelInput, files []backend.GitChange) {
	size := gtx.Constraints.Max
	c := &g.changesCol
	if g.tab() == gitTabHistory {
		c = &g.logCol
	}
	room := gtx.Metric.PxToDp(size.X) - unit.Dp(gitDiffFloorRem*remDp)
	c.floor = g.columnFloor(gtx, th, in.cur.Files)
	width, released := c.width(gtx, room)
	if released {
		g.saveColumn(*c)
	}
	gap := gtx.Dp(gutter)
	left := image.Pt(width, size.Y)
	gitIsland(gtx, th, image.Point{}, left, func(gtx C, th *ui.Theme) {
		underHeader(gtx, th, g.leadingControls(th, in), func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			if g.tab() == gitTabHistory {
				return g.history(gtx, th, view)
			}
			return g.filesColumn(gtx, th, in, files, g.form.state())
		})
	})
	right := image.Pt(max(size.X-width-gap, 0), size.Y)
	gitIsland(gtx, th, image.Pt(width+gap, 0), right, func(gtx C, th *ui.Theme) {
		underHeader(gtx, th, g.endControls(th, view, in), func(gtx C) D {
			if g.tab() == gitTabHistory {
				g.hideReview()
				return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx,
					func(gtx C) D { return g.commitWell(gtx, th, in) })
			}
			return g.underMergeStrip(gtx, th, in, func(gtx C) D { return g.reviewBody(gtx, th, in) })
		})
	})
	// Outside the island's clip: the handle is the gutter itself.
	pane := gtx
	pane.Constraints = layout.Exact(left)
	c.resize.LayoutGap(pane, gap)
}

// underMergeStrip is w under the strip of a merge in progress.
func (g *gitPanel) underMergeStrip(gtx C, th *ui.Theme, in gitPanelInput, w layout.Widget) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			if g.review == nil {
				return D{}
			}
			return g.review.layoutStrip(gtx, th, in.review)
		}),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			return w(gtx)
		}),
	)
}

// commitWell is the commit open beside the log, in its code well.
func (g *gitPanel) commitWell(gtx C, th *ui.Theme, in gitPanelInput) D {
	return codeWell(gtx, th, func(gtx C, th *ui.Theme) D {
		gtx.Constraints.Min = gtx.Constraints.Max
		g.commitPane(gtx, th, in)
		return D{Size: gtx.Constraints.Max}
	})
}

// leadingControls are the way back to the session and the tabs.
func (g *gitPanel) leadingControls(th *ui.Theme, in gitPanelInput) []layout.FlexChild {
	return []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return g.backButton(gtx, th, in) }),
		ui.Gap(2),
		layout.Rigid(func(gtx C) D { return g.tabStrip(gtx, th, in) }),
	}
}

// endControls are the Review's actions and the branch, then the push or pull
// it calls for, at the header's end. Out of room the branch is cut first.
func (g *gitPanel) endControls(th *ui.Theme, view gitLogView, in gitPanelInput) []layout.FlexChild {
	actions := layout.Rigid(func(gtx C) D {
		if g.single || g.tab() != gitTabChanges || in.cur.Files == 0 || g.review == nil {
			return D{}
		}
		return layout.Inset{Right: ui.Space(2)}.Layout(gtx, func(gtx C) D { return g.review.layoutActions(gtx, th) })
	})
	branch := layout.Rigid(func(gtx C) D {
		if g.single {
			return D{}
		}
		return g.branchButton(gtx, th, view, in)
	})
	return []layout.FlexChild{
		layout.Flexed(1, func(gtx C) D {
			return layout.E.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min = image.Point{}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, actions, branch)
			})
		}),
		layout.Rigid(func(gtx C) D { return g.syncActions(gtx, th, in) }),
		layout.Rigid(func(gtx C) D { return g.prControl(gtx, th, in) }),
	}
}

func (g *gitPanel) tabsOf(th *ui.Theme, count int) ui.TabsStyle {
	changes := ui.TabsTrigger{Text: i18n.T("git.commit.changes")}
	if count > 0 {
		changes.Trailing = th.Text(ui.TextXS, strconv.Itoa(count)).Muted().Layout
	}
	return th.Tabs(&g.tabs, changes, ui.TabsTrigger{Text: i18n.T("git.panel.history")})
}

// headerFixed is what the left header takes besides the way back. The tabs are
// measured with a count of one digit at least, so one that comes or goes moves
// nothing before them.
func (g *gitPanel) headerFixed(gtx C, th *ui.Theme, files int) int {
	gtx.Constraints.Min = image.Point{}
	return 3*gtx.Dp(ui.Space(2)) + g.tabsOf(th, max(files, 9)).NaturalWidth(gtx)
}

// columnFloor is the narrowest left column that keeps the tabs whole.
func (g *gitPanel) columnFloor(gtx C, th *ui.Theme, files int) unit.Dp {
	return gtx.Metric.PxToDp(g.headerFixed(gtx, th, files) + gtx.Dp(gitBackFloor))
}

// backFit is the left column that holds the way back's name whole beside the
// tabs, 0 where the window has no room for it beside the diff or the name is
// longer than the header ever shows.
func (g *gitPanel) backFit(gtx C, th *ui.Theme, in gitPanelInput, room unit.Dp) unit.Dp {
	b := g.backStyle(th, in)
	// Measured: a live button would take its events here.
	b.Disabled = true
	name := naturalWidth(gtx, b.Layout)
	need := g.headerFixed(gtx, th, in.cur.Files) + name
	if name > gtx.Dp(gitBranchMax) || need > gtx.Dp(room) {
		return 0
	}
	return gtx.Metric.PxToDp(need)
}

// backMax is the way back's room. Wide, it is cut against the narrower of the
// two columns in every state, so the tabs hold their place from one island to
// two and from one tab to the other.
func (g *gitPanel) backMax(gtx C, th *ui.Theme, files int) int {
	most := gtx.Dp(gitBranchMax)
	if g.single {
		// The header's end keeps room for its button's icon at least.
		end := gtx.Dp(ui.Space(2)) + gtx.Dp(ui.RowHeight)
		return min(most, max(g.width-g.headerFixed(gtx, th, files)-end, gtx.Dp(gitBackFloor)))
	}
	column := max(gtx.Dp(unit.Dp(min(g.changesCol.rem, g.logCol.rem)*remDp)), gtx.Dp(g.changesCol.fit))
	return min(most, max(column-g.headerFixed(gtx, th, files), gtx.Dp(gitBackFloor)))
}
