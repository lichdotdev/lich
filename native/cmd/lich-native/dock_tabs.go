package main

import (
	"image"
	"strconv"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// The dock's tabs stand at the left of its header: the one on screen spells
// out its name and what it holds, the others are icons.
var (
	dockTabGap = ui.Space(1.5)
	// dockTabPadX, dockTabPartGap and dockTabIcon are the open tab's side
	// padding, the gap between its parts and its glyph.
	dockTabPadX    = ui.Space(2.5)
	dockTabPartGap = ui.Space(1.5)
	dockTabIcon    = ui.Space(3.5)
	// dockTabOpenMin is the least room the open tab is left with: its icon and
	// most of a short name.
	dockTabOpenMin = ui.Space(24)
	// dockTabMark is the dot on a tab that holds something, near the icon's
	// top right corner.
	dockTabMark       = ui.Space(1.25)
	dockTabMarkOffset = ui.Space(1)
)

// dockTabButton is one tab's clickable and tooltip.
type dockTabButton struct {
	click ui.Clickable
	tip   ui.Tooltip
}

// dockTabSpec is a tab as the header draws it. count is how much the tab
// holds (changed files, artifacts): a dot on its icon, in ToneWait while
// waiting is set (Review over a checkout with conflicts), and the number on
// the open tab, with added and deleted after it.
type dockTabSpec struct {
	glyph          icons.Glyph
	label          string
	count          int
	added, deleted int
	waiting        bool
}

// tabSpecs are lich's tabs and then the extensions', in the order selectedTab
// and pickTab count them.
func (d *dock) tabSpecs(in dockInput) []dockTabSpec {
	review := dockTabSpec{glyph: icDockReview, label: i18n.T("dock.rightDock.tabReview")}
	if in.isGit {
		review.count, review.added, review.deleted = in.git.Files, in.git.Added, in.git.Deleted
		review.waiting = len(in.git.Conflicted) > 0
	}
	specs := []dockTabSpec{
		{glyph: icDockCode, label: i18n.T("dock.rightDock.tabCode")},
		review,
		{glyph: icDockArtifacts, label: i18n.T("dock.rightDock.tabArtifacts"), count: d.artifacts.count(in.sessionID)},
		{glyph: icBot, label: i18n.T("bots.tab.title")},
	}
	for _, p := range in.placed {
		specs = append(specs, dockTabSpec{glyph: p.glyph, label: p.title})
	}
	return specs
}

// actTabs opens the tab a click picked. It runs before the stage row reads the
// dock, so the frame that took the click already draws the tab.
func (d *dock) actTabs(gtx C) {
	for i, b := range d.tabButtons {
		for b.click.Clicked(gtx) {
			d.pickTab(i, d.placed)
		}
	}
}

// tabs is the row of tabs at the header's left, in the room its actions leave.
func (d *dock) tabs(gtx C, th *ui.Theme, root *ui.Root, in dockInput) D {
	specs := d.tabSpecs(in)
	d.placed = in.placed
	for len(d.tabButtons) < len(specs) {
		d.tabButtons = append(d.tabButtons, new(dockTabButton))
	}
	d.tabButtons = d.tabButtons[:len(specs)]
	selected := d.selectedTab(in.placed)
	room := gtx.Constraints.Max.X - (len(specs)-1)*gtx.Dp(ui.BarButtonSize+dockTabGap)
	gtx.Constraints.Min = image.Point{}
	var row []layout.FlexChild
	for i, s := range specs {
		if i > 0 {
			row = append(row, layout.Rigid(layout.Spacer{Width: dockTabGap}.Layout))
		}
		row = append(row, layout.Rigid(func(gtx C) D {
			if i == selected {
				gtx.Constraints.Max.X = room
				return openDockTab(gtx, th, d.tabButtons[i], s)
			}
			return dockTabButtonLayout(gtx, th, root, d.tabButtons[i], s)
		}))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
}

// tabsNeed is the header's width with n tabs and the three actions a tab has
// at most in a dock too narrow to split.
func tabsNeed(gtx C, n int) int {
	const actions = 3
	return gtx.Dp(dockTabOpenMin) + (n-1)*gtx.Dp(ui.BarButtonSize+dockTabGap) + actions*gtx.Dp(ui.IconActionSize) + gtx.Dp(dockHeaderSpare)
}

// openDockTab is the tab on screen: its icon, its name, how much it holds and
// the lines changed. What does not fit goes, the lines first and then the
// count, and a name too long is cut.
func openDockTab(gtx C, th *ui.Theme, b *dockTabButton, s dockTabSpec) D {
	ground := th.Over(th.Accent)
	on := th.On(ground)
	face := openDockTabFace(on, s)
	for len(face) > 1 && naturalWidth(gtx, openDockTabRow(on, s, face)) > gtx.Constraints.Max.X {
		face = face[:len(face)-1]
	}
	return b.click.Layout(gtx, func(gtx C) D {
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, ground, ui.RadiusMD) },
			openDockTabRow(on, s, face))
	})
}

// openDockTabFace is what the open tab says after its icon, the last of it
// the first to go.
func openDockTabFace(th *ui.Theme, s dockTabSpec) []layout.Widget {
	face := []layout.Widget{th.Text(ui.TextSM, s.label).Weight(font.Medium).Truncated().Layout}
	if s.count > 0 {
		face = append(face, th.Text(ui.TextXS, strconv.Itoa(s.count)).Muted().Layout)
	}
	if s.added > 0 || s.deleted > 0 {
		face = append(face, th.DiffStat(s.added, s.deleted).Layout)
	}
	return face
}

func openDockTabRow(th *ui.Theme, s dockTabSpec, face []layout.Widget) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Left: dockTabPadX, Right: dockTabPadX}.Layout(gtx, func(gtx C) D {
			row := []layout.FlexChild{layout.Rigid(layout.Spacer{Height: ui.BarButtonSize}.Layout), layout.Rigid(func(gtx C) D { return s.glyph.Layout(gtx, dockTabIcon, th.Foreground) })}
			for _, w := range face {
				row = append(row, layout.Rigid(layout.Spacer{Width: dockTabPartGap}.Layout), layout.Rigid(w))
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
		})
	}
}

// dockTabButtonLayout is a tab not on screen: the bar's icon button, with the
// tab's name in a tooltip.
func dockTabButtonLayout(gtx C, th *ui.Theme, root *ui.Root, b *dockTabButton, s dockTabSpec) D {
	button := func(gtx C) D { return th.BarIconButton(&b.click, s.glyph, false).Layout(gtx) }
	tipped := func(gtx C) D { return th.Tooltip(root, &b.tip, s.label).Layout(gtx, button) }
	if s.count == 0 {
		return tipped(gtx)
	}
	return layout.Stack{Alignment: layout.NE}.Layout(gtx,
		layout.Stacked(tipped),
		layout.Stacked(func(gtx C) D {
			return layout.Inset{Top: dockTabMarkOffset, Right: dockTabMarkOffset}.Layout(gtx, func(gtx C) D {
				side := gtx.Dp(dockTabMark)
				tone := th.Foreground
				if s.waiting {
					tone = th.ToneWait
				}
				paint.FillShape(gtx.Ops, tone, clip.Ellipse{Max: image.Pt(side, side)}.Op(gtx.Ops))
				return D{Size: image.Pt(side, side)}
			})
		}),
	)
}
