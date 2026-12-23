package main

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/filetree"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// skeletonRows fills a tab with rows, bounded for an unbounded height; its
// first one stands where the loaded list's does.
var skeletonRows = ui.SkeletonFill{MaxRows: listSkeletonMaxRows}

// skeletonList is the Commits or Checks tab: lines filling the panel.
func skeletonList(gtx C, th *ui.Theme) D {
	return skeletonRows.Layout(gtx, func(gtx C, i int) D {
		return skeletonLine(gtx, th, skeletonTitles[i%len(skeletonTitles)])
	})
}

// skeletonConversation is the conversation while it is read, its entries as
// far apart as the loaded ones.
func skeletonConversation(gtx C, th *ui.Theme) D {
	rows := skeletonTalkRows(th, listSkeletonMaxRows)
	return skeletonRows.Layout(gtx, func(gtx C, i int) D { return rows[i](gtx) })
}

func skeletonTalkRows(th *ui.Theme, n int) []layout.Widget {
	return talkSpaced(skeletonTalk(th, n))
}

func skeletonTalk(th *ui.Theme, n int) []talkRow {
	rows := make([]talkRow, n)
	for i := range rows {
		rows[i] = talkRow{talkSaid, func(gtx C) D { return skeletonTalkEntry(gtx, th, i) }}
	}
	return rows
}

// skeletonTalkEntry is talkEntry's shape: the avatar beside the byline and a
// few lines of Markdown.
func skeletonTalkEntry(gtx C, th *ui.Theme, i int) D {
	return talkColumn(gtx, func(gtx C) D {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(th.Skeleton(authorAvatarSize, authorAvatarSize).Layout),
			layout.Rigid(layout.Spacer{Width: authorAvatarGap}.Layout),
			layout.Flexed(1, func(gtx C) D {
				full := gtx.Metric.PxToDp(gtx.Constraints.Max.X)
				children := []layout.FlexChild{
					layout.Rigid(th.SkeletonText(ui.TextSM, ui.Space(40)).Layout),
					ui.VGap(0.5),
				}
				for j := range 1 + i%3 {
					children = append(children, layout.Rigid(skeletonMarkdownLine(th, full*unit.Dp(skeletonProseLines[j]))))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),
		)
	})
}

// skeletonMarkdownLine is a line of a Markdown body w wide.
func skeletonMarkdownLine(th *ui.Theme, w unit.Dp) layout.Widget {
	return func(gtx C) D {
		line := gtx.Metric.PxToDp(int(float32(gtx.Sp(markdown.BodySize)) * markdown.LineHeightScale))
		return th.SkeletonBar(w, line, gtx.Metric.PxToDp(gtx.Sp(markdown.BodySize))).Layout(gtx)
	}
}

// skeletonFiles is filesTab: the toolbar over the tree, when shown, beside
// the file cards, each a header over lines of diff.
func (v *pullView) skeletonFiles(gtx C, th *ui.Theme) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Left: ui.Space(3), Right: ui.Space(3), Bottom: ui.Space(1.5)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(th.Skeleton(ui.Space(6), ui.Space(6)).Layout),
					ui.Gap(2),
					layout.Rigid(th.SkeletonText(ui.TextXS, ui.Space(22)).Layout),
				)
			})
		}),
		layout.Flexed(1, func(gtx C) D {
			gtx.Constraints.Min = gtx.Constraints.Max
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					if v.tree.hidden {
						return D{}
					}
					rem := v.tree.widthRem
					if rem == 0 {
						rem = treeDefaultRem
					}
					w := gtx.Dp(unit.Dp(rem * remDp))
					gtx.Constraints = layout.Exact(image.Pt(w, gtx.Constraints.Max.Y))
					return skeletonTree(gtx, th)
				}),
				layout.Flexed(1, func(gtx C) D { return skeletonCards(gtx, th) }),
			)
		}),
	)
}

// skeletonTree is the tree's rows: a folder, then its files indented under it.
func skeletonTree(gtx C, th *ui.Theme) D {
	return layout.Inset{Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return skeletonRows.Layout(gtx, func(gtx C, i int) D {
			depth := min(i%4, 2)
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			indent := ui.Space(2) + filetree.IndentBase + filetree.Indent*unit.Dp(depth)
			gtx.Constraints.Min.Y = gtx.Dp(ui.RowHeight)
			return layout.Inset{Left: indent, Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(th.SkeletonText(ui.TextXS, ui.Space(16+4*float32(i%3))).Layout),
					layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
					layout.Rigid(th.SkeletonText(ui.TextXS, ui.Space(6)).Layout),
				)
			})
		})
	})
}

// skeletonDiffLines is how many lines of diff each skeleton card shows.
const skeletonDiffLines = 6

// skeletonCards is cardItem after cardItem, each a header over its lines of
// diff.
func skeletonCards(gtx C, th *ui.Theme) D {
	return skeletonRows.Layout(gtx, func(gtx C, i int) D {
		inset := layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(2.5)}
		if i == 0 {
			inset.Top = ui.Space(2)
		}
		return inset.Layout(gtx, func(gtx C) D {
			children := []layout.FlexChild{}
			if i > 0 {
				children = append(children, layout.Rigid(func(gtx C) D { return layout.Spacer{Height: ui.Space(2.5)}.Layout(gtx) }))
			}
			children = append(children, layout.Rigid(func(gtx C) D { return skeletonCardHeader(gtx, th, i) }))
			full := gtx.Metric.PxToDp(gtx.Constraints.Max.X)
			for j := range skeletonDiffLines {
				w := full * unit.Dp(skeletonProseLines[j%len(skeletonProseLines)]) * 0.7
				children = append(children, layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: ui.Space(2)}.Layout(gtx, th.SkeletonText(ui.TextXS, w).Layout)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

// skeletonCardHeader is fileCard.header: the file's name and its +/- in a line
// as tall as the header's icon buttons make it.
func skeletonCardHeader(gtx C, th *ui.Theme, i int) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(layout.Spacer{Height: ui.Space(6)}.Layout),
			layout.Flexed(1, ui.Spanning(th.SkeletonText(ui.TextXS, ui.Space(40+8*float32(i%3))).Layout)),
			layout.Rigid(th.SkeletonText(ui.TextXS, ui.Space(10)).Layout),
		)
	})
}
