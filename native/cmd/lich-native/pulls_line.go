package main

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The Pulls screen's lists are one line a row, the sidebar's: a glyph in the
// rings' column, the text in the names', who and when in columns at the right.
var (
	pullsLineHeight = ui.RowHeight
	pullsLineGap    = ui.Space(1.5)
	lineWhoWidth    = ui.Space(22)
	lineWhenWidth   = ui.Space(10)
	// pullsTextX is where the lines' text starts, from the island's edge.
	pullsTextX = pullsPadX + 2*sessionTreeRingR + pullsLineGap
)

// lineWhoMin is the narrowest line that names its author: under it the title
// takes the room.
var lineWhoMin = unit.Dp(560)

// pullsLine is one row of a list: content, inset as the sidebar's rows.
func pullsLine(gtx C, th *ui.Theme, click *ui.Clickable, on bool, content func(gtx C, th *ui.Theme) D) D {
	return layout.Inset{Left: pullsRowEdge, Right: pullsRowEdge}.Layout(gtx, func(gtx C) D {
		return th.NavRow(gtx, click, on, pullsLineHeight, pullsRowPadX, content)
	})
}

// lineGlyph is a line's leading glyph in the rings' column.
func lineGlyph(th *ui.Theme, ic *icons.Icon, word string, fg color.NRGBA) layout.Widget {
	return inNodeColumn(func(gtx C) D { return pullState(gtx, th, ic, word, fg) })
}

// lineText is a line's title and the facts after it. Where they do not all
// fit whole the last facts go first, and then the title is cut: the first
// fact, the number or the hash, always stays.
// want is the title's natural width.
func lineText(gtx C, want int, title layout.Widget, facts ...layout.Widget) D {
	gtx.Constraints.Min = image.Point{}
	room := gtx.Constraints.Max.X
	gap := gtx.Dp(ui.Space(2))
	widths := 0
	for _, f := range facts {
		widths += gap + naturalWidth(gtx, f)
	}
	for len(facts) > 1 && want+widths > room {
		widths -= gap + naturalWidth(gtx, facts[len(facts)-1])
		facts = facts[:len(facts)-1]
	}
	children := []layout.FlexChild{layout.Rigid(func(gtx C) D {
		gtx.Constraints.Max.X = max(min(want, room-widths), 0)
		return title(gtx)
	})}
	for _, f := range facts {
		children = append(children, ui.Gap(2), layout.Rigid(f))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// naturalWidth is how wide w draws itself given all the room it wants.
func naturalWidth(gtx C, w layout.Widget) int {
	defer op.Record(gtx.Ops).Stop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(maxLineWidth, gtx.Constraints.Max.Y)}
	return w(gtx).Size.X
}

// maxLineWidth is wider than any line; the shaper overflows past 1<<24.
const maxLineWidth = 1 << 20

// lineWho is who and when in their columns at a line's end.
func lineWho(th *ui.Theme, narrow bool, who, when string) []layout.FlexChild {
	age := ui.FixedColumn(lineWhenWidth, ui.AlignEnd(th.Text(ui.TextXS, when).Mono().Muted().Layout))
	if narrow {
		return []layout.FlexChild{ui.Gap(2), age}
	}
	return []layout.FlexChild{ui.Gap(6), ui.FixedColumn(lineWhoWidth, th.Text(ui.TextXS, who).Muted().Layout), age}
}

// pullsHeading is the heading over a group of lines and how many it has,
// where their glyphs start.
func pullsHeading(gtx C, th *ui.Theme, label string, count int, top unit.Dp) D {
	heading := th.SectionHeading(label)
	heading.Size = ui.Text2XS
	return layout.Inset{Left: pullsPadX, Top: top, Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(heading.Layout),
			ui.Gap(1.5),
			layout.Rigid(th.Text(ui.TextXS, strconv.Itoa(count)).Muted().Layout),
		)
	})
}

// pullsNote is the one muted line a list says in place of its rows.
func pullsNote(gtx C, th *ui.Theme, text string) D {
	return layout.Inset{Left: pullsTextX, Right: pullsPadX, Top: ui.Space(2)}.Layout(gtx, th.Text(ui.TextSM, text).Muted().Wrapped().Layout)
}

// skeletonLine is a line while its list loads: the glyph, a title title wide
// of the room, and what its right columns hold.
func skeletonLine(gtx C, th *ui.Theme, title float32) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Inset{Left: pullsPadX, Right: pullsPadX}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(inNodeColumn(th.SkeletonBar(ui.Space(3.5), pullsLineHeight, ui.Space(3.5)).Layout)),
			layout.Rigid(layout.Spacer{Width: pullsLineGap}.Layout),
			layout.Flexed(1, func(gtx C) D {
				full := gtx.Metric.PxToDp(gtx.Constraints.Max.X)
				d := th.SkeletonBar(full*unit.Dp(title), pullsLineHeight, ui.Space(3)).Layout(gtx)
				d.Size.X = gtx.Constraints.Max.X
				return d
			}),
			layout.Rigid(th.SkeletonBar(ui.Space(18), pullsLineHeight, ui.Space(3)).Layout),
		)
	})
}

// authorOf is the name a commit is credited to, its GitHub login when it has
// one.
func authorOf(c backend.PRCommit) string {
	if c.Login != "" {
		return c.Login
	}
	return c.Name
}
