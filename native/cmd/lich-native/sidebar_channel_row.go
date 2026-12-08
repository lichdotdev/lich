package main

import (
	"image"
	"slices"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// A channel is a row of the sidebar's channels section, over the blocks of
// sessions: it is no session, so no folder files it and a drag leaves it
// where it is.

const channelRowPrefix = "__channel__:"

// channelRowMarks is how many members' provider marks a channel's row shows.
const channelRowMarks = 3

// channelView is what a channel's row shows: the channel, the provider of
// each member, and whether it is the one on the stage.
type channelView struct {
	api.Channel
	kinds []string
	shown bool
}

// channelViews are projectID's channels as their rows show them. Callers
// hold m.mu.
func (m *model) channelViews(projectID string) []channelView {
	shown := ""
	if m.servicesOn && m.channelsOn {
		shown = m.channel
	}
	var out []channelView
	for _, c := range m.channels.of(projectID) {
		v := channelView{Channel: c, shown: c.ID == shown}
		for _, mem := range c.Members {
			if p, i := m.sessionAt(mem.SessionID); p != nil {
				v.kinds = append(v.kinds, p.Sessions[i].Kind)
			}
		}
		out = append(out, v)
	}
	return out
}

// channelsShown are the channels a filter keeps: by name under a query, and
// none while a phase is picked, since a channel has no phase.
func channelsShown(channels []channelView, f sidebarFilter) []channelView {
	if len(f.phases) > 0 {
		return nil
	}
	query := strings.ToLower(strings.TrimSpace(f.query))
	return slices.DeleteFunc(channels, func(c channelView) bool { return !strings.Contains(strings.ToLower(c.Name), query) })
}

// channelSection is the Channels heading, a row per channel, and the Sessions
// heading over the blocks.
func (s *sidebar) channelSection(th *ui.Theme, channels []channelView, act *sidebarAction) []layout.FlexChild {
	children := []layout.FlexChild{layout.Rigid(sectionHeading(th, i18n.T("bots.channels.section")))}
	for _, c := range channels {
		r := sessionRow{kind: rowChannel, key: channelRowPrefix + c.ID, channel: c}
		children = append(children, layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: cardGap}.Layout(gtx, func(gtx C) D { return s.channelRow(gtx, th, r, act) })
		}))
	}
	return append(children, ui.VGap(2), layout.Rigid(sectionHeading(th, i18n.T("bots.channels.sessionsSection"))))
}

func sectionHeading(th *ui.Theme, text string) layout.Widget {
	return func(gtx C) D {
		return layout.Inset{Left: ui.Space(2), Right: ui.Space(2), Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, th.SectionHeading(text).Layout)
	}
}

func channelMenu(id string, act *sidebarAction) []ui.MenuEntry {
	return []ui.MenuEntry{
		{Label: i18n.T("bots.channels.open"), OnClick: func() { act.channel = id }},
		{Kind: ui.MenuSeparator},
		{Label: i18n.T("bots.channels.delete"), Icon: icRoutineDel, Variant: ui.VariantDestructive, OnClick: func() { act.channelDelete = id }},
	}
}

// channelRow is a channel in the sidebar: the hash in the node column, its
// name, its members' marks and what the person has not read there. A click
// opens it on the stage.
func (s *sidebar) channelRow(gtx C, th *ui.Theme, r sessionRow, act *sidebarAction) D {
	c := r.channel
	menu := s.menuState(s.menus, r.key)
	more := s.menuState(s.moreMenus, r.key)
	hover := clickable(s.checkoutRows, r.key)
	if hover.Clicked(gtx) && !clickable(s.moreClicks, r.key).Hovered() {
		act.channel = c.ID
	}
	entries := func() []ui.MenuEntry { return channelMenu(c.ID, act) }
	hovered := hover.Hovered() || more.Opened()
	p := r.place(false)
	line := func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		row := append(treeLead(p),
			layout.Rigid(inNodeColumn(func(gtx C) D { return icChannel.Layout(gtx, ui.Space(3.5), th.MutedForeground) })),
			ui.Gap(1.5),
			layout.Flexed(1, th.Text(ui.TextSM, c.Name).Weight(font.Medium).Truncated().Layout),
		)
		for _, kind := range c.kinds[:min(len(c.kinds), channelRowMarks)] {
			row = append(row, layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, kind, ui.Space(3.5), markPixel) }), ui.Gap(0.5))
		}
		if c.Unread > 0 {
			row = append(row, ui.Gap(1), layout.Rigid(func(gtx C) D { return th.CountBadge(gtx, c.Unread) }))
		}
		row = append(row, ui.Gap(1), layout.Rigid(func(gtx C) D {
			size := gtx.Dp(cardSlotSize)
			gtx.Constraints = layout.Exact(image.Pt(size, size))
			if !hovered {
				return D{Size: gtx.Constraints.Min}
			}
			return layout.Center.Layout(gtx, func(gtx C) D {
				return th.DropdownMenu(s.root, more, entries()).Layout(gtx, func(gtx C) D {
					return th.CornerButton(clickable(s.moreClicks, r.key), icGroupMore, more.Opened()).Layout(gtx)
				})
			})
		}))
		return treeRowInset.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
		})
	}
	return th.ContextMenuLazy(s.root, menu, entries).Layout(gtx, func(gtx C) D {
		return hover.Layout(gtx, func(gtx C) D {
			return layout.Background{}.Layout(gtx,
				func(gtx C) D { return treeRowFill(gtx, cardLayer(th, "", c.shown, hovered), p) },
				line,
			)
		})
	})
}
