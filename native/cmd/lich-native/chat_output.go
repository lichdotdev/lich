package main

import (
	"image"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// chatFailedLines is how many of a failed call's last lines, where the error
// is, stand before Show more.
const chatFailedLines = 8

var (
	// chatOutputIndent starts a call's well on the column of its verb.
	chatOutputIndent = ui.Space(5.5)
	// chatCopyRoom is what a well's text leaves the copy button at its right.
	chatCopyRoom = ui.Space(6)
)

// outputLine is a line of a call's output as it is drawn: note marks where the
// middle was not kept, end a line that came after it.
type outputLine struct {
	text      string
	note, end bool
}

func outputLines(t *backend.ChatToolCall) []outputLine {
	var lines []outputLine
	add := func(text string, end bool) {
		if text = strings.Trim(text, "\n"); text == "" {
			return
		}
		for line := range strings.SplitSeq(text, "\n") {
			lines = append(lines, outputLine{text: expandTabs(line), end: end})
		}
	}
	add(t.Output, false)
	if t.OutputEnd != "" {
		lines = append(lines, outputLine{text: i18n.T("chat.view.outputCut"), note: true})
		add(t.OutputEnd, true)
	}
	return lines
}

// lastOutput is the end of lines holding n of the output's, and how many of
// its lines stand before that.
func lastOutput(lines []outputLine, n int) ([]outputLine, int) {
	from := len(lines)
	for ; from > 0 && n > 0; from-- {
		if !lines[from-1].note {
			n--
		}
	}
	hidden := 0
	for _, l := range lines[:from] {
		if !l.note {
			hidden++
		}
	}
	if hidden == 0 {
		return lines, 0
	}
	return lines[from:], hidden
}

// callFile is the file a call read, as the chat names it, "" for a call whose
// target is not one path.
func callFile(t *backend.ChatToolCall, checkout string) string {
	if kindOf(t.Name) != callRead || t.Title == "" || strings.ContainsAny(t.Title, " \n") {
		return ""
	}
	return editPath(t, checkout)
}

// callRowVerb is callVerb, saying a failed call failed where its target tells
// what it was; a lich tool's and an unknown tool's verb is all that names it.
func callRowVerb(t *backend.ChatToolCall, running bool) string {
	if k := kindOf(t.Name); t.State == api.ToolFailed && k != callLich && k != callOther {
		return i18n.T("chat.view.call.failed")
	}
	return callVerb(t, running)
}

// chatCall is a call's row and its output in a well under it, opened by a
// click on the row and standing by itself where the call failed. A call with
// no output does not open, and one lich made a card of says so on its row.
func (u *window) chatCall(gtx C, th *ui.Theme, p *chatPane, sv sessionView, it backend.ChatItem, live bool, opened *chatOpened, verbW int) D {
	t := it.Tool
	if t == nil || t.Diff != "" {
		return chatTool(gtx, th, sv.Kind, it, live, opened, verbW)
	}
	var row chatOpened
	if opened != nil {
		row = *opened
	}
	vetoed := row.links != nil
	var lines []outputLine
	if !vetoed {
		lines = outputLines(t)
	}
	f := p.fold("call:" + it.ID)
	failed := t.State == api.ToolFailed && !vetoed
	if f.turned.IsZero() {
		f.open = failed
	}
	if file := callFile(t, sv.path); file != "" && row.target == nil {
		row.target = u.chatCallFile(th, p, it.ID, file, live && callRunning(it))
	}
	if len(lines) > 0 {
		if f.click.Clicked(gtx) {
			f.open, f.turned = !f.open, gtx.Now
			p.holdStill(gtx)
		}
		row.chevron = chatCallChevron(th, f)
	}
	line := func(gtx C) D { return chatTool(gtx, th, sv.Kind, it, live, &row, verbW) }
	if len(lines) == 0 {
		return line(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return chatCallRow(gtx, th, &f.click, line) }),
		layout.Rigid(func(gtx C) D {
			return u.chatCallOutput(gtx, th, p, it.ID, f, lines, failed)
		}),
	)
}

// chatCallOutput is the well under call id's row, while f holds it open.
func (u *window) chatCallOutput(gtx C, th *ui.Theme, p *chatPane, id string, f *chatFold, lines []outputLine, failed bool) D {
	if f.shut(gtx.Now) {
		return f.body.Layout(gtx, false, chatNothing)
	}
	return f.body.Layout(gtx, f.open, func(gtx C) D {
		return layout.Inset{Left: chatOutputIndent, Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
			return u.chatOutput(gtx, th.On(th.Background), p, id, lines, failed)
		})
	})
}

// chatCallRow is line over the area that opens it, filled under the pointer
// or the keyboard. The area is the line's sibling, not its parent: a press on
// the file or the pill the line holds is theirs alone.
func chatCallRow(gtx C, th *ui.Theme, click *ui.Clickable, line layout.Widget) D {
	m := op.Record(gtx.Ops)
	d := line(gtx)
	call := m.Stop()
	bleed := gtx.Dp(chatEditBleed)
	off := op.Offset(image.Pt(-bleed, 0)).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(d.Size.X+2*bleed, d.Size.Y))
	click.Layout(g, func(gtx C) D {
		if click.Hovered() || click.Focused(gtx) {
			ui.Fill(gtx, th.Over(ui.Alpha(th.Accent, chatEditHover)), ui.RadiusLG)
		}
		return D{Size: gtx.Constraints.Min}
	})
	off.Pop()
	call.Add(gtx.Ops)
	return d
}

// chatCallChevron follows an openable call's target, seen under the pointer,
// the keyboard and while opened by hand. It keeps its room, so the target is cut alike.
func chatCallChevron(th *ui.Theme, f *chatFold) layout.Widget {
	return func(gtx C) D {
		size := gtx.Dp(ui.Space(3))
		var ic *icons.Icon
		switch {
		// a failed call stands open by itself, which the mark does not say
		case !f.click.Hovered() && !f.click.Focused(gtx) && (!f.open || f.turned.IsZero()):
			return D{Size: image.Pt(size, size)}
		case f.open:
			ic = icChatOpen
		default:
			ic = icChatClosed
		}
		return ic.Layout(gtx, ui.Space(3), th.MutedForeground)
	}
}

// chatCallFile is a read file as a call's target: its icon and name, which a
// click opens where the checkout holds it, and its folder muted.
func (u *window) chatCallFile(th *ui.Theme, p *chatPane, id, file string, running bool) layout.Widget {
	return func(gtx C) D {
		name, folder := th.Text(ui.TextXS, "").Weight(font.Medium), th.Text(ui.TextXS, "").Muted()
		if running {
			name, folder = name.Muted().Shimmer(), folder.Shimmer()
		}
		if p.paths == nil || !p.paths.Link(file) {
			return chatFileName(gtx, th, file, name, folder)
		}
		click := p.note("file:" + id)
		if click.Clicked(gtx) {
			p.paths.Open(file)
		}
		return chatFileName(gtx, th, file, name, folder, click)
	}
}

// chatFileName is file as the chat names one: its icon and name, in name's
// style, then its folder in folder's, cut first. click, given, takes the icon
// and name.
func chatFileName(gtx C, th *ui.Theme, file string, name, folder ui.LabelStyle, click ...*ui.Clickable) D {
	dir, base := splitPath(file)
	name.Text, folder.Text = base, dir
	named := func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(th.FileIcon(file, ui.Space(3.5)).Layout),
			ui.Gap(1.5),
			layout.Rigid(name.Layout),
		)
	}
	if len(click) > 0 {
		plain := named
		named = func(gtx C) D { return click[0].Layout(gtx, plain) }
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(named),
		ui.Gap(1.5),
		layout.Flexed(1, folder.Truncated().Layout),
	)
}

// chatOutput is a call's output on a well, its copy button at the top right:
// whole, or the last chatFailedLines of a failed call over Show more.
func (u *window) chatOutput(gtx C, th *ui.Theme, p *chatPane, id string, lines []outputLine, failed bool) D {
	more := p.fold("callmore:" + id)
	shown, hidden := lines, 0
	if failed {
		shown, hidden = lastOutput(lines, chatFailedLines)
		if more.open {
			shown = lines
		}
	}
	// Read after what this frame shows is settled: the list is already laid
	// out toward its end, so the lines come on the next one, held still.
	if more.click.Clicked(gtx) {
		more.open = !more.open
		p.holdStill(gtx)
	}
	texts := make([]string, len(shown))
	for i, l := range shown {
		texts[i] = l.text
	}
	rows := chatOutputRows(th, shown, failed)
	if hidden > 0 {
		rows = append(rows, layout.Rigid(func(gtx C) D { return chatCommandMore(gtx, th, more, hidden) }))
	}
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, th.Background, ui.RadiusLG) },
		func(gtx C) D {
			width := gtx.Constraints.Max.X
			gtx.Constraints.Min.X = width
			d := layout.Inset{Left: ui.Space(3), Right: ui.Space(2), Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Max.X -= gtx.Dp(chatCopyRoom)
				gtx.Constraints.Min.X = 0
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
			at := image.Pt(width-gtx.Dp(ui.Space(2))-gtx.Dp(chatCopyHit), gtx.Dp(ui.Space(2)))
			defer op.Offset(at).Push(gtx.Ops).Pop()
			p.copyOf("call:"+id).button(gtx, th, strings.Join(texts, "\n"))
			return D{Size: image.Pt(width, d.Size.Y)}
		})
}

// redFrom is the first of shown drawn in Destructive: a failed call's last
// lines, the ones it shows shut, so none changes color as it opens.
func redFrom(shown []outputLine, failed bool) int {
	if !failed {
		return len(shown)
	}
	tail, _ := lastOutput(shown, chatFailedLines)
	return len(shown) - len(tail)
}

// chatOutputRows is shown a row a line.
func chatOutputRows(th *ui.Theme, shown []outputLine, failed bool) []layout.FlexChild {
	red := redFrom(shown, failed)
	rows := make([]layout.FlexChild, 0, len(shown)+1)
	for i, l := range shown {
		ink := th.Soft()
		if i >= red {
			ink = th.Destructive
		}
		var top layout.Inset
		if i > 0 {
			top.Top = ui.Space(1)
		}
		rows = append(rows, layout.Rigid(func(gtx C) D {
			return top.Layout(gtx, func(gtx C) D { return chatOutputLine(gtx, th, l, th.Text(ui.TextXS, l.text).Mono().In(ink)) })
		}))
	}
	return rows
}

// chatOutputLine draws l: its own words in mono, or the note that the middle
// is gone, in the interface font, clear of the lines around it.
func chatOutputLine(gtx C, th *ui.Theme, l outputLine, mono ui.LabelStyle) D {
	if l.note {
		return layout.Inset{Top: ui.Space(2), Bottom: ui.Space(2)}.Layout(gtx, th.Text(ui.TextXS, l.text).Muted().Wrapped().Layout)
	}
	if l.text == "" {
		// an empty label takes no height
		mono.Text = " "
	}
	return mono.Wrapped().Layout(gtx)
}

// chatStill keeps what was clicked where it is while what it opens grows under
// it: at is the click, rows how many the conversation held then.
type chatStill struct {
	at   time.Time
	rows int
}

func (v *chatView) holdStill(gtx C) {
	v.still = chatStill{at: gtx.Now, rows: len(v.shown)}
	gtx.Execute(op.InvalidateCmd{})
}

// opening is whether what was clicked may still be growing: twice the fold's
// time, so the list is not let go on the frame before its last.
func (s chatStill) opening(now time.Time) bool { return now.Sub(s.at) < 2*ui.CollapseDuration }
