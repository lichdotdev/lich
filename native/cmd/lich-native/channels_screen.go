package main

import (
	"cmp"
	"image"
	"image/color"
	"strconv"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icChannel      = icons.Lucide("hash")
	icPaused       = icons.Lucide("octagon-pause")
	icMemberWaits  = icons.Lucide("clock")
	icChannelChevr = icons.Lucide("chevron-right")
	icMemberCount  = icons.Lucide("users")
)

// The channel's geometry, from the approved mockup: the members panel beside
// the thread is 280dp, a member's message stands 32dp in from the thread's
// column, its 24dp face and the space after it, and the thread keeps the
// chat's column.
var (
	channelMembersWidth = ui.Space(70)
	channelMarkColumn   = ui.Space(8)
	// channelComposerBottom is the box's room over the island's foot.
	channelComposerBottom = ui.Space(3)
)

// channelsScreen is a channel on the stage: its thread, its composer, its
// members panel and the New channel dialog.
type channelsScreen struct {
	// panes are each channel's thread and composer, a chat's own state: the
	// draft, cards and quotes stay with their channel. links are a member's
	// in one channel, by channel and member, which its answers' paths and
	// images are read against.
	panes, links map[string]*chatPane
	opens        map[string]*ui.Clickable
	members      map[string]*ui.Clickable
	// order drags the members panel's rows; reordered is a channel's order
	// dropped there, shown until the channel the backend sends holds it or
	// the backend refuses it.
	order      ui.Sortable
	reorderMu  *sync.Mutex
	reordered  map[string][]string
	addMember  ui.DropdownPanelState
	addButton  ui.Clickable
	search     widget.Editor
	picks      map[string]*ui.Bool
	newChannel channelDialog
	// loaded is the channels whose thread was read, marked the unread count a
	// channel was last marked read at.
	loaded, marked map[string]string
}

func newChannelsScreen() channelsScreen {
	s := channelsScreen{opens: map[string]*ui.Clickable{}, members: map[string]*ui.Clickable{}, reorderMu: new(sync.Mutex), reordered: map[string][]string{}, picks: map[string]*ui.Bool{},
		panes: map[string]*chatPane{}, links: map[string]*chatPane{}, loaded: map[string]string{}, marked: map[string]string{}}
	s.search.SingleLine = true
	return s
}

// openChannel puts channel id on the stage.
func (u *window) openChannel(id string) {
	u.model.openChannel(id)
	u.uncover.Store(true)
	u.model.invalidate()
}

// deleteChannel removes channel id, and takes it off the stage first.
func (u *window) deleteChannel(id string) {
	if u.model.channelsShown() && u.model.channelShown() == id {
		u.model.closeServices()
	}
	go func() { u.logErr("delete a channel", u.client.For(id).DeleteChannel(u.ctx, id)) }()
}

// channelOnStage is whether a channel holds the stage: the members panel
// takes the dock's place then.
func (u *window) channelOnStage(v stageView) bool {
	return v.hasConsole && u.model.channelsShown() && !u.pulls.open && !u.settings.open && !u.extension.open
}

// channelStage is the stage row while a channel is on it: the thread's island
// and, at its right, the members panel.
func (u *window) channelStage(gtx C, v stageView) error {
	size := gtx.Constraints.Max
	w := gtx.Dp(channelMembersWidth)
	island := gtx
	island.Constraints = layout.Exact(image.Pt(max(size.X-w-gtx.Dp(gutter), 0), size.Y))
	if err := u.island(island, v, 0, 0); err != nil {
		return err
	}
	c, ok := u.model.channels.byID(u.model.channelShown())
	if !ok {
		return nil
	}
	defer op.Offset(image.Pt(size.X-w, 0)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(w, size.Y))
	r := gtx.Dp(ui.RadiusIsland)
	defer clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Max}, r).Push(gtx.Ops).Pop()
	ui.Fill(gtx, u.theme.Sidebar, 0)
	on := u.theme.On(u.theme.Sidebar)
	defer on.IslandEdge(gtx, gtx.Constraints.Max, u.theme.Sidebar)
	u.channelMembers(gtx, on, c)
	return nil
}

// channelsIsland is the channel on the stage: its head, its thread and the
// composer. Opening it reads the thread once and marks it read.
func (u *window) channelsIsland(gtx C) error {
	c, ok := u.model.channels.byID(u.model.channelShown())
	if !ok {
		u.model.closeServices()
		return nil
	}
	th := u.theme.On(u.theme.Sidebar)
	s := &u.channels
	client := u.client.For(c.ID)
	u.readThread(c.ID)
	if mark := strconv.Itoa(c.Unread); c.Unread > 0 && s.marked[c.ID] != mark {
		s.marked[c.ID] = mark
		go func() { u.logErr("mark a channel read", client.MarkChannelRead(u.ctx, c.ID)) }()
	}
	u.drop.add(c.ID, image.Rectangle{Min: u.islandAt, Max: u.islandAt.Add(gtx.Constraints.Max)})
	p := s.pane(c.ID)
	msgs, _ := u.model.channels.thread(c.ID)
	u.channelActs(gtx, p, c, msgs)
	u.terms.readLinkKey(gtx)
	p.slashRoom = gtx.Constraints.Max.Y
	items := u.threadItems(th, c, p, msgs)
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.channelHead(gtx, th, c) }),
		layout.Flexed(1, func(gtx C) D {
			p.runToEnd(gtx, len(items))
			list := th.ScrollArea(&p.list)
			list.AnchorStrategy = material.Overlay
			if overflows(p.list.Position, len(items)) {
				// a message ends in its time at the right, which a bar laid over it hides
				list.AnchorStrategy = material.Occupy
			}
			d := list.Layout(gtx, len(items), func(gtx C, i int) D { return chatColumn(gtx, u.chatWidth, 0, 0, 0, items[i]) })
			p.jumpToLatest(gtx, th, d.Size.Y, u.channelWorking(c))
			return d
		}),
		layout.Rigid(func(gtx C) D {
			d := chatColumn(gtx, u.chatWidth, chatComposerGap, channelComposerBottom, 0, func(gtx C) D { return u.channelComposer(gtx, th, p, c) })
			u.liftToasts(gtx, d.Size.Y-gtx.Dp(chatComposerGap))
			return d
		}),
	)
	return nil
}

// readThread reads channel id's thread once; the events keep it after.
func (u *window) readThread(id string) {
	s := &u.channels
	if s.loaded[id] != "" {
		return
	}
	s.loaded[id] = "1"
	client := u.client.For(id)
	go func() {
		if msgs, err := client.ChannelMessages(u.ctx, id); err == nil {
			u.model.channels.setThread(id, msgs)
			u.model.invalidate()
		}
	}()
}

// channelHead is the channel's name, its topic and how many its members are.
func (u *window) channelHead(gtx C, th *ui.Theme, c api.Channel) D {
	row := []layout.FlexChild{
		ui.Gap(2),
		layout.Rigid(func(gtx C) D { return icChannel.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextSM, c.Name).Weight(font.SemiBold).Layout),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextXS, c.Topic).Muted().Truncated().Layout),
		ui.Gap(2),
	}
	row = append(row,
		layout.Rigid(func(gtx C) D { return icMemberCount.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
		ui.Gap(1.5),
		layout.Rigid(th.Text(ui.TextXS, strconv.Itoa(len(c.Members))).Muted().Layout),
		ui.Gap(2),
	)
	return th.ScreenHeader(gtx, "", row...)
}

// threadItems is the thread as rows: each message, a gap between
// conversations, and at the foot a line for each member waiting on the
// person, read live off its session.
func (u *window) threadItems(th *ui.Theme, c api.Channel, p *chatPane, msgs []api.ChannelMessage) []layout.Widget {
	items := []layout.Widget{func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.Space(2)))} }}
	for i, m := range msgs {
		gap := unit.Dp(0)
		if i > 0 {
			gap = threadGap(msgs[i-1], m)
		}
		items = append(items, func(gtx C) D {
			return layout.Inset{Top: gap}.Layout(gtx, func(gtx C) D { return u.channelLine(gtx, th, c, p, msgs[:i+1], len(msgs)) })
		})
	}
	items = append(items, u.liveItems(th, c, time.Now())...)
	for _, m := range c.Members {
		sv, ok := u.model.sessionViewOf(cmp.Or(m.Seat, m.SessionID))
		if !ok || sv.status != statusWaiting {
			continue
		}
		text := i18n.T("bots.channels.waiting", i18n.Args{"name": m.Label})
		items = append(items, func(gtx C) D {
			return layout.Inset{Top: ui.Space(1)}.Layout(gtx, func(gtx C) D {
				return u.threadEvent(gtx, th, "wait:"+sv.ID, sv.ID, iconGlyph(icMemberWaits, th.ToneWait), th.ToneWait, text, "")
			})
		})
	}
	return items
}

// threadGap is the room over m, prev the row above it: 12 between members'
// messages. An event is padded by 4 as it is drawn, which counts toward it.
func threadGap(prev, m api.ChannelMessage) unit.Dp {
	said := func(m api.ChannelMessage) bool { return m.Kind == api.MessagePost || m.Kind == api.MessageHandoff }
	switch {
	case said(prev) && (prev.Author == "" || said(m) && m.Author == ""):
		return ui.Space(6)
	case said(prev) && said(m):
		return ui.Space(3)
	case said(prev), said(m):
		return ui.Space(2)
	}
	return 0
}

// channelLine is the last of msgs: the person's in a balloon at the right, a
// member's under its mark, name, role and time, a handoff as its sender's
// message, anything else as a thread event. n is how long the whole thread is.
func (u *window) channelLine(gtx C, th *ui.Theme, c api.Channel, p *chatPane, msgs []api.ChannelMessage, n int) D {
	m := msgs[len(msgs)-1]
	switch m.Kind {
	case api.MessagePaused:
		return u.threadEvent(gtx, th, strconv.FormatInt(m.ID, 10), "", iconGlyph(icPaused, th.MutedForeground), th.MutedForeground, i18n.T("bots.channels.paused"), "")
	case api.MessageWorked:
		sv, _ := u.model.sessionViewOf(m.Author)
		mark := func(gtx C) D { return workedFace(gtx, th, sv) }
		text := i18n.T("bots.channels.worked", i18n.Args{"name": m.AuthorLabel, "duration": formatAge(time.Duration(m.Seconds) * time.Second)})
		return u.threadEvent(gtx, th, strconv.FormatInt(m.ID, 10), seatOf(c, m.Author), mark, th.MutedForeground, text, "")
	case api.MessageJoined:
		return u.memberEvent(gtx, th, m, i18n.T("bots.channels.joined", i18n.Args{"name": m.AuthorLabel}))
	case api.MessageLeft:
		return u.memberEvent(gtx, th, m, i18n.T("bots.channels.left", i18n.Args{"name": m.AuthorLabel}))
	}
	upTo := func() string { return channelMarkdown(msgs) }
	if m.Author == "" {
		return u.channelPersonLine(gtx, th, p, m, upTo)
	}
	return u.channelMemberLine(gtx, th, c, p, m, upTo, n)
}

// channelMemberLine is a member's message under its name, role and time,
// with the copy button beside them on hover or focus.
func (u *window) channelMemberLine(gtx C, th *ui.Theme, c api.Channel, p *chatPane, m api.ChannelMessage, upTo func() string, n int) D {
	stamp := time.Unix(m.At, 0).Format("15:04")
	key := channelKey(m)
	sv, _ := u.model.sessionViewOf(m.Author)
	// An avatar holds still: a thread of moving characters reads as noise.
	still := sv
	still.status, still.paused, still.quietAt, still.idled = "", false, time.Time{}, false
	cp := p.copyOf(key)
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			d := memberFace(gtx, th, sv.look, still, gtx.Now)
			d.Size.X = gtx.Dp(channelMarkColumn)
			return d
		}),
		layout.Flexed(1, func(gtx C) D {
			return u.messageMenu(gtx, th, p, cp, upTo, key, m.Text, nil, func(gtx C) D {
				return cp.hover(gtx, func(gtx C, over bool) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx C) D { return u.memberLineHead(gtx, th, sv, m.AuthorLabel, stamp) }),
								ui.Gap(1),
								layout.Rigid(func(gtx C) D {
									// laid out while unseen too, so Tab reaches it
									if !over && !cp.click.Focused(gtx) {
										defer paint.PushOpacity(gtx.Ops, 0).Pop()
									}
									return cp.button(gtx, th, m.Text)
								}),
							)
						}),
						ui.VGap(0.5),
						layout.Rigid(func(gtx C) D { return u.channelAnswer(gtx, th, c, p, sv, key, m.Text, n) }),
						layout.Rigid(func(gtx C) D { return u.memberCards(gtx, th, p, key, m.Files) }),
					)
				})
			})
		}),
	)
}

// memberCards is the cards a member's message attached, under its text at
// the column's left.
func (u *window) memberCards(gtx C, th *ui.Theme, p *chatPane, item string, paths []string) D {
	if len(paths) == 0 {
		return D{}
	}
	return layout.Inset{Top: ui.Space(1)}.Layout(gtx, func(gtx C) D { return u.cardRows(gtx, th, p, item, paths, ui.JustifyStart) })
}

// memberLineHead is the line over a member's message: name, role and time.
func (u *window) memberLineHead(gtx C, th *ui.Theme, sv sessionView, label, stamp string) D {
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(th.Text(ui.TextSM, label).Weight(font.SemiBold).Layout),
		ui.Gap(1.5),
		layout.Rigid(th.Text(ui.TextXS, sv.role).In(th.Dim()).Layout),
		ui.Gap(1.5),
		layout.Rigid(channelStamp(th, stamp)),
	)
}

// threadEvent is a line of the thread that is no message: its glyph and words
// in tone, what it is about in the foreground, and a chevron that opens the
// session it names while that session is open.
func (u *window) threadEvent(gtx C, th *ui.Theme, key, session string, glyph layout.Widget, tone color.NRGBA, text, detail string) D {
	open := clickable(u.channels.opens, key)
	sv, alive := u.model.sessionViewOf(session)
	if open.Clicked(gtx) && alive {
		u.openSession(sv.projectID, sv.ID)
	}
	line := func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		row := []layout.FlexChild{
			// The glyph stands where a member's face does, so every event's words
			// start on the messages' column.
			layout.Rigid(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Dp(memberFaceSize)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				return layout.Center.Layout(gtx, glyph)
			}),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextXS, text).In(tone).Layout),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, firstLine(detail)).In(th.Soft()).Weight(font.Medium).Truncated().Layout),
		}
		if alive {
			fg := th.Faint()
			if open.Hovered() {
				fg = th.Foreground
			}
			row = append(row, layout.Rigid(func(gtx C) D { return icChannelChevr.Layout(gtx, ui.Space(3), fg) }))
		}
		return layout.Inset{Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
		})
	}
	if !alive {
		return line(gtx)
	}
	return open.Layout(gtx, line)
}

// memberEvent is text under the face of m's author, with no session to open:
// one that left has none here.
func (u *window) memberEvent(gtx C, th *ui.Theme, m api.ChannelMessage, text string) D {
	sv, _ := u.model.sessionViewOf(m.Author)
	mark := func(gtx C) D { return workedFace(gtx, th, sv) }
	return u.threadEvent(gtx, th, strconv.FormatInt(m.ID, 10), "", mark, th.MutedForeground, text, "")
}

// workedFace is the look of the member a thread event names, still, or its
// provider's mark when it is a bot no more. The face fills the event's lead and takes
// only the glyph's height: the row stands as tall as the other events.
func workedFace(gtx C, th *ui.Theme, sv sessionView) D {
	if sv.look == "" {
		return providerGlyph(gtx, th, sessionKind(&sv), ui.Space(3.5), markPixel)
	}
	glyph, face := gtx.Dp(ui.Space(3.5)), gtx.Dp(botFolderLook)
	defer op.Offset(image.Pt(0, (glyph-face)/2)).Push(gtx.Ops).Pop()
	d := drawLook(gtx, sv.look, botPose{name: poseIdle, still: true}, botFolderLook)
	d.Size.Y = glyph
	return d
}

// iconGlyph is ic drawn in tone at a thread event's glyph size.
func iconGlyph(ic *icons.Icon, tone color.NRGBA) layout.Widget {
	return func(gtx C) D { return ic.Layout(gtx, ui.Space(3.5), tone) }
}

// seatOf is the session member id answers c from: its seat, or the member's
// own session before it has one.
func seatOf(c api.Channel, id string) string {
	for _, m := range c.Members {
		if m.SessionID == id {
			return cmp.Or(m.Seat, id)
		}
	}
	return id
}

// channelStamp is a message's time, as the chat draws it.
func channelStamp(th *ui.Theme, stamp string) layout.Widget {
	return th.Text(ui.Text2XS, stamp).Mono().In(th.Faint()).Leading(text2XSLeading).Layout
}
