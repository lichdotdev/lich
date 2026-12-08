package main

import (
	"cmp"
	"context"
	"image"
	"image/color"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

var (
	icChannel      = icons.Lucide("hash")
	icHandoff      = icons.Lucide("arrow-right")
	icPaused       = icons.Lucide("octagon-pause")
	icMemberWaits  = icons.Lucide("clock")
	icChannelSend  = icons.Lucide("arrow-up")
	icChannelChevr = icons.Lucide("chevron-right")
)

// The channel's geometry, from the approved mockup: the members panel beside
// the thread is 300dp, a member's message stands 32dp in from its mark, and
// the thread keeps the chat's column.
var (
	channelMembersWidth = ui.Space(75)
	channelMarkColumn   = ui.Space(10)
	channelThreadPadX   = ui.Space(6)
	channelComposerH    = ui.Space(33)
)

// channelsScreen is a channel on the stage: its thread, its composer, its
// members panel and the New channel dialog.
type channelsScreen struct {
	thread     widget.List
	composer   widget.Editor
	send       ui.Clickable
	md         markdown.Cache
	opens      map[string]*ui.Clickable
	members    map[string]*ui.Clickable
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
	s := channelsScreen{opens: map[string]*ui.Clickable{}, members: map[string]*ui.Clickable{}, picks: map[string]*ui.Bool{},
		md: markdown.Cache{}, loaded: map[string]string{}, marked: map[string]string{}}
	s.thread.Axis = layout.Vertical
	s.thread.ScrollToEnd = true
	s.composer.Submit = true
	s.search.SingleLine = true
	return s
}

// openChannel puts channel id on the stage.
func (u *window) openChannel(id string) {
	u.settings.hide()
	u.pulls.hide()
	u.extension.hide()
	u.model.openChannel(id)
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
	r := gtx.Dp(ui.RadiusLG)
	defer clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Max}, r).Push(gtx.Ops).Pop()
	ui.Fill(gtx, u.theme.Sidebar, 0)
	on := u.theme.On(u.theme.Sidebar)
	defer ui.IslandBorder(gtx, gtx.Constraints.Max, r, on.Over(on.Border))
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
	th := u.theme.On(u.theme.Background)
	s := &u.channels
	client := u.client.For(c.ID)
	u.readThread(c.ID)
	if mark := strconv.Itoa(c.Unread); c.Unread > 0 && s.marked[c.ID] != mark {
		s.marked[c.ID] = mark
		go func() { u.logErr("mark a channel read", client.MarkChannelRead(u.ctx, c.ID)) }()
	}
	s.submit(gtx, u.ctx, client, c.ID, u.showToast)
	items := u.threadItems(th, c)
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.channelHead(gtx, th, c) }),
		layout.Flexed(1, func(gtx C) D {
			list := th.ScrollArea(&s.thread)
			list.AnchorStrategy = material.Overlay
			return layout.Inset{Left: channelThreadPadX, Right: channelThreadPadX}.Layout(gtx, func(gtx C) D {
				return list.Layout(gtx, len(items), func(gtx C, i int) D { return items[i](gtx) })
			})
		}),
		layout.Rigid(func(gtx C) D {
			return layout.UniformInset(ui.Space(6)).Layout(gtx, func(gtx C) D { return s.composerBox(gtx, th, c) })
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

// channelHead is the channel's name, its topic, its members' marks and how
// many they are.
func (u *window) channelHead(gtx C, th *ui.Theme, c api.Channel) D {
	row := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return icChannel.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextSM, c.Name).Weight(font.SemiBold).Layout),
		ui.Gap(2),
		layout.Flexed(1, th.Text(ui.TextXS, c.Topic).Muted().Truncated().Layout),
	}
	for _, m := range c.Members {
		sv, _ := u.model.sessionViewOf(m.SessionID)
		row = append(row, layout.Rigid(func(gtx C) D { return providerGlyph(gtx, th, sv.Kind, ui.Space(3.5), markPixel) }), ui.Gap(0.5))
	}
	row = append(row, ui.Gap(1), layout.Rigid(th.Text(ui.TextXS, strconv.Itoa(len(c.Members))).Muted().Layout))
	return layout.Inset{Left: ui.Space(3), Right: ui.Space(2), Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
	})
}

// threadItems is the thread as rows: each message, a gap between
// conversations, and at the foot a line for each member waiting on the
// person, read live off its session.
func (u *window) threadItems(th *ui.Theme, c api.Channel) []layout.Widget {
	msgs, _ := u.model.channels.thread(c.ID)
	items := []layout.Widget{func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.Space(4)))} }}
	for i, m := range msgs {
		gap := ui.Space(5)
		if i > 0 && m.Kind != api.MessagePost {
			gap = ui.Space(2)
		}
		items = append(items, func(gtx C) D {
			return layout.Inset{Top: gap}.Layout(gtx, func(gtx C) D { return u.channelLine(gtx, th, c, m) })
		})
	}
	for _, m := range c.Members {
		sv, ok := u.model.sessionViewOf(cmp.Or(m.Seat, m.SessionID))
		if !ok || sv.status != statusWaiting {
			continue
		}
		text := i18n.T("bots.channels.waiting", i18n.Args{"name": m.Label})
		items = append(items, func(gtx C) D {
			return layout.Inset{Top: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				return u.threadEvent(gtx, th, "wait:"+sv.ID, sv.ID, iconGlyph(icMemberWaits, th.ToneWait), th.ToneWait, text, "")
			})
		})
	}
	return append(items, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.Space(4)))} })
}

// channelLine is one message: the person's in a balloon at the right, a
// member's under its mark, name, role and time, a handoff and a stopped chain
// as a thread event.
func (u *window) channelLine(gtx C, th *ui.Theme, c api.Channel, m api.ChannelMessage) D {
	switch m.Kind {
	case api.MessageHandoff:
		text := i18n.T("bots.channels.handoff", i18n.Args{"from": m.AuthorLabel, "to": memberLabel(c, m.To)})
		return u.threadEvent(gtx, th, strconv.FormatInt(m.ID, 10), seatOf(c, m.To), iconGlyph(icHandoff, th.MutedForeground), th.MutedForeground, text, m.Text)
	case api.MessagePaused:
		return u.threadEvent(gtx, th, strconv.FormatInt(m.ID, 10), "", iconGlyph(icPaused, th.MutedForeground), th.MutedForeground, i18n.T("bots.channels.paused"), "")
	case api.MessageWorked:
		sv, _ := u.model.sessionViewOf(m.Author)
		mark := func(gtx C) D { return providerGlyph(gtx, th, sessionKind(&sv), ui.Space(3.5), markPixel) }
		text := i18n.T("bots.channels.worked", i18n.Args{"name": m.AuthorLabel, "duration": formatAge(time.Duration(m.Seconds) * time.Second)})
		return u.threadEvent(gtx, th, strconv.FormatInt(m.ID, 10), seatOf(c, m.Author), mark, th.MutedForeground, text, "")
	}
	stamp := time.Unix(m.At, 0).Format("15:04")
	key := strconv.FormatInt(m.ID, 10)
	if m.Author == "" {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return chatBalloon(gtx, th, func(gtx C) D { return u.channels.md.Layout(gtx, th.On(th.Accent), key, m.Text, nil) })
			}),
			ui.VGap(1.5),
			layout.Rigid(func(gtx C) D { return layout.E.Layout(gtx, th.Text(ui.TextXS, stamp).Muted().Layout) }),
		)
	}
	sv, _ := u.model.sessionViewOf(m.Author)
	// An avatar holds still: a thread of moving characters reads as noise.
	still := sv
	still.status, still.paused, still.quietAt, still.idled = "", false, time.Time{}, false
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			d := memberAvatar(gtx, th, sv.look, still, gtx.Now)
			d.Size.X = gtx.Dp(channelMarkColumn)
			return d
		}),
		layout.Flexed(1, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(th.Text(ui.TextSM, m.AuthorLabel).Weight(font.SemiBold).Layout),
						ui.Gap(1.5),
						layout.Rigid(th.Text(ui.TextXS, sv.role).Muted().Layout),
						ui.Gap(1.5),
						layout.Rigid(func(gtx C) D {
							if sv.look == "" {
								return D{}
							}
							d := providerGlyph(gtx, th, sessionKind(&sv), ui.Space(3.5), markPixel)
							d.Size.X += gtx.Dp(ui.Space(1.5))
							return d
						}),
						layout.Rigid(th.Text(ui.TextXS, stamp).Muted().Layout),
					)
				}),
				ui.VGap(1),
				layout.Rigid(func(gtx C) D { return u.channels.md.Layout(gtx, th, key, m.Text, nil) }),
			)
		}),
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
			layout.Rigid(layout.Spacer{Width: channelMarkColumn}.Layout),
			layout.Rigid(glyph),
			ui.Gap(2),
			layout.Rigid(th.Text(ui.TextXS, text).In(tone).Layout),
			ui.Gap(2),
			layout.Flexed(1, th.Text(ui.TextXS, firstLine(detail)).Weight(font.Medium).Truncated().Layout),
		}
		if alive {
			fg := th.MutedForeground
			if open.Hovered() {
				fg = th.Foreground
			}
			row = append(row, layout.Rigid(func(gtx C) D { return icChannelChevr.Layout(gtx, ui.Space(3.5), fg) }))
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

func memberLabel(c api.Channel, id string) string {
	for _, m := range c.Members {
		if m.SessionID == id {
			return m.Label
		}
	}
	return id
}

func (s *channelsScreen) submit(gtx C, ctx context.Context, client *backend.Client, id string, notify func(ui.Toast)) {
	sent := s.send.Clicked(gtx)
	for {
		ev, ok := s.composer.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			sent = true
		}
	}
	text := strings.TrimSpace(s.composer.Text())
	if !sent || text == "" {
		return
	}
	s.composer.SetText("")
	go func() {
		if err := client.PostChannel(ctx, id, text); err != nil {
			notify(ui.Toast{Variant: ui.ToastError, Title: i18n.T("bots.failed"), Description: backend.ErrorText(err)})
		}
	}()
}

// composerBox is the channel's message box: the text over Send.
func (s *channelsScreen) composerBox(gtx C, th *ui.Theme, c api.Channel) D {
	send := th.Button(&s.send, "")
	send.Icon, send.Variant, send.Size, send.Disabled = icChannelSend, ui.VariantOutline, ui.SizeIconSM, strings.TrimSpace(s.composer.Text()) == ""
	area := th.InputGroupTextarea(&s.composer, i18n.T("bots.channels.composer", i18n.Args{"name": c.Name}))
	area.End = ui.InputGroupAddon{Items: []layout.Widget{send.Layout}, Button: true}
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(channelComposerH))
	gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
	return area.Layout(gtx)
}
