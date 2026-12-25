package main

// The review comment batch: line comments written while reading a
// diff or a file, held per checkout until they go to the session as one
// prompt. Every surface reviewing a checkout shares its batch.
//
// API, all on the UI goroutine:
//
//	comments := new(commentStore)                 // one per window
//	comments.add(target, path, lines, text)       // target is the checkout path
//	comments.list(target)                         // what the bar holds
//	comments.beginEdit(target, id)                // a row's pencil; the window's commentEditDialog opens on it
//
//	var c commentComposer                         // one per surface
//	c.open(path, lines)                           // "Comment for the session" chosen on lines "12-30"
//	c.isOpen() / c.at()                           // where to place it (the selection's last new-file line)
//	c.holdsKeys(gtx)                              // keep the terminal off it; ask before layout
//	c.write(gtx, th, comments, target)            // the box; files into comments on Add, closes itself
//
//	var b commentBatch                            // the bar at a panel's foot
//	b.layout(gtx, th, comments, target, submit, notify)
//	                                              // nothing at all while the batch is empty
//
// submit sends text as the active session's prompt and reports whether a
// session can take it; done reports, from any goroutine, whether it did. The
// sent comments leave the batch only on a nil done. notify raises a toast.

import (
	"fmt"
	"github.com/lichdotdev/lich/api"
	"image"
	"path"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

var (
	icBatchRemove = icons.Lucide("x")
	icBatchEdit   = icons.Lucide("pencil")
	icBatchSend   = icons.Lucide("send")
	icBatchOpen   = icons.Lucide("chevron-up")
)

// reviewComment is a place plus what should change there. path and lines are
// "" for a note about the change as a whole.
type reviewComment struct {
	id               int
	path, lines, txt string
}

// commentStore holds every checkout's batch, in memory only: a comment
// anchors to line numbers of the diff as it was drawn, and nothing tracks the
// file moving underneath, so it must not outlive the run.
type commentStore struct {
	byTarget map[string][]reviewComment
	next     int
	// rev moves with every change, for a body that replays while nothing does.
	rev int
	// editing is the comment the window's commentEditDialog is open on.
	editing commentRef
	// sending are the comments on their way to a session alone, each kept until
	// the session took it.
	sending []loneSend
}

// loneSend is one comment sent alone: c has no id when it is not in the
// batch.
type loneSend struct {
	target string
	c      reviewComment
	result chan error
}

// commentRef names one comment of one checkout's batch; id 0 is none.
type commentRef struct {
	target string
	id     int
}

// add appends a comment; blank text is not a comment and is dropped.
func (s *commentStore) add(target, path, lines, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if s.byTarget == nil {
		s.byTarget = map[string][]reviewComment{}
	}
	s.next++
	s.rev++
	s.byTarget[target] = append(s.byTarget[target], reviewComment{id: s.next, path: path, lines: lines, txt: text})
}

// addNote is a remark about the change as a whole, joining the same batch.
func (s *commentStore) addNote(target, text string) { s.add(target, "", "", text) }

func (s *commentStore) remove(target string, id int) {
	if _, ok := s.find(target, id); !ok {
		return
	}
	s.rev++
	s.byTarget[target] = slices.DeleteFunc(s.byTarget[target], func(c reviewComment) bool { return c.id == id })
}

// took drops c once its session has it, unless it was reworded since it left:
// those words were never sent.
func (s *commentStore) took(target string, c reviewComment) {
	if now, _ := s.find(target, c.id); now.txt == c.txt {
		s.remove(target, c.id)
	}
}

// edit rewords a comment in place, keeping where it points.
func (s *commentStore) edit(target string, id int, text string) {
	s.rev++
	for i, c := range s.byTarget[target] {
		if c.id == id {
			s.byTarget[target][i].txt = strings.TrimSpace(text)
		}
	}
}

// moveLines points a comment at lines, where an edit of its file left them.
func (s *commentStore) moveLines(target string, id int, lines string) {
	s.rev++
	for i, c := range s.byTarget[target] {
		if c.id == id {
			s.byTarget[target][i].lines = lines
		}
	}
}

// find is comment id of target's batch.
func (s *commentStore) find(target string, id int) (reviewComment, bool) {
	i := slices.IndexFunc(s.byTarget[target], func(c reviewComment) bool { return c.id == id })
	if i < 0 {
		return reviewComment{}, false
	}
	return s.byTarget[target][i], true
}

// keep files c with its words: over the comment it is in the batch, or as a
// new one.
func (s *commentStore) keep(target string, c reviewComment) {
	if _, ok := s.find(target, c.id); ok {
		s.edit(target, c.id, c.txt)
		return
	}
	s.add(target, c.path, c.lines, c.txt)
}

// sendAlone hands c to submit, leaving the rest of target's batch as it is, and
// reports whether a session could take it. One of the batch holds the words
// sent from then on, so an edit made before the answer tells itself apart.
func (s *commentStore) sendAlone(target string, c reviewComment, submit func(api.RequestOptions, func(error)) bool, notify func(ui.Toast)) bool {
	result := make(chan error, 1)
	if !submit(reviewCommentsRequest([]reviewComment{c}, ""), func(err error) { result <- err }) {
		notify(noSessionToast())
		return false
	}
	s.edit(target, c.id, c.txt)
	s.sending = append(s.sending, loneSend{target, c, result})
	return true
}

// settle drops the comments sent alone that their session took, and keeps in
// the batch those it refused. The window calls it every frame: the file a
// comment was written in may be closed by then.
func (s *commentStore) settle() {
	s.sending = slices.DeleteFunc(s.sending, func(sent loneSend) bool {
		select {
		case err := <-sent.result:
			if err == nil {
				s.took(sent.target, sent.c)
			} else if _, waits := s.find(sent.target, sent.c.id); !waits {
				s.add(sent.target, sent.c.path, sent.c.lines, sent.c.txt)
			}
			return true
		default:
			return false
		}
	})
}

// noSessionToast says no session can take the comments.
func noSessionToast() ui.Toast {
	return ui.Toast{Variant: ui.ToastError, Title: i18n.T("diff.commentBatch.openSession")}
}

func (s *commentStore) clear(target string) {
	s.rev++
	delete(s.byTarget, target)
}

// move hands from's batch to to, after what to already holds: a pull
// request's comments, kept under its page while no checkout held its branch,
// follow it into the one that now does.
func (s *commentStore) move(from, to string) {
	moved, ok := s.byTarget[from]
	if !ok {
		return
	}
	s.rev++
	s.byTarget[to] = append(s.byTarget[to], moved...)
	delete(s.byTarget, from)
	if s.editing.target == from {
		s.editing.target = to
	}
}

func (s *commentStore) beginEdit(target string, id int) { s.editing = commentRef{target, id} }

func (s *commentStore) endEdit() { s.editing = commentRef{} }

func (s *commentStore) isEditing() bool { return s.editing.id != 0 }

// edited is the comment being edited, if it is still in its batch.
func (s *commentStore) edited() (reviewComment, bool) {
	return s.find(s.editing.target, s.editing.id)
}

// list is target's batch in the order it was written. The slice is the
// store's: read it, don't keep it across a change.
func (s *commentStore) list(target string) []reviewComment { return s.byTarget[target] }

// reviewCommentsRequest is the batch as one request, each comment where it
// was written, note the person's closing word.
func reviewCommentsRequest(list []reviewComment, note string) api.RequestOptions {
	req := api.RequestOptions{Topic: api.RequestReviewComments, Note: note}
	for _, c := range list {
		req.Items = append(req.Items, api.RequestItem{Path: c.path, Lines: c.lines, Text: c.txt})
	}
	return req
}

// commentComposer is the box a "Comment for the session" opens under the
// selection: Enter adds it to the batch, Shift+Enter is a new line, Escape
// backs out. Opened for the pull request it files into the pending review
// instead, and sends on Ctrl+Enter, Enter being a new line.
type commentComposer struct {
	shown       bool
	review      bool
	path, lines string
	editor      widget.Editor
	add, cancel ui.Clickable
	focus       bool
	// toReview files the comment into a pull request's pending review; nil
	// outside the Pulls screen.
	toReview func(path, lines, body string)
}

// open starts a comment on lines ("19", "12-30") of path, dropping one being
// written.
func (c *commentComposer) open(path, lines string) {
	c.shown, c.review, c.path, c.lines, c.focus = true, false, path, lines, true
	c.editor.SetText("")
}

// openReview starts a comment on lines of path for the pull request's
// pending review.
func (c *commentComposer) openReview(path, lines string) {
	c.open(path, lines)
	c.review = true
}

func (c *commentComposer) close() { c.shown = false }

func (c *commentComposer) isOpen() bool { return c.shown }

// holdsKeys is whether the box has the keyboard, or asked for it this frame:
// a window that hands focus to its terminal every frame must not take it
// back before the request lands.
func (c *commentComposer) holdsKeys(gtx C) bool {
	return c.shown && (c.focus || gtx.Focused(&c.editor))
}

// at is the new-file line the box sits under: the selection's last.
func (c *commentComposer) at() int { return lineEnd(c.lines) }

// lineEnd is the last line of "19" or "12-30".
func lineEnd(lines string) int {
	last := lines[strings.LastIndexByte(lines, '-')+1:]
	n := 0
	fmt.Sscan(last, &n)
	return n
}

// filed reads this frame's input: whether the comment was sent or the box
// dismissed, filing a sent one where the box was opened for.
func (c *commentComposer) filed(gtx C, store *commentStore, target string) {
	send := c.add.Clicked(gtx)
	for {
		ev, ok := c.editor.Update(gtx)
		if !ok {
			break
		}
		if _, is := ev.(widget.SubmitEvent); is {
			send = true
		}
	}
	if c.review && ctrlEnter(gtx, &c.editor) {
		send = true
	}
	if _, ok := gtx.Event(key.Filter{Focus: &c.editor, Name: key.NameEscape}); ok || c.cancel.Clicked(gtx) {
		c.close()
		return
	}
	if send {
		c.commit(store, target)
	}
}

// commit files the comment, unless it is blank: into the pending review for
// a box opened for the pull request, into target's batch otherwise.
func (c *commentComposer) commit(store *commentStore, target string) {
	text := c.editor.Text()
	if strings.TrimSpace(text) == "" {
		return
	}
	if c.review {
		c.toReview(c.path, c.lines, text)
	} else {
		store.add(target, c.path, c.lines, text)
	}
	c.close()
}

// ready takes the frame's input and answers whether the box is still open.
func (c *commentComposer) ready(gtx C, store *commentStore, target string) bool {
	if !c.shown {
		return false
	}
	c.editor.Submit = !c.review
	c.filed(gtx, store, target)
	if c.shown && c.focus {
		gtx.Execute(key.FocusCmd{Tag: &c.editor})
		c.focus = false
	}
	return c.shown
}

// words are what the box adds to and asks for; only one of the two reaches
// GitHub.
func (c *commentComposer) words() (action, prompt, keys string) {
	if c.review {
		return i18n.T("diff.reviewSlots.addToReview"), i18n.T("diff.reviewSlots.reviewPlaceholder"), ctrlEnterCap()
	}
	return i18n.T("diff.reviewSlots.addToBatch"), i18n.T("diff.reviewSlots.sessionPlaceholder"), "↵"
}

// write draws the box as everything on the Pulls screen is written in, the
// line under it saying where the comment goes: the two boxes look alike and
// only one reaches GitHub.
func (c *commentComposer) write(gtx C, th *ui.Theme, store *commentStore, target string) D {
	if !c.ready(gtx, store, target) {
		return D{}
	}
	action, prompt, keys := c.words()
	return inlineCard(gtx, th, writeBox{editor: &c.editor, placeholder: prompt, note: c.heading(), action: action, keys: keys, send: &c.add, cancel: &c.cancel, plain: true}.layout)
}

// heading is the box's note: the lines and where they are going.
func (c *commentComposer) heading() string {
	if c.review {
		return i18n.T("diff.reviewSlots.onPullRequest", i18n.Args{"lines": c.lines})
	}
	return i18n.T("diff.reviewSlots.forSession", i18n.Args{"lines": c.lines})
}

// commentBatch is the bar at the foot of a review panel: how many comments
// wait, and the one action that hands them all to the session as one prompt.
// A click on the count unfolds them over it, with a note about the whole
// change. A comment's pencil opens the window's commentEditDialog on it.
type commentBatch struct {
	open        bool
	toggle      ui.Clickable
	fold        ui.Collapse
	list        widget.List
	removes     map[int]*ui.Clickable
	edits       map[int]*ui.Clickable
	over        map[int]*hoverArea
	note        widget.Editor
	clear, send ui.Clickable
	// sending is the batch on its way to the session, still in the store:
	// the session can refuse it after the send left.
	sending *batchSend
}

// batchSend is one send in flight: what to drop once the session took it.
type batchSend struct {
	target string
	sent   []reviewComment
	note   string
	result chan error
}

// batchListMax is the list's max-h-40.
const batchListMax = unit.Dp(160)

// batchNoteMax is the note's max-h-32; a longer note scrolls inside it.
const batchNoteMax = unit.Dp(128)

// batchHoverInk is how much of the foreground stands in for Muted on the bar.
const batchHoverInk = 0.2

// The bar's inset from the panel's edges and from what stands over it, and its
// own padding.
var (
	batchInset = ui.Space(2)
	batchPadX  = ui.Space(2)
	batchPadY  = ui.Space(1.5)
)

// layout draws the bar for target's batch, batchInset from its panel's edges,
// or nothing while it is empty.
func (b *commentBatch) layout(gtx C, th *ui.Theme, store *commentStore, target string, submit func(api.RequestOptions, func(error)) bool, notify func(ui.Toast)) D {
	if !b.waiting(gtx, store, target, submit, notify) {
		return D{}
	}
	return layout.UniformInset(batchInset).Layout(gtx, func(gtx C) D { return b.card(gtx, th, store.list(target)) })
}

// waiting takes the frame's input and answers whether target's batch holds
// anything to draw. submit sends the batch as the session's prompt and reports
// whether one took it; the comments are the one thing here the user typed, so
// they stay until the session has taken them.
func (b *commentBatch) waiting(gtx C, store *commentStore, target string, submit func(api.RequestOptions, func(error)) bool, notify func(ui.Toast)) bool {
	b.update(gtx, store, target, submit, notify)
	if len(store.list(target)) == 0 {
		b.open = false
		return false
	}
	return true
}

// card is the bar itself, over comments.
func (b *commentBatch) card(gtx C, th *ui.Theme, comments []reviewComment) D {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	ground := th.Card
	on := th.On(ground)
	// The theme's Muted, a ghost button's hover, can be Card itself.
	on.Muted = th.Over(ui.Alpha(th.Foreground, batchHoverInk))
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, ground, ui.RadiusLG) },
		func(gtx C) D {
			return layout.Inset{Left: batchPadX, Right: batchPadX, Top: batchPadY, Bottom: batchPadY}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						return b.fold.Layout(gtx, b.open, func(gtx C) D { return b.comments(gtx, on, comments) })
					}),
					layout.Rigid(func(gtx C) D { return b.bar(gtx, on, len(comments)) }),
				)
			})
		},
	)
}

// comments is what the bar unfolds over it: the comments and the note.
func (b *commentBatch) comments(gtx C, th *ui.Theme, comments []reviewComment) D {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(batchListMax))
			return b.rows(gtx, th, comments)
		}),
		ui.VGap(1),
		layout.Rigid(b.noteField(th)),
		ui.VGap(1.5),
	)
}

// update runs the bar's clicks against the store before it is drawn.
func (b *commentBatch) update(gtx C, store *commentStore, target string, submit func(api.RequestOptions, func(error)) bool, notify func(ui.Toast)) {
	b.note.Submit = true
	if b.removes == nil {
		b.removes, b.edits, b.over = map[int]*ui.Clickable{}, map[int]*ui.Clickable{}, map[int]*hoverArea{}
	}
	if b.toggle.Clicked(gtx) {
		b.open = !b.open
	}
	for {
		ev, ok := b.note.Update(gtx)
		if !ok {
			break
		}
		if _, is := ev.(widget.SubmitEvent); is {
			store.addNote(target, b.note.Text())
			b.note.SetText("")
		}
	}
	for id, c := range b.removes {
		if c.Clicked(gtx) {
			store.remove(target, id)
			delete(b.removes, id)
			delete(b.edits, id)
			delete(b.over, id)
		}
	}
	for id, c := range b.edits {
		if c.Clicked(gtx) {
			store.beginEdit(target, id)
		}
	}
	if b.clear.Clicked(gtx) {
		b.drop(store, target)
	}
	b.settle(store)
	if b.send.Clicked(gtx) && b.sending == nil {
		b.sendBatch(store, target, submit, notify)
	}
}

// sendBatch hands target's batch to submit and keeps it in the store until
// settle learns the session took it.
func (b *commentBatch) sendBatch(store *commentStore, target string, submit func(api.RequestOptions, func(error)) bool, notify func(ui.Toast)) {
	comments := store.list(target)
	send := &batchSend{target: target, sent: slices.Clone(comments), note: b.note.Text(), result: make(chan error, 1)}
	if !submit(reviewCommentsRequest(comments, send.note), func(err error) { send.result <- err }) {
		notify(noSessionToast())
		return
	}
	b.sending = send
}

// settle drops the sent comments once the session took them, but for one
// reworded meanwhile, and leaves them all in place when it refused.
func (b *commentBatch) settle(store *commentStore) {
	if b.sending == nil {
		return
	}
	var err error
	select {
	case err = <-b.sending.result:
	default:
		return
	}
	send := b.sending
	b.sending = nil
	if err != nil {
		return
	}
	for _, c := range send.sent {
		store.took(send.target, c)
	}
	if b.note.Text() == send.note {
		b.note.SetText("")
	}
}

func (b *commentBatch) drop(store *commentStore, target string) {
	store.clear(target)
	b.note.SetText("")
}

func (b *commentBatch) rows(gtx C, th *ui.Theme, comments []reviewComment) D {
	lines := make([]layout.Widget, len(comments))
	for i, c := range comments {
		lines[i] = func(gtx C) D { return b.row(gtx, th, c) }
	}
	// The bar stands in the card's own padding, as wide as botMargin.
	return scrolled(gtx, th, &b.list, lines)
}

// row is one comment: where (mono, muted), what (truncated), and its pencil
// and × only while the pointer is on it.
func (b *commentBatch) row(gtx C, th *ui.Theme, c reviewComment) D {
	over, ok := b.over[c.id]
	if !ok {
		over = new(hoverArea)
		b.over[c.id] = over
	}
	over.read(gtx)
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
	children := []layout.FlexChild{
		layout.Rigid(layout.Spacer{Height: ui.IconActionSize}.Layout),
		layout.Rigid(func(gtx C) D {
			if c.path == "" {
				return D{}
			}
			return layout.Inset{Right: ui.Space(2)}.Layout(gtx,
				th.Text(ui.TextXS, path.Base(c.path)+":"+c.lines).Mono().Muted().Layout)
		}),
		layout.Flexed(1, func(gtx C) D {
			l := th.Text(ui.TextXS, strings.ReplaceAll(c.txt, "\n", " "))
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
	}
	if over.over {
		edit := th.Button(clickableAt(b.edits, c.id), "")
		edit.Icon, edit.Variant, edit.Size = icBatchEdit, ui.VariantGhost, ui.SizeIconXS
		remove := th.Button(clickableAt(b.removes, c.id), "")
		remove.Icon, remove.Variant, remove.Size = icBatchRemove, ui.VariantGhost, ui.SizeIconXS
		children = append(children, ui.Gap(2), layout.Rigid(edit.Layout), layout.Rigid(remove.Layout))
	}
	dims := layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	over.watch(gtx, image.Rectangle{Max: dims.Size})
	return dims
}

// noteField is the note box, a line tall until it is written in; Enter adds
// the note to the batch, Shift+Enter is a new line.
func (b *commentBatch) noteField(th *ui.Theme) layout.Widget {
	// A well, the bar itself being the card.
	on := th.On(th.Background)
	return func(gtx C) D {
		return layout.Background{}.Layout(gtx,
			func(gtx C) D { return ui.Fill(gtx, on.Surface, ui.RadiusLG) },
			func(gtx C) D {
				ta := on.Textarea(&b.note, i18n.T("diff.commentBatch.notePlaceholder"))
				ta.Bare, ta.MaxHeight = true, batchNoteMax
				ta.Size, ta.PadX, ta.PadY = ui.TextXS, ui.Space(2), ui.Space(1.5)
				return ta.Layout(gtx)
			},
		)
	}
}

// bar is the count, which opens and shuts the comments, then Clear and Send.
func (b *commentBatch) bar(gtx C, th *ui.Theme, count int) D {
	chevron := icBatchOpen
	if b.open {
		chevron = icChevronDown
	}
	clear := th.Button(&b.clear, i18n.T("diff.commentBatch.clear"))
	clear.Variant, clear.Size = ui.VariantGhost, ui.SizeXS
	send := th.Button(&b.send, i18n.T("diff.commentBatch.send"))
	send.Icon, send.Size = icBatchSend, ui.SizeXS
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D {
			return b.toggle.Layout(gtx, func(gtx C) D {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(layout.Spacer{Height: ui.IconActionSize}.Layout),
					layout.Rigid(func(gtx C) D { return chevron.Layout(gtx, ui.Space(3.5), th.MutedForeground) }),
					ui.Gap(2),
					layout.Rigid(th.Text(ui.TextXS, i18n.T("diff.commentBatch.count", i18n.Args{"count": count})).Truncated().Layout),
				)
			})
		}),
		ui.Gap(2),
		layout.Rigid(clear.Layout),
		ui.Gap(1),
		layout.Rigid(send.Layout),
	)
}

func clickableAt(m map[int]*ui.Clickable, key int) *ui.Clickable {
	c, ok := m[key]
	if !ok {
		c = new(ui.Clickable)
		m[key] = c
	}
	return c
}
