package main

import (
	"cmp"
	"image"
	"slices"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icChannelWork = icons.Lucide("list-checks")
	icChannelOpen = icons.Lucide("arrow-up-right")
	icChannelStop = icons.Lucide("square")
	// A spinning ring reads as work and a clock as waiting on the person.
	icChecksRunning = icons.Lucide("circle-dot")
)

// The rail and the Work panel, from the mockup's "Channel" screens.
var (
	channelRailWidth  = ui.Space(12)
	channelRailButton = ui.Space(8)
	// channelRailFace is a face's look and its box, over the other controls'.
	channelRailFace    = ui.Space(9)
	channelRailGap     = ui.Space(1.5)
	channelRailDot     = ui.Space(1.5)
	channelRailDotRing = ui.Space(0.5)
	channelRailDotOut  = ui.Space(0.25)
	channelWorkWidth   = ui.Space(75)
	channelCardWidth   = ui.Space(70)
	channelCardFace    = ui.Space(8)
	channelGroupHeight = ui.Space(6)
)

// channelThreadMin is the narrowest a docked Work panel may leave the thread;
// under it the panel floats over the thread instead.
const channelThreadMin unit.Dp = 480

// channelRail is the rail beside a channel's thread and what it opens: the
// Work panel, a member's card and Add member.
type channelRail struct {
	channel   string
	work      ui.DropdownPanelState
	workClick ui.Clickable
	card      ui.DropdownPanelState
	cardOf    string
	talk      ui.Clickable
	stop      ui.Clickable
	faces     layout.List
	body      widget.List
	cardRows  widget.List
	// moreClick and allDelivered are Delivered's Show more.
	moreClick    ui.Clickable
	allDelivered bool
	tips         map[string]*ui.Tooltip
	// workFor, cardFor and addFor are the stage each open floating panel was
	// hung on, zero for one that has yet to be.
	workFor, cardFor, addFor image.Point
}

func (r *channelRail) tip(key string) *ui.Tooltip {
	if r.tips == nil {
		r.tips = map[string]*ui.Tooltip{}
	}
	t, ok := r.tips[key]
	if !ok {
		t = new(ui.Tooltip)
		r.tips[key] = t
	}
	return t
}

func (s *channelsScreen) shutRail() {
	s.rail.work.Close()
	s.shutPopovers()
}

// shutPopovers shuts the member's card and Add member, which leaves a docked
// Work panel where it is, so the thread keeps its width.
func (s *channelsScreen) shutPopovers() {
	s.rail.card.Close()
	s.addMember.Close()
}

// orderLine says where a member stands in the answer order.
func orderLine(first bool) string {
	if first {
		return i18n.T("bots.channels.answersFirst")
	}
	return i18n.T("bots.channels.dragOrder")
}

// workFloats is whether a Work panel docked in a stage of width would squeeze
// the thread under channelThreadMin.
func workFloats(gtx C, width int) bool {
	return width-gtx.Dp(channelRailWidth)-gtx.Dp(channelWorkWidth)-2*gtx.Dp(gutter) < gtx.Dp(channelThreadMin)
}

// channelStage is the stage row while a channel is on it: the thread's island,
// the Work panel while it is docked, and the rail.
func (u *window) channelStage(gtx C, v stageView) error {
	size := gtx.Constraints.Max
	c, shown := u.model.channels.byID(u.model.channelShown())
	r := &u.channels.rail
	u.railActs(gtx, c)
	railX := size.X - gtx.Dp(channelRailWidth)
	end := railX - gtx.Dp(gutter)
	docked := r.work.Opened() && !workFloats(gtx, size.X)
	if docked {
		end -= gtx.Dp(channelWorkWidth) + gtx.Dp(gutter)
	}
	island := gtx
	island.Constraints = layout.Exact(image.Pt(max(end, 0), size.Y))
	if err := u.island(island, v, 0, 0); err != nil {
		return err
	}
	if !shown {
		return nil
	}
	u.railAndPanels(gtx, c)
	return nil
}

// railAndPanels draws the rail at the stage's right and whatever it opened.
func (u *window) railAndPanels(gtx C, c api.Channel) {
	r := &u.channels.rail
	size := gtx.Constraints.Max
	railX := size.X - gtx.Dp(channelRailWidth)
	var facesTop, facesHeight int
	u.sideIsland(gtx, railX, channelRailWidth, func(gtx C, th *ui.Theme) { facesTop, facesHeight = u.channelRailBody(gtx, th, c) })
	if r.work.Opened() {
		if workFloats(gtx, size.X) {
			u.floatingWork(gtx, c, image.Pt(railX-gtx.Dp(gutter)-gtx.Dp(ui.Space(2)), gtx.Dp(channelRailGap)))
		} else {
			u.sideIsland(gtx, railX-gtx.Dp(gutter)-gtx.Dp(channelWorkWidth), channelWorkWidth, func(gtx C, th *ui.Theme) { u.channelWorkBody(gtx, th, c) })
		}
	}
	// The floating panels end clear of the rail.
	right := railX - gtx.Dp(gutter) - gtx.Dp(ui.Space(2))
	u.memberCardPanel(gtx, c, right, facesTop)
	u.addMemberPanel(gtx, c, image.Pt(right, facesTop+facesHeight+gtx.Dp(channelRailGap)))
}

// sideIsland draws body on an island of width at x of the stage.
func (u *window) sideIsland(gtx C, x int, width unit.Dp, body func(gtx C, th *ui.Theme)) {
	defer op.Offset(image.Pt(x, 0)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(width), gtx.Constraints.Max.Y))
	defer clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Max}, gtx.Dp(ui.RadiusIsland)).Push(gtx.Ops).Pop()
	ui.Fill(gtx, u.theme.Sidebar, 0)
	on := u.theme.On(u.theme.Sidebar)
	defer on.IslandEdge(gtx, gtx.Constraints.Max, u.theme.Sidebar)
	body(gtx, on)
}

// railActs reads the Work button and the faces, before anything they open is
// laid out.
func (u *window) railActs(gtx C, c api.Channel) {
	s := &u.channels
	r := &s.rail
	floats := workFloats(gtx, gtx.Constraints.Max.X)
	if r.channel != c.ID {
		r.channel, r.allDelivered = c.ID, false
		s.shutPopovers()
		// a floating Work panel would cover the channel come to
		if floats {
			r.work.Close()
		}
	}
	if r.workClick.Clicked(gtx) {
		open := r.work.Opened()
		s.shutRail()
		if !open {
			r.workFor = image.Point{}
			r.work.OpenAt(image.Point{})
		}
	}
	if s.addButton.Clicked(gtx) {
		s.syncPicks(c)
		s.shutPopovers()
		r.addFor, s.pickRows.Position = image.Point{}, layout.Position{}
		s.addMember.OpenAt(image.Point{})
	}
	dragged := u.dragFaces(gtx, c)
	for _, m := range c.Members {
		// A drag let go over its own face is no click.
		if clickable(s.members, m.SessionID).Clicked(gtx) && !dragged {
			s.shutPopovers()
			r.cardOf = m.SessionID
			r.cardFor, r.cardRows.Position = image.Point{}, layout.Position{}
			r.card.OpenAt(image.Point{})
		}
	}
	// One floating thing at a time: a Work panel that floats, as when the
	// window narrows, gives way.
	if (r.card.Opened() || s.addMember.Opened()) && floats {
		r.work.Close()
	}
}

// dragFaces reorders c as a dragged face is dropped, and reports whether a
// drag ended in this frame.
func (u *window) dragFaces(gtx C, c api.Channel) bool {
	s := &u.channels
	before := s.order.Dragging()
	d, dropped := s.order.Update(gtx)
	if dropped && d.ID != d.Over {
		u.reorderMembers(c, arrayMove(memberIDs(s.shownOrder(c)), d.ID, d.Over))
	}
	return dropped || before != "" && s.order.Dragging() == ""
}

// hang draws an open panel with its right edge at at.X and its top at at.Y of
// the stage. It is placed as it opens and stays put while it is open, so a
// tick that moves the rail's plus neither takes the keyboard from the search
// nor slides the rows under the pointer. A stage of another size places it
// again.
func (u *window) hang(gtx C, state *ui.DropdownPanelState, placed *image.Point, at image.Point, width unit.Dp, content func(gtx C, th *ui.Theme) D) {
	if !state.Opened() {
		return
	}
	if stage := gtx.Constraints.Max; *placed != stage {
		*placed = stage
		// a DropdownPanel hangs 4 under its anchor
		state.OpenAt(at.Add(u.islandAt).Sub(image.Pt(0, gtx.Dp(ui.Space(1)))))
	}
	panel := u.theme.DropdownPanel(&u.root, state, width, content)
	panel.AlignEnd = true
	defer op.Offset(u.islandAt.Mul(-1)).Push(gtx.Ops).Pop()
	panel.Layout(gtx, func(C) D { return D{} })
}

func (u *window) floatingWork(gtx C, c api.Channel, at image.Point) {
	r := &u.channels.rail
	u.hang(gtx, &r.work, &r.workFor, at, channelWorkWidth, func(gtx C, th *ui.Theme) D { return u.channelWorkBody(gtx, th, c) })
}

// channelRailBody is the rail: Work, the members' faces in the order they
// answer, and Add member. The faces scroll when they do not fit, so both ends
// stay in reach. It answers where the faces start and how tall they stand.
func (u *window) channelRailBody(gtx C, th *ui.Theme, c api.Channel) (top, height int) {
	s := &u.channels
	r := &s.rail
	members := s.shownOrder(c)
	ids := memberIDs(members)
	pad, button := gtx.Dp(ui.Space(2)), gtx.Dp(channelRailButton)
	at := func(y int, w layout.Widget) D {
		defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
		return w(gtx)
	}
	row := gtx
	row.Constraints = layout.Constraints{Min: image.Pt(gtx.Constraints.Max.X, 0), Max: gtx.Constraints.Max}
	gtx = row
	at(pad, func(gtx C) D {
		return u.railButton(gtx, th, &r.workClick, r.tip("work"), i18n.T("bots.channels.work"), r.work.Opened(), channelRailButton, iconWidget(icChannelWork, th))
	})
	top = pad + button + gtx.Dp(ui.Space(4))
	room := max(gtx.Constraints.Max.Y-top-pad-button-gtx.Dp(channelRailGap), 0)
	faces := at(top, func(gtx C) D {
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = 0, room
		return r.faces.Layout(gtx, 1, func(gtx C, _ int) D {
			return s.order.List(gtx, ui.SortList{Within: true, Gap: channelRailGap}, ids, func(gtx C, i int) D {
				return s.order.Item(gtx, ids[i], func(gtx C) D { return u.railFaceOf(gtx, th, members[i]) }, nil)
			})
		})
	})
	height = faces.Size.Y
	at(top+height+gtx.Dp(channelRailGap), func(gtx C) D {
		return u.railButton(gtx, th, &s.addButton, r.tip("add"), i18n.T("bots.channels.addMember"), s.addMember.Opened(), channelRailButton, iconWidget(icPlus, th))
	})
	return top, height
}

func iconWidget(ic *icons.Icon, th *ui.Theme) func(gtx C, fg bool) D {
	return func(gtx C, on bool) D {
		fg := th.MutedForeground
		if on {
			fg = th.Foreground
		}
		return ic.Layout(gtx, ui.Space(3.5), fg)
	}
}

// railButton is a button of the channel's rail, box square, lit while what it
// opens is open, its hint on its left. The row is as wide as the island, so
// the hint stands off the island.
func (u *window) railButton(gtx C, th *ui.Theme, click *ui.Clickable, tip *ui.Tooltip, hint string, on bool, box unit.Dp, face func(gtx C, on bool) D) D {
	t := th.Tooltip(&u.root, tip, hint)
	t.Side = ui.SideLeft
	return t.Layout(gtx, func(gtx C) D {
		width := gtx.Constraints.Max.X
		side := gtx.Dp(box)
		defer op.Offset(image.Pt((width-side)/2, 0)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(image.Pt(side, side))
		th.NavRow(gtx, click, on, box, 0, func(gtx C, _ *ui.Theme) D {
			gtx.Constraints = layout.Exact(image.Pt(side, side))
			return layout.Center.Layout(gtx, func(gtx C) D { return face(gtx, on || click.Hovered()) })
		})
		return D{Size: image.Pt(width, side)}
	})
}

// railFaceOf is a member's face on the rail, playing its seat's state, with a
// dot while it waits on the person. While it is dragged it lifts off.
func (u *window) railFaceOf(gtx C, th *ui.Theme, m api.ChannelMember) D {
	s := &u.channels
	member, sv := u.memberSessions(m)
	hint := m.Label
	if member.role != "" {
		hint += " · " + member.role
	}
	on := s.rail.card.Opened() && s.rail.cardOf == m.SessionID
	face := func(th *ui.Theme) D {
		return u.railButton(gtx, th, clickable(s.members, m.SessionID), s.rail.tip(m.SessionID), hint, on, channelRailFace, func(gtx C, _ bool) D {
			d := memberFace(gtx, th, member.look, sv, gtx.Now, channelRailFace)
			if sv.status == statusWaiting {
				waitingDot(gtx, th, d.Size)
			}
			return d
		})
	}
	if s.order.Dragging() == m.SessionID {
		return liftedFace(gtx, th, face)
	}
	return face(th)
}

// waitingDot marks a face of size as waiting on the person, on a ring of its
// ground.
func waitingDot(gtx C, th *ui.Theme, size image.Point) {
	ring := gtx.Dp(channelRailDotRing)
	plate := gtx.Dp(channelRailDot) + 2*ring
	// the plate ends on the face box's bottom and a step past its right,
	// where a look's body ends
	corner := size.Sub(image.Pt(plate-gtx.Dp(channelRailDotOut), plate))
	defer op.Offset(corner).Push(gtx.Ops).Pop()
	ui.Dot(gtx, th.Surface, gtx.Metric.PxToDp(plate))
	defer op.Offset(image.Pt(ring, ring)).Push(gtx.Ops).Pop()
	ui.Dot(gtx, th.ToneWait, channelRailDot)
}

// liftedFace draws face off the rail, on the popover, while it is dragged.
func liftedFace(gtx C, th *ui.Theme, face func(th *ui.Theme) D) D {
	side, r := gtx.Dp(channelRailFace), gtx.Dp(ui.RadiusLG)
	size, left := image.Pt(side, side), image.Pt((gtx.Constraints.Max.X-side)/2, 0)
	off := op.Offset(left).Push(gtx.Ops)
	ui.ElevationMid.Paint(gtx, th, size, r)
	off.Pop()
	on := th.On(th.Popover)
	d := face(on)
	// over the face, whose row fills its box
	defer op.Offset(left).Push(gtx.Ops).Pop()
	ui.InsetBorder(gtx, size, r, on.Over(on.Border))
	return d
}

// memberSessions are m's own session, which holds its look and role, and the
// one it answers this channel from: its seat once it has one.
func (u *window) memberSessions(m api.ChannelMember) (member, answers sessionView) {
	member, _ = u.model.sessionViewOf(m.SessionID)
	answers, alive := u.model.sessionViewOf(cmp.Or(m.Seat, m.SessionID))
	if !alive {
		answers = member
	}
	return member, onPerson(answers, m)
}

func (u *window) addMemberPanel(gtx C, c api.Channel, at image.Point) {
	s := &u.channels
	p, ok := u.model.project()
	if !ok {
		return
	}
	s.syncPicks(c)
	candidates := u.model.bots.among(p.ID)
	u.hang(gtx, &s.addMember, &s.rail.addFor, at, addMemberWidth, func(gtx C, th *ui.Theme) D {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(addMemberHeight))
		return layout.UniformInset(ui.Space(1)).Layout(gtx, func(gtx C) D { return u.memberPicks(gtx, th, c, candidates) })
	})
}

// memberCardPanel hangs the open card beside its member's face.
func (u *window) memberCardPanel(gtx C, c api.Channel, right, facesTop int) {
	s := &u.channels
	r := &s.rail
	members := s.shownOrder(c)
	i := slices.IndexFunc(members, func(m api.ChannelMember) bool { return m.SessionID == r.cardOf })
	if i < 0 {
		r.card.Close()
		return
	}
	step := gtx.Dp(channelRailFace) + gtx.Dp(channelRailGap)
	top := facesTop + i*step - r.faces.Position.Offset - gtx.Dp(ui.Space(2))
	u.hang(gtx, &r.card, &r.cardFor, image.Pt(right, max(top, 0)), channelCardWidth, func(gtx C, th *ui.Theme) D {
		return u.memberCard(gtx, th, members[i], i == 0)
	})
}

// doing is what a member is at and for how long, "" for a session that
// reports no state.
func doing(sv sessionView, workers int) (string, time.Duration, bool) {
	switch {
	case spins(sv.status):
		return liveStep(sv, workers), sv.age, sv.aged
	case sv.status == statusWaiting:
		return i18n.T("bots.tab.waiting"), sv.age, sv.aged
	case sv.status == statusDone:
		return i18n.T("sidebar.sessionTooltip.done"), sv.idle, sv.idled
	case sv.idled:
		return i18n.T("sidebar.sessionTooltip.idle"), sv.idle, true
	}
	return "", 0, false
}

// memberCard is a member: who it is, what it does, the sessions it opened
// from this channel, its place in the order and the way to its conversation.
func (u *window) memberCard(gtx C, th *ui.Theme, m api.ChannelMember, first bool) D {
	r := &u.channels.rail
	member, sv := u.memberSessions(m)
	var kids []sessionView
	if m.Seat != "" {
		kids = u.model.childrenOf(m.Seat, gtx.Now)
	}
	if r.talk.Clicked(gtx) && sv.ID != "" {
		r.card.Close()
		u.openSession(sv.projectID, sv.ID)
	}
	// A turn waiting on a request still runs, so its Stop shows then too. Only
	// a chat's turn can be stopped from here.
	stoppable := m.Seat == sv.ID && sv.View == api.ViewChat && u.model.chat.isRunning(sv.ID)
	if r.stop.Clicked(gtx) && stoppable {
		r.card.Close()
		id := sv.ID
		go func() { u.chatFailed(u.client.For(id).ChatCancel(u.ctx, id)) }()
	}
	step, since, timed := doing(sv, running(kids))
	if timed {
		step += " · " + formatAge(since)
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(nextAgeChange(since))})
	}
	head := func(gtx C) D { return memberCardHead(gtx, th, m.Label, member, sv, step) }
	gtx.Constraints.Min.Y = 0
	return layout.UniformInset(ui.Space(1)).Layout(gtx, func(gtx C) D {
		// The foot is measured first: the sessions scroll in what it leaves.
		macro := op.Record(gtx.Ops)
		end := u.memberCardFoot(gtx, th, first, stoppable, running(kids))
		foot := macro.Stop()
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			ui.VGap(1),
			layout.Rigid(func(gtx C) D { return rowInsetOf(gtx, head) }),
			ui.VGap(2),
			layout.Rigid(func(gtx C) D { return u.memberUsage(gtx, th, m) }),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-end.Size.Y, 0)
				return u.memberCardSessions(gtx, th, m, kids)
			}),
			layout.Rigid(func(gtx C) D {
				foot.Add(gtx.Ops)
				return end
			}),
		)
	})
}

// running is how many of a member's sessions still work or wait, the ones it
// waits on.
func running(kids []sessionView) int {
	n := 0
	for _, k := range kids {
		if childRank(k) <= 1 {
			n++
		}
	}
	return n
}

func rowInsetOf(gtx C, w layout.Widget) D {
	return layout.Inset{Left: rowInset, Right: rowInset}.Layout(gtx, w)
}

// memberCardSessions is a Work row per session the member opened.
func (u *window) memberCardSessions(gtx C, th *ui.Theme, m api.ChannelMember, kids []sessionView) D {
	if len(kids) == 0 {
		return D{}
	}
	return layout.Inset{Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		rows := &u.channels.rail.cardRows
		rows.Axis = layout.Vertical
		list := th.ScrollArea(rows)
		// a row ends in its state, which a bar laid over it hides
		list.AnchorStrategy = material.Overlay
		if overflows(rows.Position, len(kids)) {
			list.AnchorStrategy = material.Occupy
		}
		return list.Layout(gtx, len(kids), func(gtx C, i int) D {
			return u.workRow(gtx, th, "card:", channelSession{member: m, sv: kids[i]})
		})
	})
}

// memberCardFoot is a card's place in the answer order, the way to the
// member's conversation and, while its turn can be stopped, Stop with the
// count of its sessions that keep running: always in reach.
func (u *window) memberCardFoot(gtx C, th *ui.Theme, first, stoppable bool, running int) D {
	order := th.Text(ui.TextXS, orderLine(first)).Muted()
	order.MaxLines = 0
	b := th.Button(&u.channels.rail.talk, i18n.T("bots.channels.openConversation"))
	b.Icon, b.Variant, b.Size = icChannelOpen, ui.VariantSecondary, ui.SizeSM
	stop := th.Button(&u.channels.rail.stop, i18n.T("chat.composer.stop"))
	stop.Icon, stop.Variant, stop.Size = icChannelStop, ui.VariantSecondary, ui.SizeSM
	hug := func(gtx C) D {
		gtx.Constraints.Min.X = 0
		row := []ui.WrapChild{ui.WrapItem(b.Layout)}
		if stoppable {
			row = append(row, ui.WrapItem(stop.Layout))
		}
		// a language with long words puts Stop on a line of its own
		return ui.Wrap{GapX: ui.Space(2), GapY: ui.Space(1)}.Layout(gtx, row...)
	}
	goOn := func(gtx C) D {
		if !stoppable || running == 0 {
			return D{}
		}
		line := th.Text(ui.TextXS, i18n.T("bots.channels.sessionsGoOn", i18n.Args{"count": running})).Muted()
		line.MaxLines = 0
		return layout.Inset{Top: ui.Space(2)}.Layout(gtx, func(gtx C) D { return rowInsetOf(gtx, line.Layout) })
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return rowInsetOf(gtx, order.Layout) }),
		ui.VGap(2),
		layout.Rigid(func(gtx C) D { return rowInsetOf(gtx, hug) }),
		layout.Rigid(goOn),
		ui.VGap(1),
	)
}

// memberCardHead is a card's look, name, role and what the member does.
func memberCardHead(gtx C, th *ui.Theme, label string, member, sv sessionView, step string) D {
	who := func(gtx C) D {
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(th.Text(ui.TextSM, label).Weight(font.SemiBold).Layout),
			ui.Gap(1.5),
			layout.Flexed(1, th.Text(ui.TextXS, member.role).In(th.Dim()).Truncated().Layout),
		)
	}
	lines := []layout.FlexChild{layout.Rigid(who)}
	if step != "" {
		lines = append(lines, ui.VGap(0.5), layout.Rigid(th.Text(ui.TextXS, step).Muted().Truncated().Layout))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return memberAvatar(gtx, th, member.look, sv, gtx.Now, channelCardFace) }),
		ui.Gap(2),
		layout.Flexed(1, func(gtx C) D { return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...) }),
	)
}
