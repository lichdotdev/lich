package main

import (
	"image"
	"image/color"
	"slices"
	"strconv"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// sectionHead is what a section's heading draws: its key, the fold it toggles,
// and what a folded one says about the rows it hides.
type sectionHead struct {
	key    string
	title  string
	folded bool
	count  int
	// badge follows the count while folded: the channels' unread, a waiting
	// session's mark.
	badge layout.Widget
}

// sectionHeading is a section's heading: a click folds the
// section, the fold's chevron shows under the pointer, and a folded one says
// what it hides.
func (s *sidebar) sectionHeading(th *ui.Theme, h sectionHead, act *sidebarAction) layout.FlexChild {
	return layout.Rigid(func(gtx C) D {
		click := clickable(s.checkoutRows, h.key)
		if click.Clicked(gtx) {
			act.fold = h.key
		}
		hint := i18n.T("sidebar.sessionGroupHeader.collapse", i18n.Args{"name": h.title})
		if h.folded {
			hint = i18n.T("sidebar.sessionGroupHeader.expand", i18n.Args{"name": h.title})
		}
		return th.Tooltip(s.root, s.hint("fold:"+h.key), hint).Layout(gtx, func(gtx C) D {
			return click.Layout(gtx, func(gtx C) D { return sectionLine(gtx, th, h, click.Hovered()) })
		})
	})
}

// sectionLine is the heading's row: the label under the room that parts it
// from the rows before.
func sectionLine(gtx C, th *ui.Theme, h sectionHead, hovered bool) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	row := []layout.FlexChild{
		// The count is a size under the label: they share a baseline, not a middle.
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(th.SectionHeading(h.title).Layout),
				ui.Gap(1.5),
				layout.Rigid(th.Text(ui.Text2XS, strconv.Itoa(h.count)).In(th.Faint()).Mono().Layout),
			)
		}),
	}
	if h.folded && h.badge != nil {
		row = append(row, ui.Gap(1.5), layout.Rigid(h.badge))
	}
	row = append(row, layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }))
	if hovered {
		row = append(row, layout.Rigid(func(gtx C) D { return foldIcon(!h.folded).Layout(gtx, ui.Space(3), th.MutedForeground) }))
	}
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, cardLayer(th, "", false, hovered), ui.RadiusLG) },
		func(gtx C) D {
			return layout.Inset{Top: sectionHeadPad, Bottom: sectionFoot, Left: rowInset, Right: rowInset}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
			})
		},
	)
}

// The room over and under a section's label (DESIGN.md › Spacing).
var (
	sectionHeadPad = ui.Space(3)
	sectionFoot    = ui.Space(1)
)

// markBadge is a folded section's dot in the mark's tone, nil for no mark.
func markBadge(th *ui.Theme, mark string) layout.Widget {
	var dot color.NRGBA
	switch mark {
	case markWait:
		dot = th.ToneWait
	case markDone:
		dot = th.TonePass
	default:
		return nil
	}
	return func(gtx C) D { return ui.MarkDot(gtx, dot) }
}

// channelsHead is the Channels heading; folded, it counts the channels and
// what the person has not read in them.
func channelsHead(th *ui.Theme, view sidebarView) sectionHead {
	unread := 0
	for _, c := range view.channels {
		unread += c.Unread
	}
	h := sectionHead{key: channelsSectionKey, title: i18n.T("bots.channels.section"), folded: view.channelsFolded, count: len(view.channels)}
	if unread > 0 {
		h.badge = func(gtx C) D { return unreadPill(gtx, th, unread) }
	}
	return h
}

// botsHead is the Bots heading over the bots' block, which it folds.
func botsHead(th *ui.Theme, b blockView) sectionHead {
	return sectionHead{key: b.key, title: b.title, folded: b.collapsed, count: rootCount(b.sessions), badge: markBadge(th, b.mark)}
}

// sessionsHead is the Sessions heading over every other block.
func sessionsHead(th *ui.Theme, view sidebarView, count int) sectionHead {
	return sectionHead{key: sessionsSectionKey, title: i18n.T("bots.channels.sessionsSection"), folded: view.sessionsFolded,
		count: count, badge: markBadge(th, view.sessionsMark)}
}

// headed reports whether the list is split into sections: a project of
// sessions alone has no heading.
func (v sidebarView) headed() bool {
	return len(v.channels) > 0 || slices.ContainsFunc(v.blocks, func(b blockView) bool { return b.kind == blockBots })
}
