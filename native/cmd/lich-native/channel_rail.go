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

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icChannelWork = icons.Lucide("list-checks")
	icChannelOpen = icons.Lucide("arrow-up-right")
	// A spinning ring reads as work and a clock as waiting on the person.
	icChecksRunning = icons.Lucide("circle-dot")
)

// The rail and the Work panel, from the mockup's "Channel" screens.
var (
	channelRailWidth   = ui.Space(12)
	channelRailButton  = ui.Space(8)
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
	faces     layout.List
	body      widget.List
	tips      map[string]*ui.Tooltip
	// workAt, cardAt and addAt are where each floating panel was last hung,
	// in window coordinates.
	workAt, cardAt, addAt image.Point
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
	if r.channel != c.ID {
		r.channel = c.ID
		u.channels.shutPopovers()
	}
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
	if r.workClick.Clicked(gtx) {
		open := r.work.Opened()
		s.shutRail()
		if !open {
			r.work.OpenAt(r.workAt)
		}
	}
	if s.addButton.Clicked(gtx) {
		s.syncPicks(c)
		s.shutPopovers()
		s.addMember.OpenAt(r.addAt)
	}
	for _, m := range c.Members {
		// A drag let go over its own face is no click.
		if clickable(s.members, m.SessionID).Clicked(gtx) && !s.order.Moved() {
			s.shutPopovers()
			r.cardOf = m.SessionID
			r.card.OpenAt(r.cardAt)
		}
	}
	// One floating thing at a time: a Work panel that floats, as when the
	// window narrows, gives way.
	if (r.card.Opened() || s.addMember.Opened()) && workFloats(gtx, gtx.Constraints.Max.X) {
		r.work.Close()
	}
}

// hang draws panel with its right edge at at.X and its top at at.Y of the
// stage.
func (u *window) hang(gtx C, state *ui.DropdownPanelState, last *image.Point, at image.Point, width unit.Dp, content func(gtx C, th *ui.Theme) D) {
	// a DropdownPanel hangs 4 under its anchor
	want := at.Add(u.islandAt).Sub(image.Pt(0, gtx.Dp(ui.Space(1))))
	if want != *last {
		*last = want
		if state.Opened() {
			state.OpenAt(want)
		}
	}
	if !state.Opened() {
		return
	}
	panel := u.theme.DropdownPanel(&u.root, state, width, content)
	panel.AlignEnd = true
	defer op.Offset(u.islandAt.Mul(-1)).Push(gtx.Ops).Pop()
	panel.Layout(gtx, func(C) D { return D{} })
}

func (u *window) floatingWork(gtx C, c api.Channel, at image.Point) {
	r := &u.channels.rail
	u.hang(gtx, &r.work, &r.workAt, at, channelWorkWidth, func(gtx C, th *ui.Theme) D { return u.channelWorkBody(gtx, th, c) })
}

// channelRailBody is the rail: Work, the members' faces in the order they
// answer, and Add member. The faces scroll when they do not fit, so both ends
// stay in reach. It answers where the faces start and how tall they stand.
func (u *window) channelRailBody(gtx C, th *ui.Theme, c api.Channel) (top, height int) {
	s := &u.channels
	r := &s.rail
	if d, ok := s.order.Update(gtx); ok && d.ID != d.Over {
		u.reorderMembers(c, arrayMove(memberIDs(s.shownOrder(c)), d.ID, d.Over))
	}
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
		return u.railButton(gtx, th, &r.workClick, r.tip("work"), i18n.T("bots.channels.work"), r.work.Opened(), iconWidget(icChannelWork, th))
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
		return u.railButton(gtx, th, &s.addButton, r.tip("add"), i18n.T("bots.channels.addMember"), s.addMember.Opened(), iconWidget(icPlus, th))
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

// railButton is a 32dp button of the channel's rail, lit while what it opens
// is open, its hint on its left. The row is as wide as the island, so the
// hint stands off the island.
func (u *window) railButton(gtx C, th *ui.Theme, click *ui.Clickable, tip *ui.Tooltip, hint string, on bool, face func(gtx C, on bool) D) D {
	t := th.Tooltip(&u.root, tip, hint)
	t.Side = ui.SideLeft
	return t.Layout(gtx, func(gtx C) D {
		width := gtx.Constraints.Max.X
		side := gtx.Dp(channelRailButton)
		defer op.Offset(image.Pt((width-side)/2, 0)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(image.Pt(side, side))
		th.NavRow(gtx, click, on, channelRailButton, 0, func(gtx C, _ *ui.Theme) D {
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
	side := gtx.Dp(channelRailButton)
	on := s.rail.card.Opened() && s.rail.cardOf == m.SessionID
	if s.order.Dragging() == m.SessionID {
		r := gtx.Dp(ui.RadiusLG)
		off := op.Offset(image.Pt((gtx.Constraints.Max.X-side)/2, 0)).Push(gtx.Ops)
		ui.ElevationMid.Paint(gtx, th, image.Pt(side, side), r)
		ui.InsetBorder(gtx, image.Pt(side, side), r, th.Border)
		off.Pop()
	}
	return u.railButton(gtx, th, clickable(s.members, m.SessionID), s.rail.tip(m.SessionID), hint, on, func(gtx C, _ bool) D {
		d := memberFace(gtx, th, member.look, sv, gtx.Now)
		if sv.status == statusWaiting {
			ring := gtx.Dp(channelRailDotRing)
			plate := gtx.Dp(channelRailDot) + 2*ring
			// the plate ends on the face box's bottom and a step past its
			// right, where a look's body ends
			corner := d.Size.Sub(image.Pt(plate-gtx.Dp(channelRailDotOut), plate))
			defer op.Offset(corner).Push(gtx.Ops).Pop()
			ui.Dot(gtx, th.Surface, gtx.Metric.PxToDp(plate))
			defer op.Offset(image.Pt(ring, ring)).Push(gtx.Ops).Pop()
			ui.Dot(gtx, th.ToneWait, channelRailDot)
		}
		return d
	})
}

// memberSessions are m's own session, which holds its look and role, and the
// one it answers this channel from: its seat once it has one.
func (u *window) memberSessions(m api.ChannelMember) (member, answers sessionView) {
	member, _ = u.model.sessionViewOf(m.SessionID)
	answers, alive := u.model.sessionViewOf(cmp.Or(m.Seat, m.SessionID))
	if !alive {
		answers = member
	}
	return member, answers
}

func (u *window) addMemberPanel(gtx C, c api.Channel, at image.Point) {
	s := &u.channels
	p, ok := u.model.project()
	if !ok {
		return
	}
	s.syncPicks(c)
	candidates := u.model.bots.among(p.ID)
	u.hang(gtx, &s.addMember, &s.rail.addAt, at, addMemberWidth, func(gtx C, th *ui.Theme) D {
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
	step := gtx.Dp(channelRailButton) + gtx.Dp(channelRailGap)
	top := facesTop + i*step - r.faces.Position.Offset - gtx.Dp(ui.Space(2))
	u.hang(gtx, &r.card, &r.cardAt, image.Pt(right, max(top, 0)), channelCardWidth, func(gtx C, th *ui.Theme) D {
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
	step, since, timed := doing(sv, len(kids))
	if timed {
		step += " · " + formatAge(since)
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(nextAgeChange(since))})
	}
	inset := func(w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx C) D { return layout.Inset{Left: rowInset, Right: rowInset}.Layout(gtx, w) })
	}
	head := func(gtx C) D { return memberCardHead(gtx, th, m.Label, member, sv, step) }
	rows := []layout.FlexChild{ui.VGap(1), inset(head), ui.VGap(2)}
	for _, k := range kids {
		rows = append(rows, layout.Rigid(func(gtx C) D { return u.workRow(gtx, th, "card:", channelSession{member: m, sv: k}) }))
	}
	if len(kids) > 0 {
		rows = append(rows, ui.VGap(2))
	}
	order := th.Text(ui.TextXS, orderLine(first)).Muted()
	order.MaxLines = 0
	b := th.Button(&r.talk, i18n.T("bots.channels.openConversation"))
	b.Icon, b.Variant, b.Size = icChannelOpen, ui.VariantSecondary, ui.SizeSM
	hug := func(gtx C) D {
		gtx.Constraints.Min.X = 0
		return b.Layout(gtx)
	}
	rows = append(rows, inset(order.Layout), ui.VGap(2), inset(hug), ui.VGap(1))
	gtx.Constraints.Min.Y = 0
	return layout.UniformInset(ui.Space(1)).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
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
