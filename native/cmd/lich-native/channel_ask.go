package main

import (
	"cmp"
	"slices"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// A member whose seat is a chat that waits on the person is answered in its
// channel, over the composer, in the chat's own box. Each seat has its own
// pane, which keeps that box's scroll and what was written in it. The box
// never takes the keyboard by itself: its keys work once the person puts it
// there.

// channelAsk is a member whose seat waits: on question when it has one, as in
// the chat, on permit otherwise.
type channelAsk struct {
	member           api.ChannelMember
	seat             sessionView
	question, permit *backend.ChatItem
}

// channelAskState is the box's side of a channelsScreen: the seat on show in
// each channel, the item whose card had the keys in the last frame, and
// whether this frame's click was on a tab, which hands the card nothing.
type channelAskState struct {
	shown  map[string]string
	held   string
	tabbed bool
	click  gesture.Click
	motion panelMotion
}

// askOf is what member m's seat waits on, read off its conversation, which is
// read here the first time the seat is seen waiting. A seat in a terminal has
// no box.
func (u *window) askOf(m api.ChannelMember) (channelAsk, bool) {
	if m.Seat == "" {
		return channelAsk{}, false
	}
	seat, ok := u.model.sessionViewOf(m.Seat)
	if !ok || seat.View != api.ViewChat {
		return channelAsk{}, false
	}
	if seat.status == statusWaiting {
		u.model.ensureChat(u.ctx, seat.ID)
	}
	items := u.model.chat.of(seat.ID)
	a := channelAsk{member: m, seat: seat, question: questionWaiting(items), permit: permissionWaiting(items)}
	return a, a.question != nil || a.permit != nil
}

// channelAsks are c's members that wait, in the order they asked.
func (u *window) channelAsks(c api.Channel) []channelAsk {
	var asks []channelAsk
	for _, m := range c.Members {
		if a, ok := u.askOf(m); ok {
			asks = append(asks, a)
		}
	}
	slices.SortStableFunc(asks, func(a, b channelAsk) int { return cmp.Compare(b.seat.age, a.seat.age) })
	return asks
}

// shownAsk is the one of asks on show in channel id: it stays until answered,
// whoever asks after it.
func (s *channelAskState) shownAsk(id string, asks []channelAsk) channelAsk {
	i := max(slices.IndexFunc(asks, func(a channelAsk) bool { return a.seat.ID == s.shown[id] }), 0)
	if s.shown == nil {
		s.shown = map[string]string{}
	}
	s.shown[id] = asks[i].seat.ID
	return asks[i]
}

// channelFoot is the usage lines, the box of what waits, when something does,
// and the composer. The composer is measured first and the lines come before
// the box, whose height the Flex takes theirs from: a plan scrolls in what
// both leave.
func (u *window) channelFoot(gtx C, th *ui.Theme, p *chatPane, c api.Channel) D {
	macro := op.Record(gtx.Ops)
	composer := u.channelComposer(gtx, th, p, c)
	call := macro.Stop()
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.channelLimits(gtx, th, c) }),
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-composer.Size.Y, 0)
			return u.channelAsking(gtx, th, p, c)
		}),
		layout.Rigid(func(gtx C) D {
			call.Add(gtx.Ops)
			return composer
		}),
	)
}

func (u *window) channelAsking(gtx C, th *ui.Theme, p *chatPane, c api.Channel) D {
	s := &u.channels.ask
	asks := u.channelAsks(c)
	// the row or the box on screen says what that session's toast would
	if u.model.windowFocused() && !th.Overlays.Open() {
		for _, a := range asks {
			u.toaster.DismissPrefix(needsInputPrefix(a.seat.ID))
		}
	}
	item := ""
	s.tabbed = false
	var ap *chatPane
	var a channelAsk
	if len(asks) > 0 {
		for _, k := range asks {
			if clickable(u.channels.opens, "ask:"+c.ID+"/"+k.seat.ID).Clicked(gtx) {
				if s.shown == nil {
					s.shown = map[string]string{}
				}
				s.shown[c.ID], s.tabbed = k.seat.ID, true
			}
		}
		a = s.shownAsk(c.ID, asks)
		ap = u.channels.linksOf(c.ID, a.seat.ID)
		ap.slashRoom = p.slashRoom
		item = a.seat.ID + "/" + cmp.Or(a.question, a.permit).ID
	}
	// A card answered by its keys leaves them nowhere: back to the composer.
	if s.held != "" && s.held != item && !gtx.Focused(&p.editor) {
		gtx.Execute(key.FocusCmd{Tag: &p.editor})
	}
	s.held = ""
	s.motion.track(gtx.Now, item != "", c.ID)
	if item == "" {
		return D{}
	}
	m := op.Record(gtx.Ops)
	d := layout.Inset{Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		head := u.channelAskHead(c, a, asks)
		if a.question != nil {
			return u.channelQuestion(gtx, th, ap, a, head, item)
		}
		return u.channelPermit(gtx, th, ap, a, head, item)
	})
	call := m.Stop()
	defer s.motion.push(gtx, d.Size, 0)()
	call.Add(gtx.Ops)
	return d
}

// channelAskHead is the box's head for a: its face where the chat has a dot,
// or, when several wait, a tab per member.
func (u *window) channelAskHead(c api.Channel, a channelAsk, asks []channelAsk) chatAskHead {
	face := func(gtx C, th *ui.Theme, k channelAsk) D {
		owner, _ := u.model.sessionViewOf(k.member.SessionID)
		// still: the face beside the message, the card and the rail say it waits
		return stillFace(gtx, th, owner, mentionFaceSize)
	}
	head := chatAskHead{who: a.member.Label, mark: func(gtx C, th *ui.Theme) D { return face(gtx, th, a) }}
	if len(asks) == 1 {
		return head
	}
	head.mark = nil
	head.tabs = func(gtx C, th *ui.Theme) D {
		var row []layout.FlexChild
		for _, k := range asks {
			shown := k.seat.ID == a.seat.ID
			name := th.Text(ui.TextXS, k.member.Label).Weight(font.Medium).Muted()
			if shown {
				name = name.In(th.Foreground)
			}
			row = append(row, layout.Rigid(func(gtx C) D {
				return clickable(u.channels.opens, "ask:"+c.ID+"/"+k.seat.ID).Layout(gtx, func(gtx C) D {
					return chatAskPill(gtx, th, shown, layout.Middle,
						layout.Rigid(func(gtx C) D { return face(gtx, th, k) }),
						ui.Gap(1.5),
						layout.Rigid(name.Layout))
				})
			}), ui.Gap(1))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	}
	return head
}

// channelPermit is a permission's box in a channel.
func (u *window) channelPermit(gtx C, th *ui.Theme, p *chatPane, a channelAsk, head chatAskHead, item string) D {
	it := *a.permit
	p.dropQuizzes(nil)
	held := p.permitHeld(gtx, &it)
	p.permit.away = held == nil
	for k, c := range p.answers {
		if c.Clicked(gtx) {
			u.answerChat(a.seat.ID, k.item, k.option)
		}
	}
	head.keys = func(gtx C) { u.permitActs(gtx, p, a.seat.ID, &it) }
	return u.channelCard(gtx, held != nil, &p.permit, item, func(gtx C) D {
		return u.chatPermission(gtx, th, p, a.seat, it, head)
	})
}

// channelQuestion is a question's box in a channel; a plan stands in it,
// which the chat draws in its conversation.
func (u *window) channelQuestion(gtx C, th *ui.Theme, p *chatPane, a channelAsk, head chatAskHead, item string) D {
	// it is drawn; raw answers, whose options are what the agent is told.
	it, raw := *a.question, *a.question
	if it.Question.Proposal != nil {
		plan := it
		head.plan = func(gtx C, th *ui.Theme) D { return u.channelPlan(gtx, th, p, plan) }
	}
	it = questionShown(it)
	p.dropQuizzes(&it)
	q := p.quiz(it.ID, it.Question.Questions)
	q.proposal = it.Question.Proposal != nil
	held := q.held(gtx)
	q.away = !held
	head.keys = func(gtx C) {
		u.questionActs(gtx, p, a.seat, &raw)
		// the keys follow the card from one ask to the next
		if q.moved && held {
			gtx.Execute(key.FocusCmd{Tag: q.target(it.Question.Questions)})
		}
		q.moved = false
	}
	return u.channelCard(gtx, held, q.target(it.Question.Questions), item, func(gtx C) D {
		return chatQuestionCard(gtx, th, q, it.Question.Questions, head)
	})
}

// channelPlan is a plan inside its box, scrolling as a long diff does.
func (u *window) channelPlan(gtx C, th *ui.Theme, p *chatPane, it backend.ChatItem) D {
	if p.permit.scrolled != it.ID {
		p.permit.scrolled = it.ID
		p.permit.list.ScrollTo(0)
	}
	return layout.Inset{Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, int(float32(p.slashRoom)*chatPermitShare))
		gtx.Constraints.Min.Y = 0
		return chatBoxScroll(gtx, th, &p.permit.list, 1, func(gtx C, _ int) D { return u.chatProposal(gtx, th, p, it) })
	})
}

// channelCard is w as a box of the channel: a click on it puts the keyboard on
// target, unless something in it already has it.
func (u *window) channelCard(gtx C, held bool, target event.Tag, item string, w layout.Widget) D {
	s := &u.channels.ask
	clicked := false
	for {
		e, ok := s.click.Update(gtx.Source)
		if !ok {
			break
		}
		clicked = clicked || e.Kind == gesture.KindClick
	}
	if clicked && !held && !s.tabbed {
		gtx.Execute(key.FocusCmd{Tag: target})
		// the caps come with the keys, a frame later
		gtx.Execute(op.InvalidateCmd{})
	}
	if held {
		s.held = item
	}
	m := op.Record(gtx.Ops)
	d := w(gtx)
	call := m.Stop()
	// around the card's controls, so a click on one reaches both
	defer clip.Rect{Max: d.Size}.Push(gtx.Ops).Pop()
	s.click.Add(gtx.Ops)
	call.Add(gtx.Ops)
	return d
}
