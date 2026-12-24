package main

import (
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// talkState is the Conversation tab's widgets, by thread id where a thread
// owns one.
type talkState struct {
	folds        map[string]*ui.Bool
	foldClicks   map[string]*ui.Clickable
	replying     map[string]bool
	replyFields  map[string]*widget.Editor
	replyClicks  map[string]*ui.Clickable
	sendClicks   map[string]*ui.Clickable
	cancelClicks map[string]*ui.Clickable
	resolveClick map[string]*ui.Clickable
	toSession    map[string]*ui.Clickable
	allToSession ui.Clickable
	editing      map[string]bool
	focusEdit    string
	menus        map[string]*ui.MenuState
	// over is which entries the pointer is on, by their target's key: their ⋯
	// shows only then.
	over map[string]*hoverArea
	// hunks are the threads' code as diffs, by thread; cells measures them.
	hunks        map[string]*chatEditDiff
	cells        chatDiffCells
	moreClicks   map[string]*ui.Clickable
	deleting     *commentTarget
	deleteShown  commentTarget
	deleteDialog ui.DialogState
	deleteYes    ui.Clickable
	deleteNo     ui.Clickable
	showResolved ui.Bool
	resolvedTap  ui.Clickable
	comment      widget.Editor
	commentSend  ui.Clickable
	commentDrop  ui.Clickable
	discards     map[int]*ui.Clickable
	edits        map[int]*ui.Clickable
	pendingEdit  pendingEdit
}

// pendingEdit is the box rewording one comment of the pending review, by its
// index there.
type pendingEdit struct {
	open         bool
	index        int
	editor       widget.Editor
	save, cancel ui.Clickable
}

func (s *talkState) init() {
	s.folds, s.foldClicks = map[string]*ui.Bool{}, map[string]*ui.Clickable{}
	s.replying, s.replyFields = map[string]bool{}, map[string]*widget.Editor{}
	s.replyClicks, s.sendClicks = map[string]*ui.Clickable{}, map[string]*ui.Clickable{}
	s.cancelClicks, s.resolveClick = map[string]*ui.Clickable{}, map[string]*ui.Clickable{}
	s.toSession = map[string]*ui.Clickable{}
	s.editing, s.menus, s.moreClicks = map[string]bool{}, map[string]*ui.MenuState{}, map[string]*ui.Clickable{}
	s.over, s.hunks = map[string]*hoverArea{}, map[string]*chatEditDiff{}
	s.discards, s.edits = map[int]*ui.Clickable{}, map[int]*ui.Clickable{}
}

func (s *talkState) editorOf(id string) *widget.Editor {
	ed, ok := s.replyFields[id]
	if !ok {
		ed = new(widget.Editor)
		s.replyFields[id] = ed
	}
	return ed
}

// talkClicks carries out the clicks that add or drop rows, before the rows
// are built.
func (v *pullView) talkClicks(gtx C, pending *pendingReview) {
	s := &v.talk
	if s.resolvedTap.Clicked(gtx) {
		s.showResolved.Value = !s.showResolved.Value
	}
	for i, c := range pending.snapshot() {
		if discard := s.discards[i]; discard != nil && discard.Clicked(gtx) {
			pending.remove(i)
			// Discarding shifts the indices the edit box was opened by.
			s.pendingEdit.open = false
		}
		if edit := s.edits[i]; edit != nil && edit.Clicked(gtx) {
			s.pendingEdit.open, s.pendingEdit.index = true, i
			s.pendingEdit.editor.SetText(c.Body)
			gtx.Execute(keyFocus(&s.pendingEdit.editor))
		}
	}
	s.pendingEdit.clicks(gtx, pending)
}

// clicks files the box's text on Save or Ctrl+Enter, or closes it on Cancel.
func (e *pendingEdit) clicks(gtx C, pending *pendingReview) {
	text := strings.TrimSpace(e.editor.Text())
	if (e.save.Clicked(gtx) || ctrlEnter(gtx, &e.editor)) && e.open && text != "" {
		pending.edit(e.index, text)
		e.open = false
	}
	if e.cancel.Clicked(gtx) {
		e.open = false
	}
}

// conversationTab is the conversation beside the pull request's facts.
func (v *pullView) conversationTab(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, act *pullsAction) D {
	facts := func(gtx C) D { return v.facts(gtx, th, p, d) }
	height := gtx.Constraints.Max.Y
	return besideFacts(gtx, p.factsSplit(), facts, func(gtx C, over layout.Widget) D {
		height := height
		// the editor gets what the facts over it leave
		if over != nil && v.edit.editing(d) {
			height -= naturalHeight(gtx, over)
		}
		rows := v.conversationRows(gtx, th, p, d, act, height)
		if over != nil {
			rows = append([]layout.Widget{over}, rows...)
		}
		return v.panelList(gtx, th, rows)
	})
}

// conversationRows is everything said on the pull request in one column: the
// description, the timeline, the resolved threads behind their count, the
// review being written and the box for a comment on the pull request itself.
// height is the panel's less what stands over the rows, which the
// description's editor fills.
func (v *pullView) conversationRows(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, act *pullsAction, height int) []layout.Widget {
	now := gtx.Now
	v.talkClicks(gtx, v.pendingOf(d.URL))
	rows := []talkRow{{talkSaid, v.opening(th, p, d, act, height, now)}}
	// Alone while edited: scrolled out of the list, the editor is not laid
	// out and loses the keys.
	if v.edit.editing(d) {
		return talkSpaced(rows)
	}
	read := p.store.conversation(p.project.Path, d.Number)
	switch {
	case v.forge == api.ForgeGitLab:
		// lich reads no merge request's threads, so nothing is said after
		// the description; the empty box row is the room under it.
		return talkSpaced(append(rows, talkRow{talkBox, layout.Spacer{}.Layout}))
	case read.val == nil && read.err == "":
		return talkSpaced(append(rows, skeletonTalk(th, loadingEntries)...))
	case read.val == nil:
		return talkSpaced(append(rows, talkRow{talkSaid, func(gtx C) D {
			return talkColumn(gtx, th.Text(ui.TextSM, i18n.T("pulls.pullsConversation.readFailed", i18n.Args{"error": read.err})).Muted().Wrapped().Layout)
		}}))
	}
	items, resolved := conversationTimeline(read.val)
	say := func(w layout.Widget) { rows = append(rows, talkRow{talkSaid, w}) }
	card := func(w layout.Widget) { rows = append(rows, talkRow{talkThread, w}) }
	for _, it := range items {
		switch {
		case it.review != nil:
			r := *it.review
			target := commentTarget{kind: reviewSummary, id: r.DatabaseID, body: r.Body, canEdit: r.CanEdit}
			say(v.talkEntry(th, p, "review:"+r.ID, author{r.Author, r.Avatar}, verdictLine(r), target, r.Date, now, act))
		case it.comment != nil:
			c := *it.comment
			target := commentTarget{kind: prComment, id: c.ID, body: c.Body, canEdit: c.CanEdit, canDelete: c.CanDelete}
			say(v.talkEntry(th, p, "comment:"+c.Date+c.Author, author{c.Author, c.Avatar}, "", target, c.Date, now, act))
		default:
			card(v.threadRow(th, p, d, *it.thread, act, now))
		}
	}
	if len(resolved) > 0 {
		card(func(gtx C) D { return v.resolvedToggle(gtx, th, len(resolved)) })
		if v.talk.showResolved.Value {
			for _, t := range resolved {
				card(v.threadRow(th, p, d, t, act, now))
			}
		}
	}
	for _, w := range v.pendingRows(th, p, v.pendingOf(d.URL)) {
		card(w)
	}
	rows = append(rows, talkRow{talkBox, func(gtx C) D { return v.commentBox(gtx, th, act) }})
	return talkSpaced(rows)
}

// opening is the description as the conversation's first message, by whoever
// opened the pull request.
func (v *pullView) opening(th *ui.Theme, p *pullsScreen, d backend.PRDetail, act *pullsAction, height int, now time.Time) layout.Widget {
	who := author{shownLogin(d.Author), d.Avatar}
	return func(gtx C) D {
		return talkColumn(gtx, func(gtx C) D {
			return p.withAvatar(gtx, th, who, func(gtx C) D {
				head := func(gtx C) D { return byline(gtx, th, who.login, "", d.CreatedAt, now) }
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return entryHead(gtx, head, layout.Spacer{}.Layout) }),
					ui.VGap(0.5),
					layout.Rigid(func(gtx C) D { return v.description(gtx, th, p, d, act, height) }),
				)
			})
		})
	}
}

// description is the pull request's Markdown, or while it is edited the box
// holding it, filling a panel height tall, with the toggle that previews it in
// the corner.
func (v *pullView) description(gtx C, th *ui.Theme, p *pullsScreen, d backend.PRDetail, act *pullsAction, height int) D {
	s := &v.edit
	if !s.editing(d) {
		return v.prose(gtx, th, d.URL, d.Body, act)
	}
	return layout.Stack{Alignment: layout.NE}.Layout(gtx,
		layout.Stacked(func(gtx C) D {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			if s.previewing {
				// Wraps short of the toggle, as the editor's text does.
				return layout.Inset{Right: previewRoom}.Layout(gtx, func(gtx C) D { return v.prose(gtx, th, d.URL, s.body.Text(), act) })
			}
			// What stands over the box in its message, and the room under it.
			around := gtx.Dp(talkTop + authorAvatarSize + ui.Space(0.5) + ui.Space(4))
			return v.descriptionEditor(gtx, th, d, act, max(height-around, gtx.Dp(editorMinHeight)))
		}),
		layout.Stacked(func(gtx C) D {
			return layout.UniformInset(previewInset).Layout(gtx, func(gtx C) D { return v.previewToggle(gtx, th, p) })
		}),
	)
}

func (v *pullView) prose(gtx C, th *ui.Theme, url, body string, act *pullsAction) D {
	body = strings.TrimSpace(body)
	if body == "" {
		return th.Text(ui.TextSM, i18n.T("pulls.pullsOverview.noDescription")).Muted().Layout(gtx)
	}
	return v.md.Layout(gtx, th, "body:"+url, body, act.open)
}

// talkRow is a row of the conversation and what it is, which the room over it
// goes by.
type talkRow struct {
	kind talkKind
	w    layout.Widget
}

type talkKind uint8

const (
	talkSaid talkKind = iota
	talkThread
	talkBox
)

// loadingEntries is how many skeleton entries stand for the comments while
// they are read.
const loadingEntries = 3

// The room over a row of the conversation: the first one's, and between two
// things said.
var (
	talkTop     = ui.Space(2)
	talkSaidGap = ui.Space(6)
)

// talkSpaced sets each row off the one before: two things said a section
// apart, two cards a card apart.
func talkSpaced(rows []talkRow) []layout.Widget {
	out := make([]layout.Widget, len(rows))
	for i, r := range rows {
		var in layout.Inset
		switch {
		case i == 0:
			in.Top = talkTop
		case r.kind == talkSaid && rows[i-1].kind == talkSaid:
			in.Top = talkSaidGap
		case r.kind == talkThread && rows[i-1].kind == talkThread:
			in.Top = ui.Space(2)
		default:
			in.Top = ui.Space(3)
		}
		if r.kind == talkBox {
			in.Bottom = ui.Space(4)
		}
		out[i] = func(gtx C) D { return in.Layout(gtx, r.w) }
	}
	return out
}

// previewInset is the space around the preview toggle in the description
// box's corner, previewRoom what the text keeps clear for it.
var (
	previewInset = ui.Space(1.5)
	previewRoom  = previewInset + ui.Space(6) + previewInset
)

// editorMinHeight is the least the description's editor keeps on a short
// window, where the page scrolls instead.
var editorMinHeight = unit.Dp(120)

// pullsProseWidth is the reading width of what is written on a pull request.
var pullsProseWidth = unit.Dp(748)

// talkColumn is an entry of the conversation, in the reading column.
func talkColumn(gtx C, w layout.Widget) D {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(pullsProseWidth+2*pullsPadX))
	return layout.Inset{Left: pullsPadX, Right: pullsPadX}.Layout(gtx, w)
}

func verdictLine(r backend.PRReview) string {
	if v, ok := reviewVerdict(r.State); ok {
		return v
	}
	return strings.ToLower(r.State)
}

// talkEntry is a review or a comment beside its author's avatar: who, what
// they decided, when, and what they wrote, with the ⋯ of what the viewer may
// do to it.
func (v *pullView) talkEntry(th *ui.Theme, p *pullsScreen, key string, who author, verdict string, target commentTarget, date string, now time.Time, act *pullsAction) layout.Widget {
	body := strings.TrimSpace(target.body)
	return func(gtx C) D {
		content := func(gtx C) D { return v.md.Layout(gtx, th, key, body, act.open) }
		switch {
		case v.talk.isEditing(gtx, target):
			content = func(gtx C) D { return v.editBox(gtx, th, target, act) }
		case body == "":
			content = nil
		}
		return talkColumn(gtx, func(gtx C) D {
			head := func(gtx C) D { return byline(gtx, th, who.login, verdict, date, now) }
			return v.comment(gtx, th, p, target, who, head, content)
		})
	}
}

// byline is Byline: the author, what they did, and how long ago.
func byline(gtx C, th *ui.Theme, author, verdict, date string, now time.Time) D {
	if author == "" {
		author = i18n.T("pulls.byline.someone")
	}
	children := []layout.FlexChild{layout.Rigid(th.Text(ui.TextSM, author).Weight(font.Medium).Layout)}
	if verdict != "" {
		children = append(children, ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, verdict).Muted().Layout))
	}
	if date != "" {
		children = append(children, ui.Gap(2), layout.Rigid(th.Text(ui.TextXS, shortAge(date, now)).Mono().In(th.Dim()).Layout))
	}
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, children...)
}

// resolvedToggle is the line that folds the resolved threads, over their cards.
func (v *pullView) resolvedToggle(gtx C, th *ui.Theme, n int) D {
	s := &v.talk
	label := i18n.T("pulls.pullsConversation.resolved", i18n.Args{"count": n})
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(pullsProseWidth+2*pullsPadX))
	return layout.Inset{Left: pullsPadX + authorAvatarSize + authorAvatarGap, Right: pullsPadX}.Layout(gtx, func(gtx C) D {
		return th.NavRow(gtx, &s.resolvedTap, false, pullsLineHeight, cardPad, func(gtx C, th *ui.Theme) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return foldIcon(s.showResolved.Value).Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
				ui.Gap(2),
				layout.Rigid(th.Text(ui.TextXS, label).Muted().Layout),
			)
		})
	})
}

// commentBox is the box for a comment on the pull request as a whole, one
// line until it is written in.
func (v *pullView) commentBox(gtx C, th *ui.Theme, act *pullsAction) D {
	s := &v.talk
	if s.commentDrop.Clicked(gtx) {
		s.comment.SetText("")
		gtx.Execute(key.FocusCmd{})
	}
	body := strings.TrimSpace(s.comment.Text())
	if (s.commentSend.Clicked(gtx) || ctrlEnter(gtx, &s.comment)) && body != "" {
		act.comment = body
	}
	box := writeBox{editor: &s.comment, placeholder: i18n.T("pulls.pullsConversation.commentOn"), action: i18n.T("pulls.pullsConversation.comment"),
		send: &s.commentSend, cancel: &s.commentDrop, busy: v.busyNow() == "comment",
		plain: true, resting: s.comment.Len() == 0 && !gtx.Focused(&s.comment)}
	if box.busy {
		box.action = i18n.T("pulls.commentBox.sending")
	}
	return talkCardRow(gtx, th, box.layout)
}

// pendingRows is the review being written: each line comment as a card of the
// viewer's own, until the review is submitted.
func (v *pullView) pendingRows(th *ui.Theme, p *pullsScreen, r *pendingReview) []layout.Widget {
	comments := r.snapshot()
	rows := make([]layout.Widget, len(comments))
	for i, c := range comments {
		rows[i] = func(gtx C) D {
			return talkCardRow(gtx, th, func(gtx C, th *ui.Theme) D {
				return cardInset.Layout(gtx, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx C) D { return pendingHead(gtx, th, c) }),
						ui.VGap(1),
						layout.Rigid(func(gtx C) D { return v.pendingEntry(gtx, th, p, i, c) }),
					)
				})
			})
		}
	}
	return rows
}

// pendingHead is where a pending comment is, as a thread's card names it.
func pendingHead(gtx C, th *ui.Theme, c backend.ReviewComment) D {
	gtx.Constraints.Min.Y = gtx.Dp(cardHeadHeight)
	return layout.Inset{Left: cardPad, Right: cardPad}.Layout(gtx, func(gtx C) D {
		return layout.W.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, append(cardFile(th, c.Path),
				layout.Rigid(th.Text(ui.TextXS, lineAnchor(c.StartLine, c.Line)).Mono().Muted().Layout))...)
		})
	})
}

// pendingEntry is one line comment of the review being written, with Edit and
// Discard, or the box rewording it.
func (v *pullView) pendingEntry(gtx C, th *ui.Theme, p *pullsScreen, i int, c backend.ReviewComment) D {
	s := &v.talk
	e := &s.pendingEdit
	editing := e.open && e.index == i
	you := author{login: i18n.T("pulls.pullsConversation.you")}
	who := func(gtx C) D {
		return byline(gtx, th, you.login, i18n.T("pulls.pullsConversation.pendingNote"), "", gtx.Now)
	}
	actions := func(gtx C) D {
		if editing {
			return D{}
		}
		edit := th.Button(clickableAt(s.edits, i), i18n.T("pulls.pullsConversation.edit"))
		edit.Size, edit.Variant = ui.SizeXS, ui.VariantGhost
		discard := th.Button(clickableAt(s.discards, i), i18n.T("pulls.pullsConversation.discard"))
		discard.Size, discard.Variant = ui.SizeXS, ui.VariantGhost
		return layout.Flex{}.Layout(gtx, layout.Rigid(edit.Layout), ui.Gap(1), layout.Rigid(discard.Layout))
	}
	body := th.Text(ui.TextSM, c.Body).Wrapped().Layout
	if editing {
		body = func(gtx C) D {
			return writeBox{editor: &e.editor, action: i18n.T("pulls.pullsConversation.save"), send: &e.save, cancel: &e.cancel}.layout(gtx, th)
		}
	}
	return p.withAvatar(gtx, th, you, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return entryHead(gtx, who, actions) }),
			ui.VGap(0.5),
			layout.Rigid(body),
		)
	})
}

func (v *pullView) pendingOf(url string) *pendingReview {
	r, ok := v.pending[url]
	if !ok {
		r = new(pendingReview)
		v.pending[url] = r
	}
	return r
}
