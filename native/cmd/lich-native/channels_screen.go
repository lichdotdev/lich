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

// A bot's own chat leads its answers with a 48dp face and the space after it
// (channelMarkColumn). The wait's row and the composer are the channel's.
var (
	channelFace       = ui.Space(12)
	channelFaceGap    = ui.Space(3)
	channelMarkColumn = channelFace + channelFaceGap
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
	// tips hold each member's command, by seat.
	tips map[string]*ui.Tooltip
	// order drags the rail's faces; reordered is a channel's order
	// dropped there, shown until the channel the backend sends holds it or
	// the backend refuses it.
	order     ui.Sortable
	reorderMu *sync.Mutex
	reordered map[string][]string
	ask       channelAskState
	addMember ui.DropdownPanelState
	addButton ui.Clickable
	rail      channelRail
	// limits are the usage lines over a channel's composer, one an account.
	limits     map[channelLimit]*chatLimit
	search     widget.Editor
	pickRows   widget.List
	picks      map[string]*ui.Bool
	newChannel channelDialog
	// loaded is the channels whose thread was read.
	loaded map[string]string
	// marked is the last message a channel was marked read up to.
	marked map[string]int64
	news   channelNews
	// quoted is, by channel, the message a clicked quote is taking the thread to.
	quoted map[string]int64
	// diffs are the diffs read for the files opened under worked turns.
	diffs *channelDiffs
	// holdUntil ends the holding of a thread while something opens in it.
	holdUntil time.Time
	// shown is the channel last drawn, and views each thread's rows as drawn.
	shown string
	views map[string]*threadRows
	// topic is the head's topic field, of channel topicFor.
	topic      ui.InlineEdit
	topicFor   string
	topicClick ui.Clickable
}

func newChannelsScreen() channelsScreen {
	s := channelsScreen{opens: map[string]*ui.Clickable{}, members: map[string]*ui.Clickable{}, tips: map[string]*ui.Tooltip{}, reorderMu: new(sync.Mutex), reordered: map[string][]string{}, picks: map[string]*ui.Bool{},
		panes: map[string]*chatPane{}, links: map[string]*chatPane{}, loaded: map[string]string{}, marked: map[string]int64{}, quoted: map[string]int64{}, views: map[string]*threadRows{},
		diffs: &channelDiffs{read: map[channelFileKey]api.ChannelDiff{}, landed: map[channelFileKey]api.ChannelDiff{}, asked: map[channelFileKey]bool{}}}
	s.search.SingleLine = true
	s.rail.faces.Axis, s.rail.body.Axis = layout.Vertical, layout.Vertical
	return s
}

// openChannel puts channel id on the stage.
func (u *window) openChannel(id string) {
	u.model.channels.retry(id)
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
// composer. Opening it reads the thread once; what it shows is marked read.
func (u *window) channelsIsland(gtx C) error {
	c, ok := u.model.channels.byID(u.model.channelShown())
	if !ok {
		u.model.closeServices()
		return nil
	}
	th := u.theme.On(u.theme.Sidebar)
	s := &u.channels
	if s.shown != c.ID {
		u.model.channels.leave(s.shown)
		u.model.channels.retry(c.ID)
		delete(s.quoted, s.shown)
		s.shown = c.ID
	}
	u.readThread(c.ID)
	u.drop.add(c.ID, image.Rectangle{Min: u.islandAt, Max: u.islandAt.Add(gtx.Constraints.Max)})
	p := s.pane(c.ID)
	msgs, _ := u.model.channels.thread(c.ID)
	s.followNews(c, msgs, u.model.windowFocused())
	u.channelActs(gtx, p, c, msgs)
	u.terms.readLinkKey(gtx)
	p.slashRoom = gtx.Constraints.Max.Y
	p.mentions = u.channelMentions(c)
	// what the person is shown: nothing while the thread is read back to its line
	seeking := u.seekingNews(c.ID, msgs)
	if !seeking {
		u.markShown(c, msgs)
	}
	// before threadItems: a page landing in this frame keeps its place only in a
	// list already held
	s.holdOpening(gtx, p)
	items := u.threadItems(gtx, th, c, p, msgs)
	view := s.views[c.ID]
	head := 0
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			d := u.channelHead(gtx, th, c)
			head = d.Size.Y
			return d
		}),
		layout.Flexed(1, func(gtx C) D {
			if seeking {
				return u.newsSeek(gtx, th, p, u.channelWorking(c))
			}
			u.openAtNews(gtx, p, items, msgs)
			p.runToEnd(gtx, len(items))
			list := th.ScrollArea(&p.list)
			list.AnchorStrategy = material.Overlay
			if overflows(p.list.Position, len(items)) {
				// a message ends in its time at the right, which a bar laid over it hides
				list.AnchorStrategy = material.Occupy
			}
			clear(view.heights)
			d := list.Layout(gtx, len(items), func(gtx C, i int) D {
				row := chatColumn(gtx, u.chatWidth, 0, 0, 0, items[i])
				view.heights[i], view.width = row.Size.Y, gtx.Constraints.Max.X
				return row
			})
			u.readBack(c.ID, p.list.Position, msgs)
			u.newsPill(gtx, th, p, items, msgs)
			p.jumpToLatest(gtx, th, d.Size.Y, u.channelWorking(c))
			u.layoutCommentBox(gtx, th, p, p.slashRoom-head, gtx.Dp(list.Width()))
			return d
		}),
		layout.Rigid(func(gtx C) D {
			return chatColumn(gtx, u.chatWidth, chatComposerGap, channelComposerBottom, 0, func(gtx C) D { return u.channelFoot(gtx, th, p, c) })
		}),
	)
	return nil
}

// readThread reads channel id's newest page once; the events keep it after,
// and readBack the pages before it.
func (u *window) readThread(id string) {
	s := &u.channels
	if s.loaded[id] != "" && !u.model.channels.takeRetry(id) {
		return
	}
	s.loaded[id] = "1"
	u.model.channels.beginThread(id)
	client := u.client.For(id)
	go func() {
		msgs, err := client.ChannelMessages(u.ctx, id, 0)
		if err != nil {
			u.logErr("read a channel's thread", err)
			u.model.channels.failThread(id)
			return
		}
		u.model.channels.setThread(id, msgs)
		u.model.invalidate()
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

// waitItems is a row for each member whose seat waits on the person, read
// live off its session.
func (u *window) waitItems(th *ui.Theme, c api.Channel) []layout.Widget {
	var items []layout.Widget
	for _, m := range c.Members {
		sv, ok := u.model.sessionViewOf(cmp.Or(m.Seat, m.SessionID))
		if _, boxed := u.askOf(m); boxed || !ok || sv.status != statusWaiting {
			continue
		}
		text := i18n.T("bots.channels.waiting", i18n.Args{"name": m.Label})
		items = append(items, func(gtx C) D {
			return layout.Inset{Top: ui.Space(3), Left: bubbleColumn}.Layout(gtx, func(gtx C) D { return u.waitRow(gtx, th, sv, text) })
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
				gtx.Constraints.Min.X = gtx.Dp(bubbleFace)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				return layout.Center.Layout(gtx, glyph)
			}),
			ui.Gap(2),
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
