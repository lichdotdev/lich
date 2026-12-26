package main

import (
	"image"
	"slices"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var icNewAbove = icons.Lucide("arrow-up")

// The line's room, from the approved drawing.
var (
	newsGap      = ui.Space(5)
	newsLabelGap = ui.Space(3)
)

// channelNews is what is new in the channel on screen, kept while it stays
// there: the messages past after came since the person's last visit.
type channelNews struct {
	id    string
	after int64
	// line is whether the thread draws it, opening that the list has yet to be
	// taken to it, away that something new came while the window was behind
	// another.
	line, opening, away bool
	// at is the line's item in the thread as last drawn, 0 for none.
	at   int
	pill ui.Clickable
}

// followNews takes channel c's frame, msgs its thread. A channel coming on
// screen keeps where the person had read; what comes while the window is behind
// another one takes the line there once the earlier new ones were seen.
func (s *channelsScreen) followNews(c api.Channel, msgs []api.ChannelMessage, focused bool) {
	n := &s.news
	if n.id != c.ID {
		*n = channelNews{id: c.ID, after: c.PersonRead, line: c.Unread > 0, opening: c.Unread > 0}
	}
	if focused || c.Unread == 0 {
		return
	}
	// a mark sent may not be in c yet
	read := max(c.PersonRead, s.marked[c.ID])
	if !slices.ContainsFunc(msgs, func(m api.ChannelMessage) bool { return isNews(m, read) }) {
		return
	}
	// away is still set while the line was not reached
	if !n.line || !n.away && read > n.after {
		n.line, n.after = true, read
	}
	n.away = true
}

// leaveNews forgets the line once the stage no longer holds its channel.
func (u *window) leaveNews() {
	id := u.channels.news.id
	if id == "" {
		return
	}
	// the image viewer is a full screen too, and it opens from the thread
	if u.fullScreen() && !u.viewer.open || !u.model.channelsShown() || u.model.channelShown() != id {
		u.channels.news = channelNews{}
	}
}

// markShown marks channel c read up to the last message of msgs, the thread
// the window shows. A window behind another one shows nothing.
func (u *window) markShown(c api.Channel, msgs []api.ChannelMessage) {
	s := &u.channels
	if c.Unread == 0 || len(msgs) == 0 || !u.model.windowFocused() {
		return
	}
	upTo := msgs[len(msgs)-1].ID
	if upTo <= s.marked[c.ID] {
		return
	}
	s.marked[c.ID] = upTo
	client := u.client.For(c.ID)
	go func() { u.logErr("mark a channel read", client.MarkChannelRead(u.ctx, c.ID, upTo)) }()
}

// isNews is whether m is new to a person who read up to after, as the
// channel's unread count has it.
func isNews(m api.ChannelMessage, after int64) bool {
	return m.ID > after && m.Author != "" && said(m)
}

// reaches is whether msgs, channel id's thread, goes back far enough to say
// which message is the first past after.
func (s *channelsStore) reaches(id string, msgs []api.ChannelMessage, after int64) bool {
	switch {
	case len(msgs) == 0:
		return false
	case msgs[0].ID <= after, len(msgs) < api.ChannelPage:
		return true
	case !s.olderState(id).first:
		return false
	}
	// a page can land after the frame took msgs: the next one holds it
	t, _ := s.thread(id)
	return t[0].ID == msgs[0].ID
}

// seekingNews reads channel id back until its line is loaded, and is whether
// the thread has nothing to show yet.
func (u *window) seekingNews(id string, msgs []api.ChannelMessage) bool {
	n := &u.channels.news
	if !n.opening || len(msgs) == 0 || u.model.channels.reaches(id, msgs, n.after) {
		return false
	}
	if u.model.channels.olderState(id).failed {
		n.opening = false
		return false
	}
	u.readOlder(id, msgs[0].ID)
	return true
}

// markRow puts the line over the first row that is new: that row opens a
// group and is dated by the line.
func (u *window) markRow(id string, msgs []api.ChannelMessage, rows []bubbleTurn) {
	n := &u.channels.news
	n.at = 0
	if !n.line || !u.model.channels.reaches(id, msgs, n.after) {
		return
	}
	i := slices.IndexFunc(rows, func(r bubbleTurn) bool { return isNews(msgs[r.i], n.after) })
	if i < 0 {
		return
	}
	rows[i].news, rows[i].joined = true, false
	if i > 0 {
		rows[i-1].ends = true
	}
	// the thread's first item is the room over its rows
	n.at = i + 1
}

// toNews takes the list to the line with the row over it in sight, as much of
// it as a third of the list holds. What fits under the line leaves the list at
// its end.
func (u *window) toNews(gtx C, p *chatPane, items []layout.Widget) {
	at := u.channels.news.at
	probe := op.Record(gtx.Ops)
	g := gtx.Disabled()
	g.Constraints = layout.Constraints{Min: image.Pt(gtx.Constraints.Max.X, 0), Max: image.Pt(gtx.Constraints.Max.X, unboundedHeight)}
	over := chatColumn(g, u.chatWidth, 0, 0, 0, items[at-1]).Size.Y
	probe.Stop()
	p.list.Position = layout.Position{BeforeEnd: true, First: at, Offset: -min(over, gtx.Constraints.Max.Y/3)}
}

// openAtNews takes a channel just opened to its line, once it is loaded.
func (u *window) openAtNews(gtx C, p *chatPane, items []layout.Widget, msgs []api.ChannelMessage) {
	n := &u.channels.news
	if !n.opening || len(msgs) == 0 {
		return
	}
	n.opening = false
	if n.at > 0 {
		u.toNews(gtx, p, items)
	}
}

// newsLine is the line where the person stopped reading, stamp the time of
// what follows it.
func newsLine(gtx C, th *ui.Theme, stamp string) D {
	rule := func(gtx C) D {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(1))
		paint.FillShape(gtx.Ops, th.Strong(), clip.Rect{Max: size}.Op())
		return D{Size: size}
	}
	return layout.Inset{Bottom: bubbleGroupGap}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, rule),
			layout.Rigid(layout.Spacer{Width: newsLabelGap}.Layout),
			layout.Rigid(th.Text(ui.TextXS, i18n.T("bots.channels.newSince")).Weight(font.Medium).Layout),
			ui.Gap(1.5),
			layout.Rigid(th.Text(ui.TextXS, stamp).In(th.Dim()).Layout),
			layout.Rigid(layout.Spacer{Width: newsLabelGap}.Layout),
			layout.Flexed(1, rule),
		)
	})
}

// newsPill draws, at the top of the list, how many came while the window was
// behind another one, while their line is above what is on screen.
func (u *window) newsPill(gtx C, th *ui.Theme, p *chatPane, items []layout.Widget, msgs []api.ChannelMessage) {
	n := &u.channels.news
	if n.pill.Clicked(gtx) && n.at > 0 {
		n.away = false
		u.toNews(gtx, p, items)
		gtx.Execute(op.InvalidateCmd{})
	}
	if !n.away || n.at == 0 {
		return
	}
	pos := p.list.Position
	if pos.First < n.at || pos.First == n.at && pos.Offset <= gtx.Dp(newsGap) {
		if n.at < pos.First+pos.Count && u.model.windowFocused() {
			n.away = false
		}
		return
	}
	count := 0
	for _, m := range msgs {
		if isNews(m, n.after) {
			count++
		}
	}
	words := th.Text(ui.TextXS, i18n.T("bots.channels.newCount", i18n.Args{"count": count})).In(th.MutedForeground)
	floatPill(gtx, th, &n.pill, ui.Space(3), func(gtx C, hovered bool) D {
		fg := th.MutedForeground
		if hovered {
			fg = th.Foreground
		}
		return pillBox(gtx, th,
			layout.Rigid(func(gtx C) D { return icNewAbove.Layout(gtx, ui.Space(3.5), fg) }),
			ui.Gap(1.5),
			layout.Rigid(words.In(fg).Layout),
		)
	})
}

// floatPill draws a clickable pill centred over a list, y from its top.
func floatPill(gtx C, th *ui.Theme, click *ui.Clickable, y unit.Dp, pill func(C, bool) D) {
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	d := click.Layout(g, func(gtx C) D { return pill(gtx, click.Hovered()) })
	call := m.Stop()
	defer op.Offset(image.Pt((gtx.Constraints.Max.X-d.Size.X)/2, gtx.Dp(y))).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

// The skeleton of a thread read back to its line: each balloon's size, the
// last of a group beside its face.
var (
	newsBones = [][]image.Point{
		{{X: 340, Y: 36}, {X: 420, Y: 56}},
		{{X: 280, Y: 36}},
		{{X: 460, Y: 56}, {X: 300, Y: 36}},
	}
	newsBoneGap   = ui.Space(7)
	newsBonesFoot = ui.Space(6)
)

// newsSeek is the thread while its line is read: a skeleton, and Latest, which
// gives the search up.
func (u *window) newsSeek(gtx C, th *ui.Theme, p *chatPane, live bool) D {
	size := gtx.Constraints.Max
	if p.jump.Clicked(gtx) {
		u.channels.news.opening = false
		p.list.Position.BeforeEnd = false
		gtx.Execute(op.InvalidateCmd{})
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	g := gtx
	g.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	pill := p.jump.Layout(g, func(gtx C) D { return chatJumpPill(gtx, th, p.jump.Hovered(), live) })
	call := m.Stop()
	pillY := size.Y - pill.Size.Y - gtx.Dp(chatJumpGap)

	m = op.Record(gtx.Ops)
	bones := chatColumn(g, u.chatWidth, 0, 0, 0, func(gtx C) D { return newsSkeleton(gtx, th) })
	skeleton := m.Stop()
	// it stands at the foot, as the thread does, and runs out at the top
	off := op.Offset(image.Pt(0, pillY-gtx.Dp(newsBonesFoot)-bones.Size.Y)).Push(gtx.Ops)
	skeleton.Add(gtx.Ops)
	off.Pop()

	defer op.Offset(image.Pt((size.X-pill.Size.X)/2, pillY)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return D{Size: size}
}

func newsSkeleton(gtx C, th *ui.Theme) D {
	face, left := gtx.Dp(bubbleFace), gtx.Dp(bubbleColumn)
	y := 0
	bone := func(x int, size image.Point, radius unit.Dp) {
		defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
		g := gtx
		g.Constraints = layout.Constraints{Max: size}
		th.Skeleton(gtx.Metric.PxToDp(size.X), gtx.Metric.PxToDp(size.Y)).In(th.Accent).Rounded(radius).Layout(g)
	}
	for i, group := range newsBones {
		if i > 0 {
			y += gtx.Dp(newsBoneGap)
		}
		for j, b := range group {
			if j > 0 {
				y += gtx.Dp(bubbleRunGap)
			}
			size := image.Pt(min(gtx.Dp(unit.Dp(b.X)), gtx.Constraints.Max.X-left-gtx.Dp(bubbleRoom)), gtx.Dp(unit.Dp(b.Y)))
			bone(left, size, ui.RadiusXL)
			y += size.Y
			if j == len(group)-1 {
				y -= face
				bone(0, image.Pt(face, face), ui.RadiusLG)
				y += face
			}
		}
	}
	return D{Size: image.Pt(gtx.Constraints.Max.X, y)}
}
