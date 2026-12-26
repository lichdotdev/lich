package main

import (
	"cmp"
	"image"
	"math"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// A channel reads as a group conversation: each member's messages in balloons
// at the left, the person's at the right.

// The balloons' geometry, from the approved drawing: the face beside them,
// the room they stop short of the column's right, the space inside a group and
// between two.
var (
	bubbleFace     = ui.Space(9)
	bubbleColumn   = bubbleFace + ui.Space(2)
	bubbleRoom     = ui.Space(20)
	bubbleRunGap   = ui.Space(1)
	bubbleGroupGap = ui.Space(4)
	liveLineGap    = ui.Space(2)
	bubblePadX     = ui.Space(3)
	bubblePadY     = ui.Space(2)
)

// channelPause is how quiet a thread stays before the next line is dated
// again. It is the wait after which lich chases a silent handoff
// (internal/bots followUpAfter): past it, nobody was still on the last message.
const channelPause = 15 * time.Minute

// bubbleTurn is message i of a thread as the conversation draws it: joined goes
// on the group of the row over it, ends has no row joining it, stamp is the
// time line over it, worked the turn it ends and waits that its face shows a
// member waiting on the person. news puts the unread line in the time line's
// place.
type bubbleTurn struct {
	i                   int
	stamp               string
	joined, ends, waits bool
	news                bool
	worked              *api.ChannelMessage
}

// onPerson is sv, what member m answers its channel from, shown as waiting
// while m's last post there waits on the person: that wait outlives the turn,
// whose state no longer says it.
func onPerson(sv sessionView, m api.ChannelMember) sessionView {
	if m.WaitingOnPerson && sv.status != statusWaiting {
		sv.status, sv.aged, sv.idled, sv.quietAt, sv.paused = statusWaiting, false, false, time.Time{}, false
	}
	return sv
}

// lightWaiting marks the last face of each member that waits on the person.
// One at work shows it on its live block instead.
func (u *window) lightWaiting(c api.Channel, msgs []api.ChannelMessage, rows []bubbleTurn, live []liveMember) {
	waiting := map[string]bool{}
	for _, m := range c.Members {
		sv, _ := u.model.sessionViewOf(cmp.Or(m.Seat, m.SessionID))
		waiting[m.SessionID] = onPerson(sv, m).status == statusWaiting
	}
	for _, l := range live {
		delete(waiting, l.member.SessionID)
	}
	for n := len(rows) - 1; n >= 0; n-- {
		m := msgs[rows[n].i]
		if said(m) && rows[n].ends && waiting[m.Author] {
			rows[n].waits = true
			delete(waiting, m.Author)
		}
	}
}

func bubbleTurns(msgs []api.ChannelMessage, now time.Time) []bubbleTurn {
	worked := workedOn(msgs)
	folded := map[int64]bool{}
	for _, w := range worked {
		folded[w.ID] = true
	}
	var rows []bubbleTurn
	var prev api.ChannelMessage
	var dated time.Time
	for i, m := range msgs {
		if folded[m.ID] {
			continue
		}
		r := bubbleTurn{i: i, ends: true, worked: worked[m.ID]}
		at := time.Unix(m.At, 0).In(now.Location())
		if len(rows) == 0 || at.Sub(time.Unix(prev.At, 0)) >= channelPause {
			r.stamp = bubbleStamp(at, dated, now)
			dated = at
		}
		// The line under a handoff ends its sender's group.
		if len(rows) > 0 && r.stamp == "" && said(m) && prev.Kind == api.MessagePost && prev.Author == m.Author {
			r.joined, rows[len(rows)-1].ends = true, false
		}
		rows, prev = append(rows, r), m
	}
	return rows
}

// bubbleStamp is a time line's words: the time, after its day on the first line
// and on the first of another day.
func bubbleStamp(at, last, now time.Time) string {
	if !last.IsZero() && sameDay(last, at) {
		return at.Format(chatClock)
	}
	return i18n.T("bots.channels.dayTime", i18n.Args{"day": dayLabel(at, now), "time": at.Format(chatClock)})
}

// threadItems is the thread as rows: each message or event, each member at
// work, and a line for each member whose seat waits on the person.
func (u *window) threadItems(gtx C, th *ui.Theme, c api.Channel, p *chatPane, msgs []api.ChannelMessage) []layout.Widget {
	items := []layout.Widget{func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.Space(2)))} }}
	rows := bubbleTurns(msgs, gtx.Now)
	live := liveMembers(c, u.model.sessionViewOf, func(id string) []sessionView { return u.model.childrenOf(id, gtx.Now) }, gtx.Now)
	joins := false
	if len(rows) > 0 && len(live) > 0 {
		last := msgs[rows[len(rows)-1].i]
		if joins = last.Kind == api.MessagePost && last.Author == live[0].member.SessionID; joins {
			rows[len(rows)-1].ends = false
		}
	}
	u.markRow(c.ID, msgs, rows)
	u.lightWaiting(c, msgs, rows, live)
	ids := make([]int64, 1, len(rows)+1)
	for n, r := range rows {
		gap := bubbleGap(msgs, rows, n)
		ids = append(ids, msgs[r.i].ID)
		items = append(items, func(gtx C) D {
			return layout.Inset{Top: gap}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						if r.news {
							return newsLine(gtx, th, cmp.Or(r.stamp, time.Unix(msgs[r.i].At, 0).In(gtx.Now.Location()).Format(chatClock)))
						}
						return timeLine(gtx, th, r.stamp)
					}),
					layout.Rigid(func(gtx C) D { return u.channelLine(gtx, th, c, p, msgs[:r.i+1], len(msgs), r) }),
				)
			})
		})
	}
	for i, l := range live {
		top := liveLineGap
		switch {
		case i == 0 && joins:
			top = bubbleRunGap
		case i == 0:
			top = bubbleGroupGap
		}
		items = append(items, func(gtx C) D {
			return layout.Inset{Top: top}.Layout(gtx, func(gtx C) D { return u.liveBlock(gtx, th, l) })
		})
	}
	items = append(items, u.waitItems(th, c)...)
	view := u.channels.views[c.ID]
	if view == nil {
		view = &threadRows{heights: map[int]int{}}
		u.channels.views[c.ID] = view
	}
	var oldest int64
	if len(msgs) > 0 {
		oldest = msgs[0].ID
	}
	view.hold(gtx, &p.list, items, ids, oldest, func(gtx C, w layout.Widget) D { return chatColumn(gtx, u.chatWidth, 0, 0, 0, w) })
	// after hold: a quote's jump wins over the place held
	u.goToQuoted(c, p, msgs, rows)
	return items
}

// bubbleGap is the room over row n.
func bubbleGap(msgs []api.ChannelMessage, rows []bubbleTurn, n int) unit.Dp {
	r := rows[n]
	switch {
	case r.news:
		return newsGap
	case n == 0 && r.stamp != "", r.joined:
		return bubbleRunGap
	case n == 0 || r.stamp != "":
		return bubbleGroupGap
	}
	switch here, over := said(msgs[r.i]), said(msgs[rows[n-1].i]); {
	case !here && !over:
		return 0
	case !here || !over:
		// an event is padded by bubbleRunGap as it is drawn
		return bubbleGroupGap - bubbleRunGap
	}
	return bubbleGroupGap
}

// timeLine is the centred line that dates what follows it.
func timeLine(gtx C, th *ui.Theme, stamp string) D {
	if stamp == "" {
		return D{}
	}
	return layout.Inset{Bottom: bubbleGroupGap}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Spacing: layout.SpaceSides}.Layout(gtx, layout.Rigid(th.Text(ui.TextXS, stamp).In(th.Dim()).Layout))
	})
}

// channelLine is row r, the last of msgs: the person's or a member's balloon,
// a handoff's with the line saying who took it, anything else a thread event.
// n is how long the whole thread is.
func (u *window) channelLine(gtx C, th *ui.Theme, c api.Channel, p *chatPane, msgs []api.ChannelMessage, n int, r bubbleTurn) D {
	m := msgs[len(msgs)-1]
	switch m.Kind {
	case api.MessagePaused:
		return u.threadEvent(gtx, th, strconv.FormatInt(m.ID, 10), "", iconGlyph(icPaused, th.MutedForeground), th.MutedForeground, i18n.T("bots.channels.paused"), "")
	case api.MessageWorked:
		sv := u.model.authorView(m.Author)
		mark := func(gtx C) D { return workedFace(gtx, th, sv) }
		text := i18n.T("bots.channels.worked", i18n.Args{"name": m.AuthorLabel, "duration": formatAge(time.Duration(m.Seconds) * time.Second)})
		line := func(gtx C) D {
			return u.threadEvent(gtx, th, strconv.FormatInt(m.ID, 10), seatOf(c, m.Author), mark, th.MutedForeground, text, "")
		}
		if len(m.Changes) == 0 {
			return line(gtx)
		}
		// a turn that ended with no message: its files hang under its line
		return layout.Inset{Bottom: bubbleRunGap}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(line),
				layout.Rigid(func(gtx C) D { return u.channelChanges(gtx, th, c, p, &m) }),
			)
		})
	case api.MessageJoined:
		return u.memberEvent(gtx, th, m, i18n.T("bots.channels.joined", i18n.Args{"name": m.AuthorLabel}))
	case api.MessageLeft:
		return u.memberEvent(gtx, th, m, i18n.T("bots.channels.left", i18n.Args{"name": m.AuthorLabel}))
	}
	upTo := func() string { return channelMarkdown(msgs) }
	if m.Author == "" {
		return u.personMessage(gtx, th, p, m, upTo)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.memberMessage(gtx, th, c, p, msgs, r, upTo, n) }),
		layout.Rigid(func(gtx C) D { return u.channelChanges(gtx, th, c, p, r.worked) }),
		layout.Rigid(func(gtx C) D {
			if m.Kind != api.MessageHandoff {
				return D{}
			}
			return u.handedLine(gtx, th, c, m)
		}),
	)
}

// bubbleBalloon is w in the person's balloon, hugging it.
func bubbleBalloon(gtx C, th *ui.Theme, w layout.Widget) D {
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, th.Accent, ui.RadiusXL) },
		func(gtx C) D {
			return layout.Inset{Top: bubblePadY, Bottom: bubblePadY, Left: bubblePadX, Right: bubblePadX}.Layout(gtx, w)
		})
}

// memberColumn lays out a member's balloon holding w at the column's left,
// room short of its right, under name when it opens a group and beside face
// when it ends one, and returns where the balloon stands. The face takes no
// height, so a row stays as tall when the group's face leaves it for the next.
func memberColumn(gtx C, th *ui.Theme, name string, room int, face, w layout.Widget) image.Rectangle {
	left, top := gtx.Dp(bubbleColumn), 0
	if name != "" {
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(max(gtx.Constraints.Max.X-left, 0), gtx.Constraints.Max.Y)}
		off := op.Offset(image.Pt(left+gtx.Dp(bubblePadX), 0)).Push(gtx.Ops)
		top = th.Text(ui.TextXS, name).Weight(font.Medium).Muted().Truncated().Layout(g).Size.Y + gtx.Dp(bubbleRunGap)
		off.Pop()
	}
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(max(gtx.Constraints.Max.X-left-room, 0), gtx.Constraints.Max.Y)}
	off := op.Offset(image.Pt(left, top)).Push(gtx.Ops)
	d := bubbleBalloon(g, th, w)
	off.Pop()
	box := image.Rectangle{Min: image.Pt(left, top), Max: image.Pt(left+d.Size.X, top+d.Size.Y)}
	if face != nil {
		defer op.Offset(image.Pt(0, box.Max.Y-gtx.Dp(bubbleFace))).Push(gtx.Ops).Pop()
		face(gtx)
	}
	return box
}

// memberMessage is a member's balloon: its text as an answer's Markdown and
// the files it attached.
func (u *window) memberMessage(gtx C, th *ui.Theme, c api.Channel, p *chatPane, msgs []api.ChannelMessage, r bubbleTurn, upTo func() string, n int) D {
	m := msgs[len(msgs)-1]
	key := channelKey(m)
	sv := u.model.authorView(m.Author)
	// An avatar holds still: a thread of moving characters reads as noise.
	still := sv
	still.status, still.paused, still.quietAt, still.idled = "", false, time.Time{}, false
	if r.waits {
		still.status = statusWaiting
	}
	cp := p.copyOf(key)
	details := u.detailsOf(c, sv.role, m, r.worked)
	return u.messageMenu(gtx, th, p, cp, upTo, key, m.Text, details.menu, func(gtx C) D {
		return cp.hover(gtx, func(gtx C, over bool) D {
			var face layout.Widget
			if r.ends {
				face = func(gtx C) D { return memberFace(gtx, th, sv.look, still, gtx.Now, bubbleFace) }
			}
			name := m.AuthorLabel
			if r.joined {
				name = ""
			}
			box := memberColumn(gtx, th, name, details.room(gtx, th), face, func(gtx C) D {
				p.source = pictureSource{files: m.Files}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return u.quote(gtx, th.On(th.Accent), c, msgs, m) }),
					layout.Rigid(func(gtx C) D {
						if m.Text == "" {
							return D{}
						}
						return u.channelAnswer(gtx, th, c, p, sv, key, m.Text, n)
					}),
					layout.Rigid(func(gtx C) D { return u.memberCards(gtx, th.On(th.Accent), p, key, m.Text, m.Files) }),
				)
			})
			details.layout(gtx, th, cp, m.Text, box, gtx.Constraints.Max.X-box.Max.X, over,
				func(int) int { return box.Max.X + gtx.Dp(bubbleRunGap) })
			return D{Size: image.Pt(gtx.Constraints.Max.X, box.Max.Y)}
		})
	})
}

// detailsOf is what member message m says when asked, worked the turn it
// ends.
func (u *window) detailsOf(c api.Channel, role string, m api.ChannelMessage, worked *api.ChannelMessage) messageDetails {
	details := messageDetails{role: role, at: m.At}
	if worked == nil {
		return details
	}
	seat, alive := u.model.sessionViewOf(seatOf(c, worked.Author))
	details.worked = i18n.T("bots.channels.workedShort", i18n.Args{"duration": formatAge(time.Duration(worked.Seconds) * time.Second)})
	details.open = clickable(u.channels.opens, "worked:"+strconv.FormatInt(worked.ID, 10))
	if alive {
		details.seat = func() { u.openSession(seat.projectID, seat.ID) }
	}
	return details
}

// memberCards is the cards a member's message attached, under its text.
func (u *window) memberCards(gtx C, th *ui.Theme, p *chatPane, item, text string, paths []string) D {
	if len(paths) == 0 {
		return D{}
	}
	top := bubbleRunGap
	if text == "" {
		top = 0
	}
	return layout.Inset{Top: top}.Layout(gtx, func(gtx C) D { return u.cardRows(gtx, th, p, item, paths, ui.JustifyStart) })
}

// personMessage is the person's message: its cards over its balloon, both at
// the column's right.
func (u *window) personMessage(gtx C, th *ui.Theme, p *chatPane, m api.ChannelMessage, upTo func() string) D {
	key := channelKey(m)
	cp := p.copyOf(key)
	details := messageDetails{at: m.At}
	return u.messageMenu(gtx, th, p, cp, upTo, "user:"+key, m.Text, details.menu, func(gtx C) D {
		return cp.hover(gtx, func(gtx C, over bool) D {
			p.source = pictureSource{md: "user:" + key, files: m.Files, filesFirst: true}
			width := gtx.Constraints.Max.X
			top := u.sentCards(gtx, th, p, key, m.Files).Size.Y
			box := image.Rect(width, top, width, top)
			if m.Text != "" {
				g := gtx
				share := min(int(float32(width)*chatUserShare), width-details.room(gtx, th))
				g.Constraints = layout.Constraints{Max: image.Pt(max(share, 0), gtx.Constraints.Max.Y)}
				rec := op.Record(gtx.Ops)
				d := bubbleBalloon(g, th, func(gtx C) D { return u.userMarkdown(gtx, th.On(th.Accent), p, key, m.Text) })
				call := rec.Stop()
				box = image.Rect(width-d.Size.X, top, width, top+d.Size.Y)
				off := op.Offset(box.Min).Push(gtx.Ops)
				call.Add(gtx.Ops)
				off.Pop()
			}
			details.layout(gtx, th, cp, m.Text, box, box.Min.X, over,
				func(width int) int { return box.Min.X - gtx.Dp(bubbleRunGap) - width })
			return D{Size: image.Pt(width, box.Max.Y)}
		})
	})
}

// messageDetails is what a balloon says only when asked: its author's role,
// its time, and how long the turn it ends worked, with the way into the seat
// that did while it is open.
type messageDetails struct {
	role   string
	at     int64
	worked string
	open   *ui.Clickable
	seat   func()
}

func (d messageDetails) stamp() string { return time.Unix(d.at, 0).Format(chatClock) }

// line is the role and time as one string.
func (d messageDetails) line() string {
	if d.role == "" {
		return d.stamp()
	}
	return d.role + " · " + d.stamp()
}

// menu is the details as rows of the message's menu, which holds what the
// strip beside the balloon has no room for.
func (d messageDetails) menu() []ui.MenuEntry {
	entries := []ui.MenuEntry{{Kind: ui.MenuSeparator}, {Kind: ui.MenuLabel, Label: d.line()}}
	if d.worked != "" {
		entries = append(entries, ui.MenuEntry{Label: d.worked, Disabled: d.seat == nil, OnClick: d.seat})
	}
	return entries
}

// The strip of a balloon's details: its padding and the space between its
// items. The copy button's hit reaches 4 past its glyph each side, which makes
// up the rest of the 8 around it.
var (
	detailPad     = ui.Space(2)
	detailGap     = ui.Space(2)
	detailCopyPad = ui.Space(1)
)

// labelWidth is how wide s stands in the strip.
func labelWidth(gtx C, th *ui.Theme, s string) int {
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(math.MaxInt16, gtx.Constraints.Max.Y)}
	probe := op.Record(gtx.Ops)
	defer probe.Stop()
	return th.Text(ui.TextXS, s).Layout(g).Size.X
}

// least is the width of the strip with the time and the copy button alone.
func (d messageDetails) least(gtx C, th *ui.Theme) int {
	return gtx.Dp(detailPad) + labelWidth(gtx, th, d.stamp()) + gtx.Dp(detailCopyPad) + gtx.Dp(chatCopyHit) + gtx.Dp(detailCopyPad)
}

// room is what the balloon leaves free beside it: the drawing's 80, or what
// the time and the copy button take where a larger text needs more.
func (d messageDetails) room(gtx C, th *ui.Theme) int {
	return max(gtx.Dp(bubbleRoom), gtx.Dp(bubbleRunGap)+d.least(gtx, th))
}

// fit is which of the worked turn and then the role stand whole in free.
func (d messageDetails) fit(gtx C, th *ui.Theme, free int) (worked, role bool) {
	width := d.least(gtx, th)
	if d.worked != "" {
		width += labelWidth(gtx, th, d.worked) + gtx.Dp(detailGap)
		if d.seat != nil {
			width += gtx.Dp(ui.Space(0.5)) + gtx.Dp(ui.Space(3))
		}
		if width > free {
			return false, false
		}
		worked = true
	}
	return worked, d.role != "" && width+labelWidth(gtx, th, d.role)+gtx.Dp(detailGap) <= free
}

// layout floats the strip beside balloon box, in the free width on that side,
// never over the text, so showing it moves nothing: the time and the copy
// button, the worked turn and the role where they fit. at places a strip of a
// width on the free side. It is seen under the pointer or with the keyboard on
// one of its buttons, which stay laid out unseen so Tab reaches them.
func (d messageDetails) layout(gtx C, th *ui.Theme, cp *chatCopy, text string, box image.Rectangle, free int, over bool, at func(width int) int) {
	gap := gtx.Dp(bubbleRunGap)
	worked, role := d.fit(gtx, th, free-gap)
	if worked && d.seat != nil && d.open.Clicked(gtx) {
		d.seat()
	}
	seen := over || cp.click.Focused(gtx) || worked && d.seat != nil && d.open.Focused(gtx)
	rec := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: gtx.Constraints.Max}
	pad := layout.Inset{Top: ui.Space(1), Bottom: ui.Space(1), Left: detailPad, Right: detailCopyPad}
	size := pad.Layout(g, func(gtx C) D { return d.items(gtx, th, cp, text, seen, worked, role) }).Size
	call := rec.Stop()
	y := box.Min.Y + (min(box.Dy(), gtx.Dp(bubbleFace))-size.Y)/2
	defer op.Offset(image.Pt(at(size.X), y)).Push(gtx.Ops).Pop()
	if !seen {
		defer paint.PushOpacity(gtx.Ops, 0).Pop()
	} else {
		g.Constraints = layout.Exact(size)
		ui.Fill(g, th.Popover, ui.RadiusLG)
		ui.InsetBorder(g, size, gtx.Dp(ui.RadiusLG), th.FloatEdge())
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

// items is the strip's row. Unseen, it lays out its buttons alone.
func (d messageDetails) items(gtx C, th *ui.Theme, cp *chatCopy, text string, seen, worked, role bool) D {
	var row []layout.FlexChild
	gap := layout.Rigid(layout.Spacer{Width: detailGap}.Layout)
	if seen {
		if role {
			row = append(row, layout.Rigid(th.Text(ui.TextXS, d.role).Muted().Layout), gap)
		}
		row = append(row, layout.Rigid(th.Text(ui.TextXS, d.stamp()).In(th.Dim()).Layout))
	}
	if worked {
		row = append(row, gap, layout.Rigid(func(gtx C) D { return headLink(gtx, th, d.open, d.worked, d.seat != nil, icChannelChevr) }))
	}
	row = append(row, layout.Rigid(layout.Spacer{Width: detailCopyPad}.Layout),
		layout.Rigid(func(gtx C) D { return cp.button(gtx, th, text) }))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
}

// handedLine says who took the task in the balloon over it: the member's face,
// its name and when. Nothing for a bot with no name left to say.
func (u *window) handedLine(gtx C, th *ui.Theme, c api.Channel, m api.ChannelMessage) D {
	sv := u.model.authorView(m.To)
	name := sv.Label
	if bot, ok := u.model.bots.of(m.To); ok && name == "" {
		name = bot.Label
	}
	for _, member := range c.Members {
		if member.SessionID == m.To {
			name = member.Label
		}
	}
	if name == "" {
		return D{}
	}
	// The sentence is cut where the name goes, so the face stands before it in
	// every language's word order.
	before, after, _ := strings.Cut(i18n.T("bots.channels.handedTo", i18n.Args{"name": "\x00"}), "\x00")
	row := []layout.FlexChild{}
	words := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			row = append(row, layout.Rigid(th.Text(ui.TextXS, s).In(th.Dim()).Layout), ui.Gap(1.5))
		}
	}
	words(before)
	row = append(row,
		layout.Rigid(func(gtx C) D { return stillFace(gtx, th, sv, mentionFaceSize) }),
		ui.Gap(1.5),
		layout.Rigid(th.Text(ui.TextXS, name).Weight(font.Medium).Layout),
		ui.Gap(1.5),
	)
	words(after)
	row = append(row, layout.Rigid(th.Text(ui.TextXS, time.Unix(m.At, 0).Format(chatClock)).In(th.Dim()).Layout))
	return layout.Inset{Top: bubbleGroupGap}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceSides}.Layout(gtx, row...)
	})
}

// stillFace is a member's look standing still in a box side wide, or its
// provider's mark for one that is no bot.
func stillFace(gtx C, th *ui.Theme, sv sessionView, side unit.Dp) D {
	if sv.look != "" {
		return drawLook(gtx, sv.look, botPose{name: poseIdle, still: true}, side)
	}
	gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(side), gtx.Dp(side)))
	return layout.Center.Layout(gtx, func(gtx C) D { return providerGlyph(gtx, th, sessionKind(&sv), ui.Space(3.5), markPixel) })
}
