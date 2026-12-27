package main

import (
	"image"
	"slices"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icChatRecent = icons.Lucide("history")
	// chatRecentGap is between the line under the box and the list, and
	// chatRecentMinW the narrowest column it is drawn in.
	chatRecentGap  = ui.Space(4)
	chatRecentMinW = ui.Space(90)
)

// chatRecentShown is how many conversations the list holds at most.
const chatRecentShown = 3

// chatRecent is the closed conversations a new chat offers, read once each
// time it becomes empty.
type chatRecent struct {
	mu              sync.Mutex
	asked, resuming bool
	list            []api.ChatRecentConversation
	// visible is whether the last frame drew the list, for the box's Tab.
	visible bool
	clicks  [chatRecentShown]ui.Clickable
	tips    [chatRecentShown]ui.Tooltip
}

// reset forgets the list of a chat that is no longer empty.
func (c *chatRecent) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked, c.resuming, c.visible, c.list = false, false, false, nil
}

func (c *chatRecent) shown() []api.ChatRecentConversation {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.list[:min(len(c.list), chatRecentShown)]
}

func (c *chatRecent) set(list []api.ChatRecentConversation) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.list, c.resuming = list, false
}

// focused is whether the keyboard is on one of the rows.
func (c *chatRecent) focused(src interface{ Focused(event.Tag) bool }) bool {
	for i := range c.clicks {
		if src.Focused(&c.clicks[i].Clickable) {
			return true
		}
	}
	return false
}

// offersRecent is whether sv's new chat lists closed conversations: not a
// bot's, a channel seat's or one another session opened.
func (u *window) offersRecent(sv sessionView) bool {
	_, _, seat := u.model.channels.seatOf(sv.ID)
	return sv.look == "" && sv.OriginSessionID == "" && !seat
}

// readRecent reads the list off the frame. An older server has no such call,
// and its chats list nothing.
func (u *window) readRecent(p *chatPane, id string) {
	c := &p.recent
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.asked {
		return
	}
	c.asked = true
	go func() {
		list, err := u.client.For(id).ChatRecent(u.ctx, id)
		if err != nil {
			return
		}
		c.set(list)
		u.model.invalidate()
	}()
}

// resumeRecent opens conversation in session id once, and only while the
// backend still lists it: a card opened since may hold it.
func (u *window) resumeRecent(p *chatPane, id, conversation string) {
	c := &p.recent
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.resuming {
		return
	}
	c.resuming = true
	go func() {
		client := u.client.For(id)
		list, err := client.ChatRecent(u.ctx, id)
		if err == nil && slices.ContainsFunc(list, func(r api.ChatRecentConversation) bool { return r.Conversation == conversation }) {
			// resuming stands: the chat is read again with the conversation
			if err = client.ChatResume(u.ctx, id, conversation); err == nil {
				return
			}
		}
		u.chatFailed(err)
		c.set(list)
		u.model.invalidate()
	}()
}

// chatRecentList draws the list under the box where it fits the room left,
// at top, and reports the rectangle it took, empty for none.
func (u *window) chatRecentList(gtx C, th *ui.Theme, p *chatPane, sv sessionView, top int) image.Rectangle {
	p.recent.visible = false
	if !u.offersRecent(sv) {
		return image.Rectangle{}
	}
	u.readRecent(p, sv.ID)
	list := p.recent.shown()
	if len(list) == 0 || !p.boxEmpty() {
		return image.Rectangle{}
	}
	for i, r := range list {
		if p.recent.clicks[i].Clicked(gtx) {
			u.resumeRecent(p, sv.ID, r.Conversation)
		}
	}
	return u.placeRecent(gtx, th, p, list, top)
}

// placeRecent draws list's card under top where it fits the room left, and
// reports the rectangle it took, empty for none.
func (u *window) placeRecent(gtx C, th *ui.Theme, p *chatPane, list []api.ChatRecentConversation, top int) image.Rectangle {
	w, h := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	column := chatColumnWidth(gtx, w, u.chatWidth)
	if column < gtx.Dp(chatRecentMinW) {
		return image.Rectangle{}
	}
	at := top + gtx.Dp(chatRecentGap)
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(column, max(h-at, 0))}
	free.Constraints.Min.X = column
	// measured with no events: only a card that fits takes the pointer
	m := op.Record(gtx.Ops)
	measure := free.Disabled()
	measure.Constraints.Max.Y = 1 << 20
	size := u.chatRecentCard(measure, th, p, list).Size
	m.Stop()
	if at+size.Y+gtx.Dp(chatRecentGap) > h {
		return image.Rectangle{}
	}
	p.recent.visible = true
	off := op.Offset(image.Pt((w-column)/2, at)).Push(gtx.Ops)
	u.chatRecentCard(free, th, p, list)
	off.Pop()
	return image.Rect((w-column)/2, at, (w+column)/2, at+size.Y)
}

// chatRecentCard is the card of "Recent" the screen with no project has, on
// the box's width.
func (u *window) chatRecentCard(gtx C, th *ui.Theme, p *chatPane, list []api.ChatRecentConversation) D {
	on := th.On(th.Popover)
	return layout.Background{}.Layout(gtx,
		func(gtx C) D {
			size := gtx.Constraints.Min
			ui.Fill(gtx, on.Surface, ui.RadiusXL)
			ui.InsetBorder(gtx, size, gtx.Dp(ui.RadiusXL), th.Border)
			return D{Size: size}
		},
		func(gtx C) D {
			return layout.UniformInset(homeCardPad).Layout(gtx, func(gtx C) D {
				children := []layout.FlexChild{layout.Rigid(func(gtx C) D {
					gtx.Constraints.Min.Y = gtx.Dp(homeHeaderHeight)
					return layout.W.Layout(gtx, func(gtx C) D {
						return layout.Inset{Left: ui.Space(2)}.Layout(gtx,
							on.Text(ui.TextXS, i18n.T("shell.home.recent")).Weight(font.SemiBold).Muted().Layout)
					})
				})}
				for i, r := range list {
					children = append(children, layout.Rigid(func(gtx C) D { return u.chatRecentRow(gtx, on, p, i, r) }))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		},
	)
}

// chatRecentRow is one conversation: its session's name on one line, whole in
// the tooltip where cut, and when it was closed.
func (u *window) chatRecentRow(gtx C, th *ui.Theme, p *chatPane, i int, r api.ChatRecentConversation) D {
	cut := false
	m := op.Record(gtx.Ops)
	d := th.NavRow(gtx, &p.recent.clicks[i], false, ui.RowHeight, ui.Space(2), func(gtx C, th *ui.Theme) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return icChatRecent.Layout(gtx, homeRowIcon, th.MutedForeground) }),
			ui.Gap(2),
			layout.Flexed(1, func(gtx C) D {
				label := th.Text(ui.TextSM, r.Label).Truncated()
				cut = textWidth(gtx, label) > gtx.Constraints.Max.X
				return label.Layout(gtx)
			}),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextXS, agoLabel(r.ClosedAt, gtx.Now.In(time.Local))).Muted().Layout),
		)
	})
	call := m.Stop()
	tip := ""
	if cut {
		tip = r.Label
	}
	return th.Tooltip(&u.root, &p.recent.tips[i], tip).Layout(gtx, func(gtx C) D {
		call.Add(gtx.Ops)
		return d
	})
}
