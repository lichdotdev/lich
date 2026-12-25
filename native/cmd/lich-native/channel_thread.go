package main

import (
	"cmp"
	"context"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// A channel's thread and composer are a chat's: the same pane state, cards,
// comments, history, # list, copy, paths and images, drawn by the chat's own
// code. What a channel has no use for (the slash list, the model, the queue)
// is never laid out.

// pane is channel id's thread and composer, kept while the window lives.
func (s *channelsScreen) pane(id string) *chatPane {
	p, ok := s.panes[id]
	if !ok {
		p = newChatPane()
		p.list.ScrollToEnd = true
		s.panes[id] = p
	}
	return p
}

// linksOf is member's state in channel id that its answers' paths and images
// are read against: its checkout's listing and its artifact folder.
func (s *channelsScreen) linksOf(id, member string) *chatPane {
	k := id + "/" + member
	p, ok := s.links[k]
	if !ok {
		p = newChatPane()
		s.links[k] = p
	}
	return p
}

// channelActs runs the composer of channel c before it is drawn: a message
// handed back, the cards a drop or a paste brought, the "+", the comments, the
// Ctrl+R search, the @ and # lists, ↑/↓ through what the person sent, and Send.
func (u *window) channelActs(gtx C, p *chatPane, c api.Channel, msgs []api.ChannelMessage) {
	p.mu.Lock()
	if !p.unsent.empty() {
		p.restore(p.unsent)
		p.undo.Reset()
	}
	p.unsent = chatMessage{}
	p.mu.Unlock()
	p.md.SelectionKeys(gtx)
	files, landing := u.chats.takeAttached(c.ID)
	p.attached, p.landing = addFiles(p.attached, files), landing
	p.dragging = u.drop.hinting(c.ID) || *flagDropHint
	if p.attachPick.Clicked(gtx) {
		go u.attachToChannel(c.ID)
	}
	p.cardActs(gtx)
	if m, ok := p.commentActs(gtx, u.theme.Overlays); ok {
		u.postMessage(gtx, p, c.ID, m)
	}
	if !u.theme.Overlays.Open() {
		p.focusComment(gtx)
	}
	sent := personSent(msgs)
	submit := p.search.acts(gtx, &p.editor, sent, u.theme.Overlays)
	p.refPick.blocked = p.search.open
	p.mention.blocked = p.search.open
	if !p.refPick.blocked {
		p.mention.act(gtx, &p.editor, u.theme.Overlays)
		p.refPick.act(gtx, &p.editor, u.theme.Overlays)
	}
	u.channelFiles(p, c, len(msgs))
	if !p.search.open {
		walkSent(gtx, p, sent)
	}
	u.pasteKeys(gtx, p, c.ID)
	p.undo.Handle(gtx, &p.editor)
	for {
		ev, ok := p.editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			submit = true
		}
	}
	if p.send.Clicked(gtx) && !p.search.open {
		submit = true
	}
	if submit {
		u.postChannel(gtx, p, c.ID)
	}
	p.draftBack()
}

// walkSent runs ↑ and ↓ in the composer through the person's messages, as a
// chat's composer walks the ones sent there.
func walkSent(gtx C, p *chatPane, sent []string) {
	filters := p.history.filters(&p.editor, sent, false)
	if len(filters) == 0 {
		return
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		e, isKey := ev.(key.Event)
		if !isKey || e.State != key.Press {
			continue
		}
		if e.Name == key.NameUpArrow {
			p.history.back(&p.editor, sent)
		} else {
			p.history.forward(&p.editor, sent)
		}
	}
}

// personSent is the person's messages in msgs, newest first, as the history
// walks them.
func personSent(msgs []api.ChannelMessage) []string {
	var sent []string
	for _, m := range slices.Backward(msgs) {
		if m.Author == "" && m.Kind == api.MessagePost && strings.TrimSpace(m.Text) != "" {
			sent = append(sent, m.Text)
		}
	}
	return sent
}

// postChannel sends the composer's message to channel id.
func (u *window) postChannel(gtx C, p *chatPane, id string) {
	m := p.composed()
	if m.empty() {
		return
	}
	p.clearComposer()
	u.postMessage(gtx, p, id, m)
}

// postMessage sends m to channel id; one the backend refuses goes back into
// the composer.
func (u *window) postMessage(gtx C, p *chatPane, id string, m chatMessage) {
	p.toEnd(gtx.Now)
	client := u.client.For(id)
	go func() {
		if err := client.PostChannel(u.ctx, id, m.text, m.files); err != nil {
			p.mu.Lock()
			p.unsent = m
			p.mu.Unlock()
			u.toaster.Show(ui.Toast{ID: "bots.failed:" + backend.ErrorText(err), Variant: ui.ToastError, Title: i18n.T("bots.failed"), Description: backend.ErrorText(err)})
			u.model.invalidate()
		}
	}()
}

// channelMentions draws a member of c called with @ as its face and name: a
// bot's look, or a plain session's provider mark in the same box.
func (u *window) channelMentions(c api.Channel) *markdown.Mentions {
	names := make([]string, len(c.Members))
	for i, m := range c.Members {
		names[i] = m.Label
	}
	return &markdown.Mentions{Names: names, Face: func(gtx C, th *ui.Theme, name string, side unit.Dp) {
		i := slices.IndexFunc(c.Members, func(m api.ChannelMember) bool { return strings.EqualFold(m.Label, name) })
		if i < 0 {
			return
		}
		sv := u.model.authorView(c.Members[i].SessionID)
		if sv.look != "" {
			drawLook(gtx, sv.look, botPose{name: poseIdle, still: true}, side)
			return
		}
		gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(side), gtx.Dp(side)))
		layout.Center.Layout(gtx, func(gtx C) D { return providerGlyph(gtx, th, sessionKind(&sv), ui.Space(3.5), markPixel) })
	}}
}

// attachToChannel picks a file and uploads it to channel id's folder: the
// channel's members read the copy, whatever their sandbox.
func (u *window) attachToChannel(id string) {
	a, err := attachToChannelFolder(u.ctx, u.client, id)
	if err != nil {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: backend.ErrorText(err)})
		return
	}
	if a.Path != "" {
		u.chats.attachIn(id, []backend.Attachment{a})
		u.model.invalidate()
	}
}

// channelComposer is the channel's message box, the chat's: cards and comments
// over the text, "+" and Send under it, the @ and # lists over it.
func (u *window) channelComposer(gtx C, th *ui.Theme, p *chatPane, c api.Channel) D {
	on := th.On(composerFill(th, false))
	ta := composerField(on, p, i18n.T("bots.channels.composer", i18n.Args{"name": c.Name}))
	m := op.Record(gtx.Ops)
	head := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return p.composerDraft(gtx, on) }),
		layout.Rigid(func(gtx C) D { return u.composerStrip(gtx, th, p) }),
		layout.Rigid(func(gtx C) D { return u.composerComments(gtx, th, p) }),
	)
	headCall := m.Stop()
	ta.MaxHeight += gtx.Metric.PxToDp(head.Size.Y)
	ta.Head = func(gtx C) D {
		headCall.Add(gtx.Ops)
		return head
	}
	ta.Foot = u.chatChips(on, p, sessionView{ID: c.ID}, false, chatFooter{})
	d := drawComposerBox(gtx, th, p, ta, false)
	gtx.Constraints.Max.X = d.Size.X
	checkout := u.model.projectPath(c.ProjectID)
	files, _, _ := p.files.get()
	p.mention.refresh(gtx, &p.editor, files, u.mentionMembers(c), u.theme.Overlays)
	p.mention.layout(gtx, th, p.slashRoom-d.Size.Y-gtx.Dp(2*chatComposerGap))
	p.refPick.refresh(gtx, &p.editor, func() []api.Ref { refs, _ := u.model.refs.latest(checkout); return refs }, u.theme.Overlays)
	p.refPick.layout(gtx, th, p.slashRoom-d.Size.Y-gtx.Dp(2*chatComposerGap))
	return d
}

// channelFiles reads the listing of c's checkout for the @ list, again as
// the thread grows, since a turn writes the files the person then names.
func (u *window) channelFiles(p *chatPane, c api.Channel, items int) {
	if p.files.invalidate == nil {
		p.files.invalidate = u.model.invalidate
	}
	checkout := u.model.projectPath(c.ProjectID)
	key := ""
	if checkout != "" {
		key = checkout + " " + strconv.Itoa(items)
	}
	p.files.want(key, checkout, func(ctx context.Context) (*chatFiles, error) { return readChatFiles(ctx, u.client, checkout) })
}

// channelPersonLine is the person's message: its cards over its balloon at
// the right, the time under it, the copy button on hover.
func (u *window) channelPersonLine(gtx C, th *ui.Theme, p *chatPane, m api.ChannelMessage, upTo func() string) D {
	key := channelKey(m)
	cp := p.copyOf(key)
	stamp := channelStamp(th, time.Unix(m.At, 0).Format("15:04"))
	return u.messageMenu(gtx, th, p, cp, upTo, "user:"+key, m.Text, nil, func(gtx C) D {
		return cp.hover(gtx, func(gtx C, over bool) D {
			p.source = pictureSource{md: "user:" + key, files: m.Files, filesFirst: true}
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return u.sentCards(gtx, th, p, key, m.Files) }),
				layout.Rigid(func(gtx C) D {
					if m.Text == "" {
						return D{}
					}
					return u.chatUser(gtx, th, p, key, m.Text)
				}),
				ui.VGap(1),
				layout.Rigid(func(gtx C) D {
					return layout.E.Layout(gtx, func(gtx C) D { return u.chatStampRow(gtx, th, cp, m.Text, stamp, over, true) })
				}),
			)
		})
	})
}

// channelAnswer is a member's text as the chat draws an answer: its paths
// open on a click and show the images they name, its #numbers are the
// issues they name, and a selection offers Comment. n is how long the thread is,
// which reads the checkout's listing again as it grows.
func (u *window) channelAnswer(gtx C, th *ui.Theme, c api.Channel, p *chatPane, sv sessionView, key, text string, n int) D {
	if sv.path == "" {
		sv.path = u.model.projectPath(c.ProjectID)
	}
	notify := func(t ui.Toast) { u.toaster.Show(t) }
	linked := u.channels.linksOf(c.ID, sv.ID)
	open := func(url string) { u.openChatLink(sv.ID, notify, url) }
	links := markdown.Links{
		Open:     open,
		Menu:     u.urlMenu(open),
		Root:     &u.root,
		Paths:    u.chatPaths(linked, sv, n),
		Refs:     u.chatRefs(th, sv.path),
		Mentions: p.mentions,
		Comment:  u.commentButton(p, th, gtx.Metric),
		Marks:    p.marks(),
	}
	// The paths' pictures are drawn with linked, the message's markdown is p's.
	p.source.links, p.source.cache, p.source.md = linked, p.md, key
	linked.source = p.source
	return p.md.LayoutLinksWindow(gtx, th, key, text, links, p.window)
}

func channelKey(m api.ChannelMessage) string { return strconv.FormatInt(m.ID, 10) }

// channelWorking is whether a member of c is at work in it, which the jump
// pill names as new activity.
func (u *window) channelWorking(c api.Channel) bool {
	return slices.ContainsFunc(c.Members, func(m api.ChannelMember) bool {
		sv, ok := u.model.sessionViewOf(cmp.Or(m.Seat, m.SessionID))
		return ok && sv.status == statusBusy
	})
}

// channelMarkdown is the thread up to and with the last of msgs as Markdown,
// each message under its author's name, as a chat's copy is.
func channelMarkdown(msgs []api.ChannelMessage) string {
	var blocks []string
	for _, m := range msgs {
		if m.Kind != api.MessagePost && m.Kind != api.MessageHandoff {
			continue
		}
		said := userMessageMarkdown(backend.ChatItem{Text: m.Text, Files: m.Files})
		who := cmp.Or(m.AuthorLabel, i18n.T("chat.copy.you"))
		blocks = append(blocks, "## "+who, said)
	}
	return strings.Join(blocks, "\n\n")
}

func attachToChannelFolder(ctx context.Context, c *backend.Client, id string) (backend.Attachment, error) {
	path, err := c.PickFile(ctx, i18n.T("footer.attach.pickTitle"))
	if err != nil || path == "" {
		return backend.Attachment{}, err
	}
	return uploadDropped(ctx, c, dropTarget{sessionID: id, upload: uploadToChannel}, path)
}
