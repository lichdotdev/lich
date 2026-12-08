package main

import (
	"image"
	"slices"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// A channel is a row of the sidebar, filed at the top of the block its First
// stands in (its first member's, with no First): it goes where its members
// are, with no folder of its own to keep. It is no session, so a drag leaves
// it where it is.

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

// channelAnchor is the session a channel's row files with.
func channelAnchor(c api.Channel) string {
	if c.First != "" {
		return c.First
	}
	if len(c.Members) > 0 {
		return c.Members[0].SessionID
	}
	return ""
}

// hangChannels files projectID's channels in the blocks that hold their
// anchors, the first block for a channel whose anchor none shows. Callers
// hold m.mu.
func (m *model) hangChannels(projectID string, blocks []blockView) {
	if len(blocks) == 0 {
		return
	}
	shown := ""
	if m.servicesOn && m.channelsOn {
		shown = m.channel
	}
	for _, c := range m.channels.of(projectID) {
		at := slices.IndexFunc(blocks, func(b blockView) bool {
			return slices.ContainsFunc(b.sessions, func(sv sessionView) bool { return sv.ID == channelAnchor(c) })
		})
		if at < 0 {
			at = slices.IndexFunc(blocks, func(b blockView) bool { return b.kind != blockPinned })
		}
		if at < 0 {
			at = 0
		}
		v := channelView{Channel: c, shown: c.ID == shown}
		for _, mem := range c.Members {
			if p, i := m.sessionAt(mem.SessionID); p != nil {
				v.kinds = append(v.kinds, p.Sessions[i].Kind)
			}
		}
		blocks[at].channels = append(blocks[at].channels, v)
	}
}

// channelRows are b's channels, one row each, over its sessions.
func channelRows(b blockView) []sessionRow {
	rows := make([]sessionRow, 0, len(b.channels))
	for _, c := range b.channels {
		rows = append(rows, sessionRow{kind: rowChannel, key: channelRowPrefix + c.ID, channel: c})
	}
	return rows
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
func (s *sidebar) channelRow(gtx C, th *ui.Theme, r sessionRow, b blockView, act *sidebarAction, dragEnded bool) D {
	c := r.channel
	menu := s.menuState(s.menus, r.key)
	more := s.menuState(s.moreMenus, r.key)
	hover := clickable(s.checkoutRows, r.key)
	if hover.Clicked(gtx) && !dragEnded && !clickable(s.moreClicks, r.key).Hovered() {
		act.channel = c.ID
	}
	entries := func() []ui.MenuEntry { return channelMenu(c.ID, act) }
	hovered := hover.Hovered() || more.Opened()
	p := r.place(false)
	p.ground = nodeGround(th, b)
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
