package main

import (
	"fmt"
	"image"
	"log"
	"path"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/codeview"
)

// threadRow is a thread in the conversation: a card where the entries' text
// starts, its head over its code and what was said.
func (v *pullView) threadRow(th *ui.Theme, p *pullsScreen, d backend.PRDetail, t backend.PRReviewThread, act *pullsAction, now time.Time) layout.Widget {
	return func(gtx C) D {
		open := v.threadOpen(gtx, t)
		return talkCardRow(gtx, th, func(gtx C, th *ui.Theme) D {
			return layout.Inset{Top: cardPad, Bottom: cardPad}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						return th.NavRow(gtx, v.talk.foldClicks[t.ID], false, cardHeadHeight, cardPad, func(gtx C, th *ui.Theme) D {
							return threadHead(gtx, th, t, open, threadFact(p, t, open), true)
						})
					}),
					layout.Rigid(func(gtx C) D {
						if !open {
							return D{}
						}
						return layout.Inset{Left: cardPad, Right: cardPad, Top: ui.Space(1)}.Layout(gtx, func(gtx C) D {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx C) D { return v.threadCode(gtx, th, p, t) }),
								ui.VGap(3),
								layout.Rigid(func(gtx C) D { return v.threadTalk(gtx, th, p, d, t, act, now) }),
							)
						})
					}),
				)
			})
		})
	}
}

// threadOpen takes the fold's click and answers whether the thread is open, a
// resolved one starting folded. The conversation and the diff share it.
func (v *pullView) threadOpen(gtx C, t backend.PRReviewThread) bool {
	s := &v.talk
	fold := boolOf(s.folds, t.ID)
	if _, seen := s.foldClicks[t.ID]; !seen {
		fold.Value = !t.IsResolved
	}
	if clickableOf(s.foldClicks, t.ID).Clicked(gtx) {
		fold.Value = !fold.Value
	}
	return fold.Value
}

// threadFact is the one thing a thread's line says at its end: what it waits
// for, else that its code has moved, else while folded how much was said.
func threadFact(p *pullsScreen, t backend.PRReviewThread, open bool) string {
	sent := p.threadSentLabel(t.ID)
	switch {
	case sent != "" && !t.IsResolved:
		return sent
	case t.IsOutdated:
		return i18n.T("pulls.pullsConversation.outdated")
	case !open && len(t.Comments) > 1:
		return i18n.T("pulls.pullsConversation.comments", i18n.Args{"count": len(t.Comments)})
	}
	return ""
}

// threadHead is where a thread is, behind its fold: its file, named where the
// diff around it does not already, and its lines; then the folder, or folded
// what the thread opens with.
func threadHead(gtx C, th *ui.Theme, t backend.PRReviewThread, open bool, fact string, file bool) D {
	start := t.StartLine
	if start == t.Line {
		start = 0
	}
	rest := layout.Widget(layout.Spacer{}.Layout)
	switch dir := path.Dir(t.Path); {
	case !open && len(t.Comments) > 0:
		rest = th.Text(ui.TextXS, strings.Join(strings.Fields(t.Comments[0].Body), " ")).Truncated().In(th.Dim()).Layout
	case open && file && dir != ".":
		rest = th.Text(ui.TextXS, dir).Truncated().In(th.Dim()).Layout
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D { return foldIcon(open).Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
		ui.Gap(2),
	}
	if file {
		children = append(children, cardFile(th, t.Path)...)
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(children,
		layout.Rigid(th.Text(ui.TextXS, lineAnchor(start, t.Line)).Mono().Muted().Layout),
		ui.Gap(2),
		layout.Flexed(1, ui.Spanning(rest)),
		ui.Gap(2),
		layout.Rigid(th.Text(ui.TextXS, fact).Muted().Layout),
	)...)
}

// threadTalk is what was said in the thread, the replies in under the comment
// that opens it, then Reply, Send to session and Resolve, gone while
// one of its comments is edited.
func (v *pullView) threadTalk(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, t backend.PRReviewThread, act *pullsAction, now time.Time) D {
	editing := false
	entries := make([]layout.Widget, len(t.Comments))
	for i, c := range t.Comments {
		target := threadTarget(t, c)
		editing = v.talk.isEditing(gtx, target) || editing
		entries[i] = func(gtx C) D { return v.threadComment(gtx, th, p, target, c, act, now) }
	}
	rows := []layout.FlexChild{layout.Rigid(func(gtx C) D { return replyTree(gtx, entries) })}
	if !editing {
		rows = append(rows, ui.VGap(3), layout.Rigid(func(gtx C) D { return v.threadActions(gtx, th, p, d, t, act) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

// lineAnchor names the line a comment sits on, or the lines it spans from a
// positive start.
func lineAnchor(start, line int) string {
	if start > 0 {
		return i18n.T("pulls.pullsConversation.lines", i18n.Args{"start": start, "end": line})
	}
	return i18n.T("pulls.pullsConversation.line", i18n.Args{"line": line})
}

// hunkLines is the tail of GitHub's hunk a thread shows: the lines it is
// about.
const hunkLines = 4

// threadPatch is the tail of hunk as a patch of file, its lines numbered as
// the hunk numbers them; "" for a hunk with no header.
func threadPatch(file, hunk string) string {
	lines := strings.Split(strings.TrimRight(hunk, "\n"), "\n")
	head, err := parseHunkHead(lines[0])
	if err != nil || len(lines) == 1 {
		return ""
	}
	lines = lines[1:]
	cut := max(0, len(lines)-hunkLines)
	from, to := head.oldStart, head.newStart
	sides := func(lines []string) (old, new int) {
		for _, line := range lines {
			switch {
			case strings.HasPrefix(line, "+"):
				new++
			case strings.HasPrefix(line, "-"):
				old++
			case !strings.HasPrefix(line, "\\"):
				old, new = old+1, new+1
			}
		}
		return old, new
	}
	old, new := sides(lines[:cut])
	from, to = from+old, to+new
	old, new = sides(lines[cut:])
	// A side with no lines is numbered by the line before them.
	if old == 0 {
		from--
	}
	if new == 0 {
		to--
	}
	return fmt.Sprintf("--- a/%s\n+++ b/%s\n@@ -%d,%d +%d,%d @@\n%s\n", file, file, from, old, to, new, strings.Join(lines[cut:], "\n"))
}

// threadCode is the lines the thread is about, as the Files tab draws them, in
// a well of the thread's card.
func (v *pullView) threadCode(gtx C, th *ui.Theme, p *pullsScreen, t backend.PRReviewThread) D {
	if len(t.Comments) == 0 || t.Comments[0].DiffHunk == "" || v.files == nil {
		return D{}
	}
	s := &v.talk
	code, ok := s.hunks[t.ID]
	if !ok {
		code = new(chatEditDiff)
		s.hunks[t.ID] = code
	}
	code.build(threadPatch(t.Path, t.Comments[0].DiffHunk), v.files.family, v.files.size)
	if len(code.files) != 1 {
		return D{}
	}
	cell, err := s.cells.height(gtx, v.files.family, v.files.size)
	if err != nil {
		log.Printf("thread code: %v", err)
		return D{}
	}
	file := &code.files[0]
	// A thread expands no gap, so the separator over the hunk is scrolled out
	// of the well: the code starts at its first line.
	lead := file.lead * cell
	height := file.rows*cell - lead
	return codeWell(gtx, th, func(gtx C, th *ui.Theme) D {
		size := image.Pt(gtx.Constraints.Max.X, height)
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		defer op.Offset(image.Pt(0, -lead)).Push(gtx.Ops).Pop()
		gtx.Constraints = layout.Exact(image.Pt(size.X, height+lead))
		file.layout(gtx, th, codeview.OnSurface(th, p.files.code), height+lead)
		return D{Size: size}
	})
}

// threadActions is the reply's field at rest and, at the end, Send to session
// and Resolve; or the box while a reply is written.
func (v *pullView) threadActions(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, t backend.PRReviewThread, act *pullsAction) D {
	s := &v.talk
	reply, resolve := clickableOf(s.replyClicks, t.ID), clickableOf(s.resolveClick, t.ID)
	if reply.Clicked(gtx) {
		s.replying[t.ID] = true
		gtx.Execute(keyFocus(s.editorOf(t.ID)))
	}
	if resolve.Clicked(gtx) {
		act.resolve = &threadResolve{id: t.ID, resolved: !t.IsResolved}
		// Settled, it folds away; taken up again, it stays in view.
		boolOf(s.folds, t.ID).Value = t.IsResolved
	}
	if clickableOf(s.cancelClicks, t.ID).Clicked(gtx) {
		s.replying[t.ID] = false
	}
	if s.replying[t.ID] {
		return v.replyBox(gtx, th, t, act)
	}
	resolveB := th.Button(resolve, i18n.T("pulls.reviewThread.resolve"))
	resolveB.Icon = icPullCheck
	if t.IsResolved {
		resolveB.Icon, resolveB.Text = icExtensionRestart, i18n.T("pulls.reviewThread.reopen")
	}
	resolveB.Variant, resolveB.Size, resolveB.Disabled = ui.VariantGhost, ui.SizeXS, v.busyNow() == "resolve:"+t.ID
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D { return replyField(gtx, th, reply) }),
		ui.Gap(3),
		layout.Rigid(func(gtx C) D { return v.toSessionButton(gtx, th, p, d, t, act) }),
		ui.Gap(1),
		layout.Rigid(resolveB.Layout))
}

// replyField is the field a reply is written in before it is: one line, as
// wide as the actions leave it.
func replyField(gtx C, th *ui.Theme, click *ui.Clickable) D {
	return click.Layout(gtx, func(gtx C) D {
		on := th.On(th.Sidebar)
		label := on.Text(ui.TextXS, i18n.T("pulls.reviewThread.reply")).In(on.Dim())
		if click.Hovered() {
			label = label.In(on.Foreground)
		}
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.RowHeight))
		gtx.Constraints = layout.Exact(size)
		ui.Fill(gtx, on.Surface, ui.RadiusLG)
		ui.IslandBorder(gtx, size, gtx.Dp(ui.RadiusLG), on.Over(on.Border))
		layout.Inset{Left: ui.Space(2.5), Right: ui.Space(2.5)}.Layout(gtx, func(gtx C) D {
			return layout.W.Layout(gtx, label.Layout)
		})
		return D{Size: size}
	})
}

// toSessionButton is Send to session, Open in Session while the branch's
// checkout has no session; nothing on a thread that cannot go.
func (v *pullView) toSessionButton(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, t backend.PRReviewThread, act *pullsAction) D {
	if !canSendThreads(d) || !p.threadSendable(t) {
		return D{}
	}
	click := clickableOf(v.talk.toSession, t.ID)
	busy := v.busyNow() == "threads"
	if click.Clicked(gtx) && !busy {
		act.threads = []backend.PRReviewThread{t}
	}
	label, tip := i18n.T("pulls.pulls.openInSession"), ""
	if id, _ := p.reviewSession(d); id != "" {
		label, tip = i18n.T("pulls.threadSend.send"), i18n.T("pulls.threadSend.sendTip", i18n.Args{"name": p.sessionLabel(id)})
	}
	b := th.Button(click, label)
	b.Icon, b.Variant, b.Size, b.Disabled = icPullSession, ui.VariantGhost, ui.SizeXS, busy
	return v.withTip(gtx, th, p, "toSession:"+t.ID, tip, b.Layout)
}

// sendOpenThreads is Send open threads, beside the hand-off in the header:
// every open thread not yet sent, in one prompt; nil when there is none.
func (v *pullView) sendOpenThreads(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, busy string, act *pullsAction) layout.Widget {
	threads := p.sendableThreads(p.store.conversation(p.project.Path, d.Number).val)
	if !canSendThreads(d) || len(threads) == 0 {
		return nil
	}
	if v.talk.allToSession.Clicked(gtx) && busy == "" {
		act.threads = threads
	}
	return func(gtx C) D {
		b := th.Button(&v.talk.allToSession, i18n.T("pulls.threadSend.sendAll", i18n.Args{"count": len(threads)}))
		b.Icon, b.Variant, b.Size, b.Disabled = icPullTalk, ui.VariantSecondary, ui.SizeSM, busy != ""
		return b.Layout(gtx)
	}
}

func (v *pullView) replyBox(gtx C, th *ui.Theme, t backend.PRReviewThread, act *pullsAction) D {
	s := &v.talk
	ed := s.editorOf(t.ID)
	send := clickableOf(s.sendClicks, t.ID)
	body := strings.TrimSpace(ed.Text())
	if (send.Clicked(gtx) || ctrlEnter(gtx, ed)) && body != "" && len(t.Comments) > 0 {
		act.reply = &threadReply{commentID: t.Comments[len(t.Comments)-1].ID, body: body, thread: t.ID}
	}
	box := writeBox{editor: ed, placeholder: i18n.T("pulls.reviewThread.replyPlaceholder"), action: i18n.T("pulls.reviewThread.reply"),
		send: send, cancel: clickableOf(s.cancelClicks, t.ID), busy: v.busyNow() == "reply:"+t.ID}
	if box.busy {
		box.action = i18n.T("pulls.commentBox.sending")
	}
	return box.layout(gtx, th)
}
