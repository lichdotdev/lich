package main

import (
	"cmp"
	"image"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// A reply draws the message it answers over its text, read from the original
// by the backend, and a click takes the thread to it.

// quoteRule is the strength of a quote's bar, the one of a quote in the
// person's message (ui/markdown messageEdge).
const quoteRule = 0.1

// quoteExcerptRunes is where the backend cuts a quote's markdown, with no mark
// (internal/store previewRunes). Long addresses can leave that reading shorter
// than two lines, so the window marks the cut itself.
const quoteExcerptRunes = 1000

// quote is the message m answers, or nothing for one of its own. msgs is the
// thread up to m, which holds the original unless an older page does.
func (u *window) quote(gtx C, th *ui.Theme, c api.Channel, msgs []api.ChannelMessage, m api.ChannelMessage) D {
	q := m.ReplyTo
	if q == nil {
		return D{}
	}
	// Ids only grow, so one missing from the stretch read is gone for good.
	gone := u.model.channels.isLost(q.ID) || q.ID > msgs[0].ID && !threadHolds(msgs, q.ID)
	click := clickable(u.channels.opens, "quote:"+strconv.FormatInt(m.ID, 10))
	if click.Clicked(gtx) && !gone {
		u.quotedClick(c.ID, q.ID)
		gtx.Execute(op.InvalidateCmd{})
	}
	author := cmp.Or(q.AuthorLabel, i18n.T("chat.copy.you"))
	text := u.model.channels.quoteText(q.Text)
	if utf8.RuneCountInString(q.Text) >= quoteExcerptRunes {
		text += "…"
	}
	line := func(gtx C) D { return quoteLines(gtx, th, author, text) }
	return layout.Inset{Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
		if gone {
			return line(gtx)
		}
		return click.Layout(gtx, line)
	})
}

// quoteLines is the author in bold and the text after it, two lines at most,
// beside a bar.
func quoteLines(gtx C, th *ui.Theme, author, text string) D {
	indent := gtx.Dp(markdown.MessageQuoteBar + markdown.MessageQuoteInset)
	inner := gtx
	inner.Constraints = layout.Constraints{Max: image.Pt(max(gtx.Constraints.Max.X-indent, 0), gtx.Constraints.Max.Y)}
	off := op.Offset(image.Pt(indent, 0)).Push(gtx.Ops)
	name := th.Text(ui.TextSM, author+": ").Weight(font.SemiBold).Muted()
	d := name.Layout(inner)
	body := []rune(strings.Join(strings.Fields(text), " "))
	room := inner
	room.Constraints.Max.X = max(inner.Constraints.Max.X-d.Size.X, 0)
	first := quoteBreak(room, th, body)
	at := op.Offset(image.Pt(d.Size.X, 0)).Push(gtx.Ops)
	head := th.Text(ui.TextSM, string(body[:first])).Muted().Layout(room)
	at.Pop()
	size := image.Pt(d.Size.X+head.Size.X, d.Size.Y)
	if rest := strings.TrimSpace(string(body[first:])); rest != "" {
		under := op.Offset(image.Pt(0, size.Y)).Push(gtx.Ops)
		tail := th.Text(ui.TextSM, rest).Muted().Layout(inner)
		under.Pop()
		size = image.Pt(max(size.X, tail.Size.X), size.Y+tail.Size.Y)
	}
	off.Pop()
	size.X += indent
	paint.FillShape(gtx.Ops, th.Over(ui.Alpha(th.Foreground, quoteRule)), clip.Rect{Max: image.Pt(gtx.Dp(markdown.MessageQuoteBar), size.Y)}.Op())
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	semantic.LabelOp(author + ": " + text).Add(gtx.Ops)
	return D{Size: size}
}

// quoteBreak is how many runes of body the quote's first line takes, in gtx:
// what fits, back to the last space when that ends inside a word.
func quoteBreak(gtx C, th *ui.Theme, body []rune) int {
	label := th.Text(ui.TextSM, string(body))
	probe := op.Record(gtx.Ops)
	_, info := widget.Label{MaxLines: 1, Truncator: "\u200b"}.LayoutDetailed(gtx, th.Shaper, label.Font, label.Size, label.Text, op.CallOp{})
	probe.Stop()
	fits := len(body) - info.Truncated
	if info.Truncated == 0 || body[fits] == ' ' {
		return fits
	}
	for i := fits; i > 0; i-- {
		if body[i-1] == ' ' {
			return i
		}
	}
	return fits
}

func threadHolds(msgs []api.ChannelMessage, id int64) bool {
	return slices.ContainsFunc(msgs, func(m api.ChannelMessage) bool { return m.ID == id })
}

// quotedClick takes channel id's thread to message msg; goToQuoted reads back
// to it.
func (u *window) quotedClick(id string, msg int64) {
	u.model.channels.retry(id)
	u.channels.quoted[id] = msg
	if thread, _ := u.model.channels.thread(id); len(thread) > 0 && msg < thread[0].ID {
		u.readOlder(id, thread[0].ID)
	}
}

// goToQuoted puts the row of a clicked quote's original at the thread's top,
// reading the pages older than what is loaded until one holds it.
func (u *window) goToQuoted(c api.Channel, p *chatPane, msgs []api.ChannelMessage, rows []bubbleTurn) {
	id, ok := u.channels.quoted[c.ID]
	if !ok {
		return
	}
	// A jump asked for wins over the line a channel with news opens at.
	u.channels.news.opening = false
	if len(msgs) > 0 && id < msgs[0].ID {
		switch older := u.model.channels.olderState(c.ID); {
		case older.failed:
			delete(u.channels.quoted, c.ID)
		case older.first:
			// a page can land after this frame took msgs: the next one holds it
			if t, _ := u.model.channels.thread(c.ID); len(t) > 0 && t[0].ID == msgs[0].ID {
				u.model.channels.lose(id)
				delete(u.channels.quoted, c.ID)
			}
		default:
			u.readOlder(c.ID, msgs[0].ID)
		}
		return
	}
	n := slices.IndexFunc(rows, func(r bubbleTurn) bool { return msgs[r.i].ID == id })
	if n < 0 {
		// a message the thread should hold and does not is gone
		if len(msgs) > 0 && !threadHolds(msgs, id) {
			u.model.channels.lose(id)
			delete(u.channels.quoted, c.ID)
		}
		return
	}
	delete(u.channels.quoted, c.ID)
	// the thread's first item is the room over its rows
	p.list.Position = layout.Position{BeforeEnd: true, First: n + 1}
}
