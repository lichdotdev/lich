package main

import (
	"image"
	"slices"
	"strconv"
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

// channelView is what a channel's row shows: the channel, and whether it is the one on the stage.
type channelView struct {
	api.Channel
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

// channelRows are a row per channel, under the Channels heading.
func (s *sidebar) channelRows(th *ui.Theme, channels []channelView, act *sidebarAction) []layout.FlexChild {
	var children []layout.FlexChild
	for _, c := range channels {
		r := sessionRow{kind: rowChannel, key: channelRowPrefix + c.ID, channel: c}
		children = append(children, layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: cardGap}.Layout(gtx, func(gtx C) D { return s.channelRow(gtx, th, r, act) })
		}))
	}
	return children
}

func channelMenu(id string, act *sidebarAction) []ui.MenuEntry {
	return []ui.MenuEntry{
		{Label: i18n.T("bots.channels.open"), Icon: icLaunchSession, OnClick: func() { act.channel = id }},
		{Kind: ui.MenuSeparator},
		{Label: i18n.T("bots.channels.delete"), Icon: icRoutineDel, Variant: ui.VariantDestructive, OnClick: func() { act.channelDelete = id }},
	}
}

// channelRow is a channel in the sidebar: the hash in the node column, its
// name, bold with a count while the person has not read it there. A click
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
		name := th.Text(ui.TextSM, c.Name).Muted().Truncated()
		if c.Unread > 0 || c.shown {
			name = name.In(th.Foreground)
		}
		if c.Unread > 0 {
			name = name.Weight(font.SemiBold)
		}
		row := append(treeLead(p),
			layout.Rigid(inNodeColumn(func(gtx C) D { return icChannel.Layout(gtx, ui.Space(3.5), th.Dim()) })),
			ui.Gap(2),
			layout.Flexed(1, name.Layout),
			ui.Gap(2),
			layout.Rigid(func(gtx C) D {
				size := gtx.Dp(cardSlotSize)
				slot := image.Pt(size, size)
				switch {
				case hovered:
					gtx.Constraints = layout.Exact(slot)
					return layout.Center.Layout(gtx, func(gtx C) D {
						return th.DropdownMenu(s.root, more, entries()).Layout(gtx, func(gtx C) D {
							return th.CornerButton(clickable(s.moreClicks, r.key), icGroupMore, more.Opened()).Layout(gtx)
						})
					})
				case c.Unread > 0:
					gtx.Constraints = layout.Constraints{Min: image.Pt(size, 0), Max: gtx.Constraints.Max}
					return layout.Center.Layout(gtx, func(gtx C) D { return unreadPill(gtx, th, c.Unread) })
				}
				return D{Size: slot}
			}),
		)
		return treeRowInset.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.Y = gtx.Dp(itemNode)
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

// unreadPill is a channel's unread count, in gray.
func unreadPill(gtx C, th *ui.Theme, n int) D {
	gtx.Constraints.Min = image.Point{}
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, th.Over(th.Border), ui.RadiusLG) },
		func(gtx C) D {
			return layout.Inset{Left: ui.Space(1.5), Right: ui.Space(1.5)}.Layout(gtx,
				th.Text(ui.Text2XS, strconv.Itoa(n)).Weight(font.SemiBold).Mono().Layout)
		},
	)
}
