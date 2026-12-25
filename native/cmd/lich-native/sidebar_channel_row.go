package main

import (
	"cmp"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// A channel is a row of the sidebar's Bots list, among the bots: it is no
// session, so no folder files it and a drag leaves it where it is.

const channelRowPrefix = "__channel__:"

// channelView is what a channel's row shows: the channel, its members' looks
// in answer order, and whether it is the one on the stage.
type channelView struct {
	api.Channel
	looks []string
	shown bool
	// waiting is a member waiting on the person and working one the thread
	// shows live, each nil when none is.
	waiting, working *sessionView
}

// mark is the member whose corner ends the row, nil where the unread count or
// nothing does: someone waiting beats the count, and the count beats work.
func (c channelView) mark() *sessionView {
	if c.waiting != nil || c.Unread > 0 {
		return c.waiting
	}
	return c.working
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
		v := channelView{Channel: c, looks: m.memberLooks(c), shown: c.ID == shown}
		v.waiting, v.working = m.channelMembersAt(c)
		out = append(out, v)
	}
	return out
}

// channelMembersAt follows the thread's rules: whom it says is waiting, and
// whose live block it draws first. Callers hold m.mu.
func (m *model) channelMembersAt(c api.Channel) (waiting, working *sessionView) {
	for _, member := range c.Members {
		sv, _ := m.sessionViewLocked(cmp.Or(member.Seat, member.SessionID))
		if sv = onPerson(sv, member); sv.status == statusWaiting {
			waiting = &sv
			break
		}
	}
	noWorkers := func(string) []sessionView { return nil }
	if live := liveMembers(c, m.sessionViewLocked, noWorkers, time.Now()); len(live) > 0 {
		working = &live[0].seat
	}
	return waiting, working
}

// looksOf is memberLooks for a caller not holding m.mu.
func (m *model) looksOf(c api.Channel) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.memberLooks(c)
}

// memberLooks are the looks of c's members, what its picture is made of.
func (m *model) memberLooks(c api.Channel) []string {
	looks := make([]string, len(c.Members))
	for i, member := range c.Members {
		bot, _ := m.bots.of(member.SessionID)
		looks[i] = bot.Look
	}
	return looks
}

// channelsShown are the channels a filter keeps: by name under a query, and
// none while a phase is picked, since a channel has no phase.
func channelsShown(channels []channelView, f sidebarFilter) []channelView {
	if len(f.phases) > 0 {
		return nil
	}
	matches := channelQuery(f.query)
	return slices.DeleteFunc(channels, func(c channelView) bool { return !matches(c.Name) })
}

func channelQuery(query string) func(string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	return func(name string) bool { return strings.Contains(strings.ToLower(name), query) }
}

func channelMenu(id string, act *sidebarAction, rename func()) []ui.MenuEntry {
	return []ui.MenuEntry{
		{Label: i18n.T("bots.channels.open"), Icon: icLaunchSession, OnClick: func() { act.channel = id }},
		{Label: i18n.T("sidebar.sessionCard.rename"), Icon: icMenuRename, OnClick: rename},
		{Kind: ui.MenuSeparator},
		{Label: i18n.T("bots.channels.delete"), Icon: icRoutineDel, Variant: ui.VariantDestructive, OnClick: func() { act.channelDelete = id }},
	}
}

// channelRow is a channel in the Bots list: its members' faces, its name and
// when it last moved, and its last message, under the count of what the person
// has not read there. The end of the second line holds one thing: a member
// waiting on the person, else that count, else a member at work. A click opens
// it on the stage; renaming, the name is a field over the whole first line.
func (s *sidebar) channelRow(gtx C, th *ui.Theme, r sessionRow, act *sidebarAction, names []api.Channel) D {
	c := r.channel
	menu := s.menuState(s.menus, r.key)
	more := s.menuState(s.moreMenus, r.key)
	rename, ok := s.renames[r.key]
	if !ok {
		rename = new(ui.InlineEdit)
		s.renames[r.key] = rename
	}
	hover := clickable(s.checkoutRows, r.key)
	if hover.Clicked(gtx) && !clickable(s.moreClicks, r.key).Hovered() && !rename.Active() {
		act.channel = c.ID
	}
	entries := func() []ui.MenuEntry { return channelMenu(c.ID, act, func() { rename.Start(c.Name) }) }
	hovered := hover.Hovered() || more.Opened()
	fill := cardLayer(th, "", c.shown, hovered)
	th = th.On(cardFill(th, "", c.shown, hovered))
	taken := func(name string) bool {
		return nameTaken(slices.DeleteFunc(slices.Clone(names), func(o api.Channel) bool { return o.ID == c.ID }), api.ChannelName(name))
	}
	name := func(gtx C) D {
		if rename.Active() {
			field := th.InlineEdit(rename, ui.TextSM).Weight(font.Medium)
			field.Bleed = ui.Space(1)
			field.MaxLen, field.Refuse = api.ChannelNameLimit, taken
			d, res := field.Layout(gtx)
			if res.Outcome == ui.InlineEditCommitted {
				value := api.ChannelName(res.Value)
				act.channelEdit = api.EditChannelOptions{ID: c.ID, Name: &value}
			}
			return d
		}
		label := th.Text(ui.TextSM, c.Name).Weight(font.Medium).In(rowInk(th, c.shown)).Truncated()
		if c.Unread > 0 {
			label = label.Weight(font.SemiBold).In(th.Foreground)
		}
		return label.Layout(gtx)
	}
	last := func(gtx C) D {
		if rename.Active() && taken(rename.Text()) {
			return th.Text(ui.TextXS, i18n.T("bots.channels.taken")).In(th.Ink(th.Destructive)).Truncated().Layout(gtx)
		}
		ink := th.Dim()
		if c.Unread > 0 {
			ink = th.Soft()
		}
		return th.Text(ui.TextXS, lastMessage(c.Channel)).In(ink).Truncated().Layout(gtx)
	}
	top := []layout.FlexChild{layout.Flexed(1, name)}
	if !rename.Active() {
		top = append(top, rowStamp(th, c.LastAt))
	}
	row := th.ContextMenuLazy(s.root, menu, entries)
	return row.Layout(gtx, func(gtx C) D {
		return hover.Layout(gtx, func(gtx C) D {
			return layout.Background{}.Layout(gtx,
				func(gtx C) D { return treeRowFill(gtx, fill, treePlace{}) },
				func(gtx C) D {
					return itemRow(gtx,
						func(gtx C) D { return channelPicture(gtx, th, c.looks, botTile) },
						top,
						[]layout.FlexChild{layout.Flexed(1, last), ui.Gap(1.5), layout.Rigid(func(gtx C) D {
							size := gtx.Dp(cardSlotSize)
							slot := image.Pt(size, size)
							switch {
							case hovered && !rename.Active():
								gtx.Constraints = layout.Exact(slot)
								return layout.Center.Layout(gtx, func(gtx C) D {
									return th.DropdownMenu(s.root, more, entries()).Layout(gtx, func(gtx C) D {
										return th.CornerButton(clickable(s.moreClicks, r.key), icGroupMore, more.Opened()).Layout(gtx)
									})
								})
							case c.mark() != nil:
								gtx.Constraints = layout.Exact(slot)
								d, _ := s.statusCorner(gtx, th, c.mark())
								return d
							case c.Unread > 0:
								gtx.Constraints = layout.Constraints{Min: image.Pt(size, 0), Max: gtx.Constraints.Max}
								return layout.Center.Layout(gtx, func(gtx C) D { return unreadPill(gtx, th, c.Unread) })
							}
							return D{Size: image.Pt(0, size)}
						})})
				},
			)
		})
	})
}

// lastMessage is a channel row's second line: who wrote last and what, else
// what the channel is for.
func lastMessage(c api.Channel) string {
	if c.LastText == "" {
		return cmp.Or(c.Topic, i18n.T("bots.channels.noMessages"))
	}
	author := c.LastAuthor
	if author == "" {
		author = i18n.T("bots.channels.you")
	}
	return i18n.T("bots.channels.lastLine", i18n.Args{"name": author, "text": c.LastText})
}

// rowInk is a two line row's name: the strongest on the lit one.
func rowInk(th *ui.Theme, lit bool) color.NRGBA {
	if lit {
		return th.Foreground
	}
	return th.Soft()
}

// itemRow is a bot's or a channel's row: its face in the botTile column, and
// two lines beside it.
func itemRow(gtx C, tile layout.Widget, top, bottom []layout.FlexChild) D {
	return treeRowInset.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(botRow))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(botTile), gtx.Dp(botTile)))
				return tile(gtx)
			}),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D {
				gtx.Constraints.Min.Y = 0
				line := func(children []layout.FlexChild) layout.FlexChild {
					return layout.Rigid(func(gtx C) D {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
					})
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, line(top), ui.VGap(0.5), line(bottom))
			}),
		)
	})
}

// rowStamp is when a row last moved, at the end of its first line.
func rowStamp(th *ui.Theme, at int64) layout.FlexChild {
	return layout.Rigid(func(gtx C) D {
		if at == 0 {
			return D{}
		}
		return layout.Inset{Left: ui.Space(1.5)}.Layout(gtx, th.Text(ui.TextXS, rowTime(time.Unix(at, 0).In(gtx.Now.Location()), gtx.Now)).In(th.Dim()).Layout)
	})
}

// rowTime is t's clock on the day it is now's, else its date alone.
func rowTime(t, now time.Time) string {
	switch {
	case sameDay(t, now):
		return t.Format(chatClock)
	case t.Year() == now.Year():
		return usageDate(t)
	}
	return i18n.T("usage.dateYear", i18n.Args{"month": shortMonth(t.Month()), "day": t.Day(), "year": strconv.Itoa(t.Year())})
}

// pictureSide is the side the places of a channel's picture are given in.
const pictureSide = 36

// A face of a channel's picture, in pictureSide units.
type pictureFace struct{ x, y, side int }

// picturePlaces is where a channel of n members draws them: one whole, two on
// the diagonal, three one over two, four in a grid, and of five or more three
// with a count in the fourth place.
func picturePlaces(n int) []pictureFace {
	switch n {
	case 0:
		return nil
	case 1:
		return []pictureFace{{2, 2, 32}}
	case 2:
		return []pictureFace{{1, 2, 20}, {15, 14, 20}}
	case 3:
		return []pictureFace{{8, 0, 20}, {0, 15, 20}, {16, 15, 20}}
	}
	grid := []pictureFace{{0, 0, 20}, {16, 0, 20}, {0, 15, 20}, {16, 15, 20}}
	if n > 4 {
		return grid[:3]
	}
	return grid
}

// channelPicture is a channel's picture, a side square: its members' faces in
// answer order, still.
func channelPicture(gtx C, th *ui.Theme, looks []string, side unit.Dp) D {
	size := image.Pt(gtx.Dp(side), gtx.Dp(side))
	gtx.Constraints = layout.Exact(size)
	radius := ui.RadiusLG
	if side < botTile {
		radius = ui.RadiusMD
	}
	ui.Fill(gtx, th.Tile(), radius)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(radius)).Push(gtx.Ops).Pop()
	scale := float32(size.X) / pictureSide
	at := func(x, y int) image.Point {
		return image.Pt(int(float32(x)*scale+0.5), int(float32(y)*scale+0.5))
	}
	for i, p := range picturePlaces(len(looks)) {
		off := op.Offset(at(p.x, p.y)).Push(gtx.Ops)
		face := gtx.Metric.PxToDp(at(p.side, 0).X)
		drawLook(gtx, looks[i], botPose{name: poseIdle, still: true}, face)
		off.Pop()
	}
	if len(looks) > 4 {
		defer op.Offset(at(19, 19)).Push(gtx.Ops).Pop()
		count := gtx
		count.Constraints = layout.Constraints{Max: size}
		th.Text(ui.Text2XS, "+"+strconv.Itoa(len(looks)-3)).In(th.Soft()).Layout(count)
	}
	return D{Size: size}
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
