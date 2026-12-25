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
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icChannel      = icons.Lucide("messages-square")
	icPaused       = icons.Lucide("octagon-pause")
	icMemberWaits  = icons.Lucide("clock")
	icChannelChevr = icons.Lucide("chevron-right")
)

// The channel's geometry, from the approved mockup: a member's message stands
// 60dp in from the thread's column, its 48dp face and the space after it, and
// the thread keeps the chat's column.
var (
	channelFace       = ui.Space(12)
	channelFaceGap    = ui.Space(3)
	channelMarkColumn = channelFace + channelFaceGap
	// channelMessageGap is between two members' messages, off the spacing
	// scale by the drawing.
	channelMessageGap = ui.Space(5)
	channelWaitHeight = ui.Space(9)
	// channelComposerBottom is the box's room over the island's foot.
	channelComposerBottom = ui.Space(3)
)

// channelsScreen is a channel on the stage: its thread, its composer, its
// rail, its Work panel and the New channel dialog.
type channelsScreen struct {
	// panes are each channel's thread and composer, a chat's own state: the
	// draft, cards and quotes stay with their channel. links are a member's
	// in one channel, by channel and member, which its answers' paths and
	// images are read against.
	panes, links map[string]*chatPane
	opens        map[string]*ui.Clickable
	members      map[string]*ui.Clickable
	// order drags the rail's faces; reordered is a channel's order
	// dropped there, shown until the channel the backend sends holds it or
	// the backend refuses it.
	order      ui.Sortable
	reorderMu  *sync.Mutex
	reordered  map[string][]string
	addMember  ui.DropdownPanelState
	addButton  ui.Clickable
	rail       channelRail
	search     widget.Editor
	pickRows   widget.List
	picks      map[string]*ui.Bool
	newChannel channelDialog
	// loaded is the channels whose thread was read, marked the unread count a
	// channel was last marked read at.
	loaded, marked map[string]string
	// topic is the head's topic field, of channel topicFor.
	topic      ui.InlineEdit
	topicFor   string
	topicClick ui.Clickable
}

func newChannelsScreen() channelsScreen {
	s := channelsScreen{opens: map[string]*ui.Clickable{}, members: map[string]*ui.Clickable{}, reorderMu: new(sync.Mutex), reordered: map[string][]string{}, picks: map[string]*ui.Bool{},
		panes: map[string]*chatPane{}, links: map[string]*chatPane{}, loaded: map[string]string{}, marked: map[string]string{}}
	s.search.SingleLine = true
	s.rail.faces.Axis, s.rail.body.Axis = layout.Vertical, layout.Vertical
	return s
}

// openChannel puts channel id on the stage.
func (u *window) openChannel(id string) {
	u.model.openChannel(id)
	u.uncover.Store(true)
	u.model.invalidate()
}

// editChannel renames a channel or changes its topic.
func (u *window) editChannel(o api.EditChannelOptions) {
	go func() {
		if err := u.client.For(o.ID).EditChannel(u.ctx, o); err != nil {
			u.showToast(ui.Toast{ID: "bots.failed:" + backend.ErrorText(err), Variant: ui.ToastError, Title: i18n.T("bots.failed"), Description: backend.ErrorText(err)})
		}
	}()
}

// deleteChannel removes channel id, and takes it off the stage first.
func (u *window) deleteChannel(id string) {
	if u.model.channelsShown() && u.model.channelShown() == id {
		u.model.closeServices()
	}
	go func() { u.logErr("delete a channel", u.client.For(id).DeleteChannel(u.ctx, id)) }()
}

// channelOnStage is whether a channel holds the stage: its rail takes the
// dock's place then.
func (u *window) channelOnStage(v stageView) bool {
	return v.hasConsole && u.model.channelsShown() && !u.stageCovered()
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
	p.mentions = u.channelMentions(c)
	items := u.threadItems(th, c, p, msgs)
	head := 0
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			d := u.channelHead(gtx, th, c)
			head = d.Size.Y
			return d
		}),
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
			u.layoutCommentBox(gtx, th, p, p.slashRoom-head, gtx.Dp(list.Width()))
			return d
		}),
		layout.Rigid(func(gtx C) D {
			return chatColumn(gtx, u.chatWidth, chatComposerGap, channelComposerBottom, 0, func(gtx C) D { return u.channelComposer(gtx, th, p, c) })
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

// channelHead is the channel's picture, name and topic. A click on the topic,
// or on Add topic where there is none, turns it into a field.
func (u *window) channelHead(gtx C, th *ui.Theme, c api.Channel) D {
	s := &u.channels
	if s.topicFor != c.ID {
		s.topic, s.topicFor = ui.InlineEdit{}, c.ID
	}
	if s.topicClick.Clicked(gtx) {
		s.topic.Start(c.Topic)
	}
	topic := func(gtx C) D {
		if s.topic.Active() {
			field := th.InlineEdit(&s.topic, ui.TextXS)
			// Its line is 4 under the rename field's, which the ring makes up.
			field.Empty, field.Bleed, field.BleedY = true, ui.Space(1), ui.Space(0.5)
			d, res := field.Layout(gtx)
			if res.Outcome == ui.InlineEditCommitted {
				u.editChannel(api.EditChannelOptions{ID: c.ID, Topic: &res.Value})
			}
			return d
		}
		label := th.Text(ui.TextXS, c.Topic).Muted().Truncated()
		if c.Topic == "" {
			label = th.Text(ui.TextXS, i18n.T("bots.channels.addTopic")).In(th.Dim())
		}
		return s.topicClick.Layout(gtx, label.Layout)
	}
	row := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return channelPicture(gtx, th, u.model.looksOf(c), botHeadFace) }),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextBase, c.Name).Weight(font.SemiBold).Layout),
		ui.Gap(2),
		layout.Flexed(1, topic),
		ui.Gap(2),
	}
	return botHead(gtx, row...)
}

// threadItems is the thread as rows: each message, a gap between
// conversations, and at the foot a line for each member waiting on the
// person, read live off its session.
func (u *window) threadItems(th *ui.Theme, c api.Channel, p *chatPane, msgs []api.ChannelMessage) []layout.Widget {
	items := []layout.Widget{func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.Space(2)))} }}
	worked := workedOn(msgs)
	folded := map[int64]bool{}
	for _, w := range worked {
		folded[w.ID] = true
	}
	var prev api.ChannelMessage
	for i, m := range msgs {
		if folded[m.ID] {
			continue
		}
		gap := unit.Dp(0)
		if len(items) > 1 {
			gap = threadGap(prev, m)
		}
		prev = m
		items = append(items, func(gtx C) D {
			return layout.Inset{Top: gap}.Layout(gtx, func(gtx C) D {
				return u.channelLine(gtx, th, c, p, msgs[:i+1], len(msgs), worked[m.ID])
			})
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
			return layout.Inset{Top: ui.Space(3), Left: channelMarkColumn}.Layout(gtx, func(gtx C) D { return u.waitRow(gtx, th, sv, text) })
		})
	}
	return items
}

// waitRow is a member waiting on the person, raised under the messages with
// what it asks, when its agent says: a click opens the conversation that waits.
func (u *window) waitRow(gtx C, th *ui.Theme, sv sessionView, text string) D {
	open := clickable(u.channels.opens, "wait:"+sv.ID)
	if open.Clicked(gtx) {
		u.openSession(sv.projectID, sv.ID)
	}
	// the row on screen says what that session's toast would
	if u.model.windowFocused() && !th.Overlays.Open() {
		u.toaster.DismissPrefix(needsInputPrefix(sv.ID))
	}
	return open.Layout(gtx, func(gtx C) D {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(channelWaitHeight)))
		fill := th.Raised()
		if open.Hovered() {
			fill = th.Strong()
		}
		ui.Fill(gtx, fill, ui.RadiusLG)
		layout.Inset{Left: ui.Space(3), Right: ui.Space(2)}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(iconGlyph(icMemberWaits, th.ToneWait)),
				ui.Gap(2),
				layout.Rigid(th.Text(ui.TextXS, text).In(th.ToneWait).Layout),
				ui.Gap(2),
				layout.Flexed(1, th.Text(ui.TextXS, firstLine(sv.reason)).Weight(font.Medium).Truncated().Layout),
				layout.Rigid(func(gtx C) D { return icChannelChevr.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
			)
		})
		return D{Size: gtx.Constraints.Min}
	})
}

// threadGap is the room over m, prev the row above it: 20 between members'
// messages. An event is padded by 4 as it is drawn, which counts toward it.
func threadGap(prev, m api.ChannelMessage) unit.Dp {
	switch {
	case said(prev) && (prev.Author == "" || said(m) && m.Author == ""):
		return ui.Space(6)
	case said(prev) && said(m):
		return channelMessageGap
	case said(prev), said(m):
		return ui.Space(2)
	}
	return 0
}

// channelLine is the last of msgs: the person's in a balloon at the right, a
// member's under its mark, name, role and time, a handoff as its sender's
// message, anything else as a thread event. n is how long the whole thread is,
// worked the line of the turn the message ends, if it ends one.
func (u *window) channelLine(gtx C, th *ui.Theme, c api.Channel, p *chatPane, msgs []api.ChannelMessage, n int, worked *api.ChannelMessage) D {
	m := msgs[len(msgs)-1]
	switch m.Kind {
	case api.MessagePaused:
		return u.threadEvent(gtx, th, strconv.FormatInt(m.ID, 10), "", iconGlyph(icPaused, th.MutedForeground), th.MutedForeground, i18n.T("bots.channels.paused"), "")
	case api.MessageWorked:
		sv := u.model.authorView(m.Author)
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
	return u.channelMemberLine(gtx, th, c, p, m, worked, upTo, n)
}

// channelMemberLine is a member's message under its name, role and time,
// with the copy button beside them on hover or focus.
func (u *window) channelMemberLine(gtx C, th *ui.Theme, c api.Channel, p *chatPane, m api.ChannelMessage, worked *api.ChannelMessage, upTo func() string, n int) D {
	stamp := time.Unix(m.At, 0).Format("15:04")
	key := channelKey(m)
	sv := u.model.authorView(m.Author)
	// An avatar holds still: a thread of moving characters reads as noise.
	still := sv
	still.status, still.paused, still.quietAt, still.idled = "", false, time.Time{}, false
	cp := p.copyOf(key)
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			d := chatFace(gtx, th, sv.look, still, gtx.Now)
			d.Size.X = gtx.Dp(channelMarkColumn)
			return d
		}),
		layout.Flexed(1, func(gtx C) D {
			return u.messageMenu(gtx, th, p, cp, upTo, key, m.Text, nil, func(gtx C) D {
				return cp.hover(gtx, func(gtx C, over bool) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx C) D { return u.memberLineHead(gtx, th, m.AuthorLabel, sv.role, stamp) }),
								layout.Rigid(func(gtx C) D { return u.workedNote(gtx, th, c, worked) }),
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
						ui.VGap(1),
						layout.Rigid(func(gtx C) D {
							p.source = pictureSource{files: m.Files}
							return u.channelAnswer(gtx, th, c, p, sv, key, m.Text, n)
						}),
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
func (u *window) memberLineHead(gtx C, th *ui.Theme, label, role, stamp string) D {
	row := []layout.FlexChild{layout.Rigid(th.Text(ui.TextBase, label).Weight(font.SemiBold).Layout)}
	if role != "" {
		row = append(row, ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, role).In(th.Dim()).Layout))
	}
	if stamp != "" {
		row = append(row, ui.Gap(2), layout.Rigid(channelStamp(th, stamp)))
	}
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, row...)
}

// workedNote is how long the turn a message ends took, after its time, and the
// way into the session that worked while it is open.
func (u *window) workedNote(gtx C, th *ui.Theme, c api.Channel, w *api.ChannelMessage) D {
	if w == nil {
		return D{}
	}
	sv, alive := u.model.sessionViewOf(seatOf(c, w.Author))
	text := i18n.T("bots.channels.workedShort", i18n.Args{"duration": formatAge(time.Duration(w.Seconds) * time.Second)})
	open := clickable(u.channels.opens, "worked:"+strconv.FormatInt(w.ID, 10))
	if open.Clicked(gtx) && alive {
		u.openSession(sv.projectID, sv.ID)
	}
	return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D { return headLink(gtx, th, open, text, alive, icChannelChevr) })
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
				gtx.Constraints.Min.X = gtx.Dp(channelFace)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				return layout.Center.Layout(gtx, glyph)
			}),
			ui.Gap(3),
			layout.Rigid(th.Text(ui.TextXS, text).In(tone).Layout),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, firstLine(detail)).In(th.Soft()).Weight(font.Medium).Truncated().Layout),
		}
		if alive {
			fg := th.Dim()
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
	sv := u.model.authorView(m.Author)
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
	glyph, face := gtx.Dp(ui.Space(3.5)), gtx.Dp(workFaceSize)
	defer op.Offset(image.Pt(0, (glyph-face)/2)).Push(gtx.Ops).Pop()
	d := drawLook(gtx, sv.look, botPose{name: poseIdle, still: true}, workFaceSize)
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
	return th.Text(ui.Text2XS, stamp).Mono().In(th.Dim()).Leading(text2XSLeading).Layout
}
