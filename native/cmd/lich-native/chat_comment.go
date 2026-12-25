package main

import (
	"image"
	"regexp"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/op"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// Text selected in a message offers Comment over it, which opens a box to
// write what to say of it. The comment then waits over the composer's text, to
// go with others, or is sent at once, alone. It goes under its passage's lines
// as a Markdown blockquote, plain text every provider takes as it is.

// chatRemark is a passage of the conversation and what the person says of it,
// "" for a plain quote.
type chatRemark struct {
	at   markdown.Passage
	text string
}

// chatComment is a remark in the composer, or on its way there.
type chatComment struct {
	chatRemark
	// unsaved is what the box held when it shut without adding, nil for
	// nothing but text.
	unsaved *string

	open, remove ui.Clickable
	removeTip    ui.Tooltip
}

// commentFence opens a code block: its indent and its run of marks. A run of
// backticks with one more after it on the line is inline code.
var commentFence = regexp.MustCompile("^(\\s*)(`{3,}|~{3,})([^`]*)$")

// fenceClosed is text with the code block it leaves open closed, or what
// follows it in the message would read as code.
func fenceClosed(text string) string {
	indent, open := "", ""
	for line := range strings.SplitSeq(text, "\n") {
		m := commentFence.FindStringSubmatch(line)
		switch {
		case m == nil:
		case open == "":
			indent, open = m[1], m[2]
		case strings.HasPrefix(m[2], open) && strings.TrimSpace(m[3]) == "":
			open = ""
		}
	}
	if open == "" {
		return text
	}
	return text + "\n" + indent + open
}

// commentedText is the message sent for comments over typed: each passage's
// lines behind "> " with its comment under it, then typed, under a rule when a
// comment has words, so the last one is not read as part of it.
func commentedText(comments []chatRemark, typed string) string {
	var parts []string
	for _, c := range comments {
		lines := strings.Split(c.at.Text, "\n")
		for i, line := range lines {
			lines[i] = strings.TrimRight("> "+line, " ")
		}
		parts = append(parts, strings.Join(lines, "\n"))
		if c.text != "" {
			parts = append(parts, fenceClosed(c.text))
		}
	}
	if typed != "" {
		if commented(comments) {
			parts = append(parts, "---")
		}
		parts = append(parts, typed)
	}
	return strings.Join(parts, "\n\n")
}

// commented is whether any of comments has words.
func commented(comments []chatRemark) bool {
	return slices.ContainsFunc(comments, func(c chatRemark) bool { return c.text != "" })
}

// remarks is what the composer's comments say.
func (p *chatPane) remarks() []chatRemark {
	var out []chatRemark
	for _, c := range p.comments {
		out = append(out, c.chatRemark)
	}
	return out
}

// asComments is remarks as the composer holds them.
func asComments(remarks []chatRemark) []*chatComment {
	var out []*chatComment
	for _, r := range remarks {
		out = append(out, &chatComment{chatRemark: r})
	}
	return out
}

// chatCommentBox is the box over the passage its comment is about.
type chatCommentBox struct {
	commentBox
	comment *chatComment
	// from and to are laid at the passage's ends, anchor where they were last
	// seen, waited the frames gone by before they were, and seen how the
	// messages stood then.
	from, to struct{ _ byte }
	anchor   image.Rectangle
	waited   int
	seen     commentSeen
}

// commentOn opens the box on passage at, with what was written of it before.
func (p *chatPane) commentOn(at markdown.Passage) {
	at.Text = strings.TrimSpace(at.Text)
	if at.Text == "" {
		return
	}
	p.leaveBox()
	for _, c := range slices.Concat(p.comments, p.unadded) {
		if c.at.Same(at) {
			p.openComment(c)
			return
		}
	}
	p.openComment(&chatComment{at: at})
}

func (p *chatPane) openComment(c *chatComment) {
	text := c.text
	if c.unsaved != nil {
		text = *c.unsaved
	}
	b := &chatCommentBox{comment: c}
	b.start(text, i18n.T("chat.comment.placeholder"), i18n.T("chat.comment.attach"))
	p.commentBox = b
}

// shutComment closes the box, keeping what was not added for the next time it
// opens on the passage.
func (p *chatPane) shutComment() {
	if p.commentBox == nil {
		return
	}
	c, text := p.commentBox.comment, p.commentBox.editor.Text()
	p.dropUnadded(c)
	c.unsaved = nil
	if text != c.text {
		c.unsaved = &text
		if strings.TrimSpace(text) != "" && !slices.Contains(p.comments, c) {
			p.unadded = append(p.unadded, c)
		}
	}
	p.commentBox = nil
}

// saveEdit closes the box on a comment the composer holds, its words the
// comment's, and reports whether it was open on one.
func (p *chatPane) saveEdit() bool {
	if p.commentBox == nil || !slices.Contains(p.comments, p.commentBox.comment) {
		return false
	}
	p.settleComment()
	return true
}

// leaveBox closes the box for something else: an edit is saved, a comment never
// added keeps its words for its passage.
func (p *chatPane) leaveBox() {
	if !p.saveEdit() {
		p.shutComment()
	}
}

// keepUnsaved sets aside what Escape left unsaved of the composer's comments,
// about to go, for the next time their passages are commented.
func (p *chatPane) keepUnsaved() {
	for _, c := range p.comments {
		p.dropUnadded(c)
		if c.unsaved != nil && strings.TrimSpace(*c.unsaved) != "" {
			p.unadded = append(p.unadded, &chatComment{at: c.at, unsaved: c.unsaved})
		}
	}
}

func (p *chatPane) dropUnadded(c *chatComment) {
	p.unadded = slices.DeleteFunc(p.unadded, func(o *chatComment) bool { return o.at.Same(c.at) })
}

func (p *chatPane) dropComment(c *chatComment) {
	p.comments = slices.DeleteFunc(p.comments, func(o *chatComment) bool { return o == c })
}

// settleComment closes the box with its words as the comment's text.
func (p *chatPane) settleComment() *chatComment {
	c := p.commentBox.comment
	c.text, c.unsaved = p.commentBox.words(), nil
	p.dropUnadded(c)
	p.commentBox = nil
	return c
}

// addComment puts the box's comment over the composer's text, where it stood
// when it was there already.
func (p *chatPane) addComment() {
	if c := p.settleComment(); !slices.Contains(p.comments, c) {
		p.comments = append(p.comments, c)
		p.commentList.ScrollTo(len(p.comments) - 1)
	}
}

// commentActs runs what was done in the box and the comments' clicks before
// they are drawn, and answers the comment to send at once, alone.
func (p *chatPane) commentActs(gtx C, overlays *ui.OverlayCount) (m chatMessage, send bool) {
	if p.commentBox != nil {
		m, send = p.boxAct(gtx, p.commentBox.acts(gtx, overlays))
	}
	for _, c := range slices.Clone(p.comments) {
		switch {
		case c.remove.Clicked(gtx):
			p.dropComment(c)
		case c.open.Clicked(gtx):
			p.leaveBox()
			p.openComment(c)
		}
	}
	return m, send
}

func (p *chatPane) boxAct(gtx C, act commentAct) (chatMessage, bool) {
	switch act {
	case commentLeft:
		p.leaveBox()
	case commentShut:
		p.shutComment()
		p.leaveComment(gtx)
	case commentAdd:
		p.addComment()
		p.leaveComment(gtx)
	case commentSend:
		c := p.settleComment()
		p.dropComment(c)
		p.leaveComment(gtx)
		sent := []chatRemark{c.chatRemark}
		return chatMessage{text: commentedText(sent, ""), comments: sent}, true
	}
	return chatMessage{}, false
}

// leaveComment hands the keyboard back to the composer.
func (p *chatPane) leaveComment(gtx C) {
	gtx.Execute(key.FocusCmd{Tag: &p.editor})
	gtx.Execute(op.InvalidateCmd{})
}

// focusComment gives the box the keyboard, and reports whether it is open.
func (p *chatPane) focusComment(gtx C) bool {
	if p.commentBox == nil {
		return false
	}
	if !gtx.Focused(&p.commentBox.editor) {
		gtx.Execute(key.FocusCmd{Tag: &p.commentBox.editor})
	}
	return true
}

// marks are p's commented passages, drawn marked in the messages: a click on
// one opens its comment, and the open one reads as selected.
func (p *chatPane) marks() *markdown.Marks {
	if len(p.comments) == 0 && p.commentBox == nil {
		return nil
	}
	shown := slices.Clone(p.comments)
	m := &markdown.Marks{Active: -1}
	if b := p.commentBox; b != nil {
		if m.Active = slices.Index(shown, b.comment); m.Active < 0 {
			m.Active, shown = len(shown), append(shown, b.comment)
		}
		m.From, m.To = &b.from, &b.to
	}
	for _, c := range shown {
		m.Passages = append(m.Passages, c.at)
	}
	m.Open = func(i int) {
		p.leaveBox()
		p.openComment(shown[i])
	}
	return m
}

// sendComment sends m, one comment, past what the composer holds: into the
// turn running, as the queue's Send now does, or as a message of its own.
func (u *window) sendComment(gtx C, p *chatPane, id string, working bool, m chatMessage) {
	if u.model.chat.isRunning(id) {
		u.steerChat(id, m)
		p.toEnd(gtx.Now)
		return
	}
	u.holdChat(p, id, m)
	u.sent(gtx, p, id, working)
}
