package main

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

var (
	// chatPadX is the breathing edge of a screen on the island, kept either
	// side of the chat in a pane of any width, and chatBoxMax the widest the
	// composer's box grows under Comfortable: wide enough to hold a long line of code or a
	// paragraph at the prose size without the eye losing its line.
	chatPadX   = ui.Space(6)
	chatBoxMax = unit.Dp(960)
	chatRowGap = ui.Space(3)
	// chatPartGap is the room over a finished turn's answer when its work is
	// open above it, and over the files it changed.
	chatPartGap = ui.Space(3)
	// The room before an answer's first row, under the person's message, and
	// before a turn starts, in the person's message or the day line over it:
	// the turn's rhythm approved in review (2026-11), max(32, 1.8×B) and
	// max(48, 2.8×B) with B the prose size, so the room grows with the font
	// and turns read as groups.
	chatAnswerGapMin = ui.Space(8)
	chatTurnGapMin   = ui.Space(12)
	// chatTopPad keeps the first row clear of the selector floating over the
	// column's top-right corner.
	chatTopPad = 2*balloonInset + chatSwitchItem
	// chatUserShare is how much of the column the person's message may take,
	// mockup A's max-w-[78%].
	chatUserShare   = float32(0.70)
	chatComposerMax = ui.Space(48)
	// chatComposerMin is the text's floor, which makes the box 96 tall with
	// its tools' row.
	chatComposerMin = ui.Space(15)
	// chatComposerPad is under the line under the box: with chatCrumbsPad it
	// stands the line 12 over the island's edge.
	chatComposerPad = ui.Space(1.5)
	// chatComposerGap is the room between the end of the conversation and the
	// top of the composer's box: the last message, and its time under it, never
	// touch the box, whether the list rests on it or is pinned to its end.
	chatComposerGap = ui.Space(6)
	// chatComposerTint is the ToneWait in the box's edge in shell mode, over
	// the box's ground, and chatComposerFillTint in its fill.
	chatComposerTint     float32 = 0.21
	chatComposerFillTint float32 = 0.05
	// chatComposerPadX and chatComposerPadY are the room the text and its
	// placeholder keep from the box's left and top, and the line under the box
	// from its left.
	chatComposerPadX = ui.Space(3)
	chatComposerPadY = ui.Space(3)
)

// chatView is one session's chat, kept across frames.
type chatView struct {
	list             widget.List
	editor           widget.Editor
	send, stop       ui.Clickable
	sendTip, stopTip ui.Tooltip
	// recent is the closed conversations a new chat offers.
	recent chatRecent
	// limit is the usage limit notice in the composer's head.
	limit  chatLimit
	merged ui.Clickable // Close and remove worktree, on the merged line
	picker modelPicker
	// rows brings the conversation's rows in, and seen is the row each key
	// last was, for one that is playing its exit.
	rows ui.Presence
	seen map[string]chatRow
	// folded keeps the rows, and shown the keys enter answered for them, nil
	// to work them out again.
	folded chatRowCache
	shown  []string
	// refold says a fold of the list's own rows was turned, and held that the
	// list stays on the line that opened one while its rows come in.
	refold, held bool
	// keys are the rows of the frame before, run the list's way back to its
	// end, and anchored the message that started the turn, held near the top
	// of the view.
	keys     []string
	run      chatToEnd
	anchored chatAnchor
	// jump is the pill that runs the list back to its end.
	jump ui.Clickable
	// jumpMotion grows the pill in from where it stands.
	jumpMotion panelMotion
	// stamps are the tooltips of the time under each message, by item id.
	stamps map[string]*ui.Tooltip
	// notes are the clicks on a notification's row, by item id and place, and
	// on a notice's Log in.
	tips  map[string]*ui.Tooltip
	notes map[string]*ui.Clickable
	// copies are the copy buttons of the messages, by item id.
	copies map[string]*chatCopy
	folds  map[string]*chatFold
	// diffCells measures the rows of the edits' diffs.
	diffCells chatDiffCells
	// optionMenus are the menus of the option chips, by category.
	optionMenus map[string]*ui.MenuState
	answers     map[chatAnswer]*ui.Clickable
	md          markdown.Cache
	// heights is each row's height as last laid out, and window the stretch
	// of the row being laid out that the viewport can show: a long answer's
	// Markdown skips the blocks above and below it.
	heights map[string]int
	window  markdown.Window
	// files is the checkout's listing the paths in answers are looked up in,
	// and paths what makes them links this frame.
	files remote[*chatFiles]
	paths *markdown.Paths
	// refs is what marks the #numbers in it this frame.
	refs *markdown.Refs
	// mentions marks a channel's @names, nil in a chat.
	mentions *markdown.Mentions
	// artifacts is the session's artifact folder, which an image path in an
	// answer is read from too, and shots the images drawn under the answers.
	artifacts remote[string]
	shots     map[string]*shotControl
	// resolve reads the paths this pane's answers name, through the session
	// resolveAs, and source is the message the frame is drawing.
	resolve   func(string) (chatShot, bool)
	resolveAs string
	source    pictureSource
	// quizzes are the waiting questions' cards, by item id, and asked the
	// last one the keys were handed to.
	quizzes map[string]*chatQuiz
	asked   string
	permit  chatPermit
	// undo is the composer's undo and redo, forgotten when a message is sent.
	undo ui.EditHistory
	// start is the start screen of the chat while it has nothing in it.
	start chatStart
	// queueRows are the controls of the session's queued messages.
	queueRows []chatQueueRow
	// queueSend is the queue's Send now.
	queueSend ui.Clickable
	plan      chatPlanState
	workflow  chatWorkflowState
	// slash is the list of the provider's commands over the composer, which
	// may grow over the conversation up to slashRoom, the pane's height (on
	// the start screen, what is above its composer and the composer).
	slash     chatSlash
	slashRoom int
	// mention is the list of the checkout's paths an @ opens, in the slash
	// list's place.
	mention chatMention
	// refPick is the list of the repository's issues and pull requests a #
	// opens, in the same place.
	refPick chatRefPick
	// tools is the /mcp or /skills panel, in the slash list's place, and
	// search the Ctrl+R search of the messages sent; history is the ↑/↓ walk.
	tools chatTools
	// shells is the background shells' lines in the box.
	shells chatShells
	// children is the tray's group of the sessions this one opened.
	children chatChildGroup
	// subagentsChip is the tray's row of the native subagents running.
	subagentsChip footerWidgets
	// awaitNames, awaitOpen and awaitStop are the tray's controls while the
	// turn waits on other sessions (chat_awaiting.go); openOnEnter is the one
	// waiting on the person that Enter on an empty box opens.
	awaitNames  map[string]*ui.Clickable
	awaitOpen   ui.Clickable
	awaitStop   ui.Clickable
	openOnEnter *sessionView
	// trayH is the tray's height this frame, with the room under it: what
	// opens over the box stands over the tray.
	trayH int
	// queues is whether what Enter sends now waits in the queue.
	queues bool
	// boxTop holds the top left corner of the tray and the box, which the
	// chips' menus open over.
	boxTop  struct{ _ byte }
	search  chatSearch
	history chatHistory
	// attached are the files the next message carries, drawn as cards over
	// the text in cardList; fileCards are the cards' controls, by path in the
	// composer and by item and path in a sent message.
	attached  []backend.Attachment
	cardList  layout.List
	fileCards map[string]*chatFileCard
	// attachPick is the chips' "+", the file picker.
	attachPick ui.Clickable
	attachTip  ui.Tooltip
	// dragging is whether a file drag is over the session, and landing
	// whether a drop on it is still resolving: either draws a ghost card at
	// the end of the cards.
	dragging, landing bool
	// comments are what the next message says of passages of the
	// conversation, in the order they were added, drawn under the cards in
	// commentList; unadded are those the box shut on before they were.
	comments, unadded []*chatComment
	commentList       widget.List
	// commentSel is Comment over a selection, commentBox the box it opens, nil
	// while shut, and view the top left corner of the messages' room.
	commentSel ui.Clickable
	commentBox *chatCommentBox
	view       struct{ _ byte }
	// still is the last click that opened something, lead the room over a
	// conversation shorter than the view.
	still chatStill
	lead  int
	// drafts are what the box held when a "!" command came back to it, the
	// last one the first to return.
	drafts []chatDraft
	// rewind is Edit from here on one of the person's messages, nil for none.
	rewind *chatRewind
	// unsent is a message the backend refused, handed back to the composer,
	// ahead of what was typed since, on the next frame.
	mu     sync.Mutex
	unsent chatMessage
}

type chatFold struct {
	click ui.Clickable
	open  bool
	// arrow is the control of a changed file's row that opens the file.
	arrow    ui.Clickable
	arrowTip ui.Tooltip
	// body folds a thought's text; calls fold a group's calls each, by id,
	// and enter brings in the ones that come once the group is drawn.
	body  ui.Collapse
	calls map[string]*ui.Collapse
	enter ui.Presence
	// turned is when the fold last opened or shut.
	turned time.Time
	// diff is an edit's diff once it was opened.
	diff *chatEditDiff
}

// shut reports whether the fold is folded and done folding, so what it
// hides need not be laid out.
func (f *chatFold) shut(now time.Time) bool {
	return !f.open && now.Sub(f.turned) >= ui.MotionSpan(ui.CollapseDuration)
}

type chatAnswer struct{ item, option string }

func newChatPane() *chatPane {
	p := &chatPane{}
	p.list.Axis = layout.Vertical
	p.cardList.Axis = layout.Horizontal
	p.commentList.Axis = layout.Vertical
	p.editor.Submit = true
	p.md = markdown.Cache{}
	p.heights = map[string]int{}
	p.window = markdown.Window{Top: math.MinInt, Bottom: math.MaxInt}
	p.folds = map[string]*chatFold{}
	p.answers = map[chatAnswer]*ui.Clickable{}
	return p
}

func (v *chatView) optionMenu(category string) *ui.MenuState {
	m, ok := v.optionMenus[category]
	if !ok {
		if v.optionMenus == nil {
			v.optionMenus = map[string]*ui.MenuState{}
		}
		m = new(ui.MenuState)
		v.optionMenus[category] = m
	}
	return m
}

func (v *chatView) stamp(id string) *ui.Tooltip {
	t, ok := v.stamps[id]
	if !ok {
		if v.stamps == nil {
			v.stamps = map[string]*ui.Tooltip{}
		}
		t = new(ui.Tooltip)
		v.stamps[id] = t
	}
	return t
}

// enter takes the conversation's rows into the presence that animates them,
// and answers the keys to draw, in order: the rows, and those that left a
// moment ago. Until the conversation has been read the rows are drawn as they
// are, so a history arriving later does not play as a hundred arrivals.
//
// changed is the first row that may be another than the last call's.
func (v *chatView) enter(now time.Time, rows []chatRow, read bool, changed int) []string {
	if read && v.shown != nil && !v.refold && v.keepsKeys(rows, changed) && !v.rows.Moving() {
		for _, i := range v.folded.ticking {
			v.seen[v.keys[i]] = rows[i]
		}
		for i := changed; i < len(rows); i++ {
			v.seen[v.keys[i]] = rows[i]
		}
		return v.shown
	}
	was := v.shown
	v.shown, v.refold = nil, false
	if v.seen == nil {
		v.seen = map[string]chatRow{}
	}
	keys := make([]string, len(rows))
	for i, r := range rows {
		keys[i] = chatRowKey(r)
		v.seen[keys[i]] = r
	}
	before := v.keys
	v.keys = keys
	if slices.Contains(before, chatLiveKey) && v.list.ScrollToEnd && v.list.Position.BeforeEnd {
		v.leaveOpen(rows, before)
	}
	drawn := make([]string, 0, len(keys))
	for i, r := range rows {
		if r.tucked == "" || v.fold(r.tucked).open {
			drawn = append(drawn, keys[i])
		}
	}
	if !read {
		return drawn
	}
	// A conversation replaced whole, by /new or a history read again on
	// another, lands as it is rather than playing every old row out.
	if len(before) > 0 && !slices.ContainsFunc(keys, func(k string) bool { return slices.Contains(before, k) }) {
		v.rows = ui.Presence{}
	}
	v.shown = v.dry(was, v.rows.Update(now, drawn))
	v.keepPlace(was, v.shown)
	return v.shown
}

// leaveOpen opens the folds of the turn that just ended, the ones not among
// before: the person is up reading it, and it would fold under their eyes.
func (v *chatView) leaveOpen(rows []chatRow, before []string) {
	for _, r := range rows {
		if r.kind == chatRowDone && !slices.Contains(before, r.run) {
			v.fold(r.run).open = true
		}
	}
}

// keepsKeys is whether rows, the same up to changed, go by the keys of the
// last call.
func (v *chatView) keepsKeys(rows []chatRow, changed int) bool {
	if len(rows) != len(v.keys) {
		return false
	}
	for i := changed; i < len(rows); i++ {
		if chatRowKey(rows[i]) != v.keys[i] {
			return false
		}
	}
	return true
}

// rowTop is where row i of shown sits in the viewport, from the list's
// position and the heights its rows last measured.
func (v *chatView) rowTop(shown []string, i int) int {
	pos := v.list.Position
	y := -pos.Offset
	for j := pos.First; j < i; j++ {
		if j >= 0 && j < len(shown) {
			y += v.heights[shown[j]]
		}
	}
	for j := i; j < pos.First; j++ {
		if j >= 0 && j < len(shown) {
			y -= v.heights[shown[j]]
		}
	}
	return y
}

// call is the fold of the group's call id.
func (f *chatFold) call(id string) *ui.Collapse {
	if f.calls == nil {
		f.calls = map[string]*ui.Collapse{}
	}
	c, ok := f.calls[id]
	if !ok {
		c = new(ui.Collapse)
		f.calls[id] = c
	}
	return c
}

// rowFocused is whether the keyboard is on a row that opens, which the box
// leaves it on.
func (v *chatView) rowFocused(gtx C) bool {
	for _, f := range v.folds {
		if f.click.Focused(gtx) {
			return true
		}
	}
	return v.recent.focused(gtx)
}

func (v *chatView) fold(key string) *chatFold {
	f, ok := v.folds[key]
	if !ok {
		f = new(chatFold)
		v.folds[key] = f
	}
	return f
}

func (v *chatView) answer(item, option string) *ui.Clickable {
	k := chatAnswer{item, option}
	c, ok := v.answers[k]
	if !ok {
		c = new(ui.Clickable)
		v.answers[k] = c
	}
	return c
}

// chatScreen draws session sv's conversation over gtx's area, the composer at
// its foot, keys typing into it when the session takes them.
func (u *window) chatScreen(gtx C, sv sessionView, keys bool) {
	u.model.ensureChat(u.ctx, sv.ID)
	p := u.chats.pane(sv.ID)
	items := u.model.chat.of(sv.ID)
	working := chatWorking(sv, u.model.chat.isRunning(sv.ID))
	// The chat's own turn stirs the backdrop, not the session's status: a
	// session reports itself busy while its chat opens, and can stay so.
	u.backdrops.stirOf(sv.ID).keep(gtx.Now, u.model.chat.isRunning(sv.ID), p.editor.Len(), p.start.empty)
	u.chatActs(gtx, p, sv, keys, working, permissionWaiting(items), questionWaiting(items))
	rows, changed := p.folded.rowsOf(items, sv.Kind, working, gtx.Now, turnFold{checkout: sv.path, stop: func(turn int) string {
		end, _ := u.model.chat.endOf(sv.ID, turn)
		return end.StopReason
	}})
	u.terms.readLinkKey(gtx)
	p.paths = u.chatPaths(p, sv, len(items))
	th := u.theme.On(u.theme.Sidebar)
	p.refs = u.chatRefs(th, sv.path)
	p.slashRoom = gtx.Constraints.Max.Y
	list := func(gtx C) D {
		shown := p.enter(gtx.Now, rows, u.model.chat.holds(sv.ID), changed)
		room := p.room(gtx, shown, gtx.Constraints.Max.Y)
		leaving := p.leavingFrom(shown)
		n := len(shown)
		if room > 0 {
			n++
		}
		p.runToEnd(gtx, n)
		// What was just opened grows under the line clicked, the list not
		// following its end meanwhile.
		if p.still.opening(gtx.Now) {
			p.list.Position.BeforeEnd = true
			// Nothing grows over frames under reduced motion: the one the
			// click asked for is enough.
			if !ui.ReduceMotion {
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		beforePos := p.list.Position
		atEnd := !beforePos.BeforeEnd
		resized := false
		drawList := func(lead int) (D, op.CallOp) {
			m := op.Record(gtx.Ops)
			resized = false
			viewport := gtx.Constraints.Max.Y
			d := p.list.List.Layout(gtx, n, func(gtx C, i int) D {
				if i == len(shown) {
					return D{Size: image.Pt(gtx.Constraints.Max.X, room)}
				}
				top := chatTopPad + gtx.Metric.PxToDp(lead)
				if i > 0 {
					top = chatRowTop(gtx, p.seen[shown[i]], p.seen[shown[i-1]])
				}
				if sv.look != "" && underFoldHead(p, shown, i) {
					top = ui.Space(1)
				}
				key := shown[i]
				// The row's Markdown draws only the blocks this row's
				// stretch of the viewport can show, one viewport either side
				// so a scroll lands on drawn blocks.
				p.window = markdown.ViewportWindow(-p.rowTop(shown, i), viewport)
				if i >= leaving {
					defer paint.PushOpacity(gtx.Ops, chatLeavingOpacity).Pop()
				}
				dims := p.rows.LayoutFlat(gtx, key, func(gtx C) D {
					return chatColumn(gtx, u.chatWidth, top, 0, 0, func(gtx C) D {
						if sv.look == "" {
							return u.chatRow(gtx, th, p, sv, p.seen[key])
						}
						return u.botRow(gtx, th, p, sv, shown, i, working)
					})
				})
				moved := dims.Size.Y - p.heights[key]
				resized = resized || max(moved, -moved) > viewport
				p.heights[key] = dims.Size.Y
				return dims
			})
			return d, m.Stop()
		}
		// A conversation shorter than the view rests on the composer: what
		// the view has over, which is what its content leaves, goes above it.
		// The list is laid out with none first, because that is the one
		// measure that lays every row out and so tells their length, and
		// again with the room it left, which is what is drawn.
		// The room over a short conversation does not close up under what was
		// opened, until a row arrives: its row stays, and the rest is a
		// scroll away. The measuring pass is skipped then, which would take
		// the wheel and hold the list at its top.
		var (
			d    D
			call op.CallOp
		)
		lead := p.lead
		if len(shown) > 0 && p.still.rows == len(shown) {
			d, call = drawList(lead)
		} else {
			d, call = drawList(0)
			lead = 0
			if len(shown) > 0 {
				if lead = max(gtx.Constraints.Max.Y-p.list.Position.Length, 0); lead > 0 {
					d, call = drawList(lead)
				}
			}
		}
		p.lead = lead
		call.Add(gtx.Ops)
		p.revealRewind(gtx, shown, d.Size.Y)
		p.scrollbar(gtx, th, shown, room, d)
		p.jumpToLatest(gtx, th, d.Size.Y, u.model.chat.isRunning(sv.ID))
		// A row's window was placed by the height it had before, with a
		// viewport of margin: a row that grew or shrank by more, as an
		// answer's unmeasured blocks do, is drawn again where it now stands.
		if resized {
			gtx.Execute(op.InvalidateCmd{})
		}
		// A row that comes in at no height at the list's end makes Gio
		// count the list as scrolled up, and it would no longer follow the end
		// as the row grows: a list that was at its end stays there while its
		// rows move, unless the person scrolled away from the end. The list is
		// laid out before this reads it, so a shorter First is the wheel
		// moving the person up in this very frame.
		up := p.list.Position.First < beforePos.First
		dragged := p.list.List.Dragging() || p.list.Scrollbar.Dragging()
		if atEnd && p.rows.Moving() && !up && p.list.Position.OffsetLast >= 0 && !dragged {
			p.list.Position.BeforeEnd = false
		}
		if up || dragged {
			p.run = chatToEnd{}
			p.still = chatStill{}
		}
		// Scrolled up, the room under a message sent is given up for its turn.
		if p.list.Position.BeforeEnd && p.run.at.IsZero() {
			p.anchored = chatAnchor{}
		}
		// Once the conversation outgrows the view, where nobody could have
		// scrolled it, it goes to its end and stays there until scrolled up.
		if over := p.list.Position.Length-lead > gtx.Constraints.Max.Y; over != p.list.ScrollToEnd {
			p.list.ScrollToEnd, p.list.Position.BeforeEnd = over, over && (p.held || p.still.rows == len(shown))
			gtx.Execute(op.InvalidateCmd{})
		}
		p.held = p.held && (p.refold || p.rows.Moving())
		u.layoutCommentBox(gtx, th, p, p.slashRoom, gtx.Dp(th.ThinScrollbar(&p.list.Scrollbar).Width()))
		return d
	}
	composer := func(gtx C) D {
		return chatColumn(gtx, u.chatWidth, chatComposerGap, chatComposerPad, 0, func(gtx C) D { return u.chatComposer(gtx, th, p, sv, working) })
	}
	// A turn of the chat's own, not a hook's report, keeps the start screen
	// away: a session reports itself busy while its chat opens.
	if p.start.shows(gtx.Now, p.start.emptyNow(u.model.chat.holds(sv.ID), sv, items) && !u.model.chat.isRunning(sv.ID)) {
		switch {
		case sv.look == "":
			u.chatStartScreen(gtx, th, p, sv, list, composer)
			return
		case p.start.empty:
			u.botStartScreen(gtx, th, p, sv, composer)
			return
		}
		// A bot's has no run that takes it away: the list is drawn at once,
		// and the head and backdrop, drawn before this, once more.
		gtx.Execute(op.InvalidateCmd{})
	}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Flexed(1, list), layout.Rigid(composer))
}

// scrollbar is drawn from the heights the rows measured, not layout.List's
// estimate: a one-line question beside a long answer swings that estimate,
// and the thumb with it, at every scroll. The room past the last row counts.
func (v *chatView) scrollbar(gtx C, th *ui.Theme, shown []string, room int, d D) {
	px := make([]int, len(shown), len(shown)+1)
	for i, key := range shown {
		px[i] = v.heights[key]
	}
	if room > 0 {
		px = append(px, room)
	}
	pos := v.list.Position
	start, end, total := scrollSpan(px, pos.First, pos.Offset, d.Size.Y)
	gtx.Constraints.Min = d.Size
	bar := th.ThinScrollbar(&v.list.Scrollbar)
	layout.E.Layout(gtx, func(gtx C) D { return bar.Layout(gtx, layout.Vertical, start, end) })
	if delta := bar.ScrollDistance(); delta != 0 {
		v.list.Position.Offset += int(delta * float32(total))
		v.list.Position.BeforeEnd = true
		gtx.Execute(op.InvalidateCmd{})
	}
}

// chatColumn centres w on the pane's axis, as wide as the composer's box,
// and inset from its edges by inset; top is above it and bottom under.
func chatColumn(gtx C, choice string, top, bottom, inset unit.Dp, w layout.Widget) D {
	full := gtx.Constraints.Max.X
	width := chatColumnWidth(gtx, full, choice)
	side := gtx.Metric.PxToDp((full-width)/2) + inset
	return layout.Inset{Top: top, Left: side, Right: side, Bottom: bottom}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return w(gtx)
	})
}

// chatColumnWidth is the composer's box in a pane full wide: the pane less
// chatPadX each side, up to the chat width setting's cap.
func chatColumnWidth(gtx C, full int, choice string) int {
	width := full - 2*gtx.Dp(chatPadX)
	if box := chatBox(choice); box > 0 {
		width = min(width, gtx.Dp(box))
	}
	return max(width, 0)
}

// chatActs runs the view's keys and clicks before it is drawn: Enter sends,
// and Esc on an empty editor rejects a waiting permission. A waiting question
// or permission takes the keys to its card, and a message sent past a
// question declines it.
func (u *window) chatActs(gtx C, p *chatPane, sv sessionView, keys, working bool, waiting, asking *backend.ChatItem) {
	p.mu.Lock()
	if !p.unsent.empty() {
		p.restore(p.unsent)
		p.undo.Reset()
	}
	p.unsent = chatMessage{}
	p.mu.Unlock()
	// Before the composer, which holds the keyboard and reads Ctrl+C and
	// Escape: with text selected in the conversation, those are the selection's.
	p.md.SelectionKeys(gtx)
	if typed := u.chats.takeTyped(sv.ID); typed != "" {
		p.editor.Insert(typed)
	}
	files, landing := u.chats.takeAttached(sv.ID)
	p.attached, p.landing = addFiles(p.attached, files), landing
	if m, ok := u.model.chat.takeWithdrawn(sv.ID); ok {
		p.restore(m)
	}
	p.dragging = u.drop.hinting(sv.ID) || *flagDropHint
	u.rewindActs(gtx, p, sv)
	u.attachActs(gtx, p, sv)
	p.cardActs(gtx)
	if m, ok := p.commentActs(gtx, u.theme.Overlays); ok {
		u.sendComment(gtx, p, sv.ID, working, m)
	}
	p.dropQuizzes(asking)
	// as submitChat decides it
	p.queues = asking == nil && u.model.chat.isRunning(sv.ID)
	if asking != nil {
		u.questionActs(gtx, p, sv, asking)
	} else if waiting != nil {
		u.permitActs(gtx, p, sv.ID, waiting)
	}
	// Typing in the box shuts the panel, and so does a click back in it while
	// a field of the panel has the keys, as one outside a popover does.
	if p.tools.opened() && (p.editor.Len() != p.tools.base || p.tools.keyTag(p) != &p.editor && !p.tools.focus && gtx.Focused(&p.editor)) {
		p.tools.shut()
	}
	sent, submit := p.folded.sentOf(u.model.chat.of(sv.ID)), false
	if keys && asking == nil && !p.picker.panel.Opened() && !p.tools.opened() {
		submit = p.search.acts(gtx, &p.editor, sent, u.theme.Overlays)
	}
	p.slash.blocked = !keys || asking != nil || p.picker.panel.Opened() || p.tools.opened() || p.search.open
	p.mention.blocked = p.slash.blocked
	p.refPick.blocked = p.slash.blocked
	if !p.slash.blocked {
		p.slash.act(gtx, &p.editor, u.theme.Overlays)
		p.mention.act(gtx, &p.editor, u.theme.Overlays)
		p.refPick.act(gtx, &p.editor, u.theme.Overlays)
	}
	if keys {
		u.shellsActs(gtx, p, sv.ID)
		u.childrenActs(gtx, p, sv.ID)
		u.subagentsChipActs(gtx, p)
		u.planActs(gtx, p, sv.ID)
		u.toolsActs(gtx, p, sv.ID)
	}
	// The model panel's search holds the keys while the panel is open.
	switch {
	case !keys || p.picker.panel.Opened() || p.tools.opened() || p.search.open:
	case p.focusComment(gtx):
	case asking != nil:
		p.focusQuestion(gtx, asking, p.quiz(asking.ID, asking.Question.Questions))
	case waiting != nil:
		p.focusPermit(gtx, waiting)
	case !gtx.Focused(&p.editor) && !p.rowFocused(gtx):
		gtx.Execute(key.FocusCmd{Tag: &p.editor})
	}
	u.escapeChat(gtx, p, sv.ID, waiting, asking)
	u.queueActs(gtx, p, sv.ID)
	u.composerKeys(gtx, p, sv.ID, sent, keys && asking == nil && !p.search.open)
	if keys && asking == nil {
		u.backgroundKeys(gtx, p, sv.ID)
	}
	u.pasteKeys(gtx, p, sv.ID)
	p.undo.Handle(gtx, &p.editor)
	for {
		ev, ok := p.editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			u.submitChat(gtx, p, sv.ID, working, asking)
		}
	}
	if submit {
		u.submitChat(gtx, p, sv.ID, working, asking)
	}
	if p.send.Clicked(gtx) && !working && !p.search.open && u.sendChat(p, sv.ID) {
		u.sent(gtx, p, sv.ID, working)
	}
	if p.stop.Clicked(gtx) && !u.unholdChat(p, sv.ID) {
		id := sv.ID
		go func() { u.chatFailed(u.client.For(id).ChatCancel(u.ctx, id)) }()
	}
	for k, c := range p.answers {
		if c.Clicked(gtx) {
			u.answerChat(sv.ID, k.item, k.option)
		}
	}
	p.draftBack()
}

// submitChat is Enter in the box: it queues the text while a turn runs, and
// otherwise sends it. It never answers a waiting permission: an Enter meant
// for a message, landing as the box comes, would allow the tool.
func (u *window) submitChat(gtx C, p *chatPane, id string, working bool, asking *backend.ChatItem) {
	switch {
	case asking == nil && p.openOnEnter != nil && p.boxEmpty():
		u.openSession(p.openOnEnter.projectID, p.openOnEnter.ID)
	case asking == nil && u.model.chat.isRunning(id):
		u.queueChat(p, id)
		p.toEnd(gtx.Now)
	case !working || asking != nil:
		if u.sendChat(p, id) {
			u.sent(gtx, p, id, working)
		}
	}
}

// escapeChat runs Esc on the box once the slash list and the panel took
// theirs; the search reads its own on its field, as Claude Code's prompt does: it shuts Edit from here, takes a waiting message
// back, rejects a waiting permission on an empty box, and otherwise stops the
// turn running as Stop does, the box's text kept. A waiting question has the
// keys on its card.
func (u *window) escapeChat(gtx C, p *chatPane, id string, waiting, asking *backend.ChatItem) {
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &p.editor, Name: key.NameEscape})
		if !ok {
			return
		}
		u.theme.Overlays.Took(gtx, ev)
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || p.shutRewind() || u.unholdChat(p, id) {
			continue
		}
		switch {
		case waiting != nil:
			if p.boxEmpty() {
				u.answerChat(id, waiting.ID, permitOption(waiting.Permission, api.PermitRejectOnce))
			}
		case asking == nil && u.model.chat.isRunning(id):
			go func() { u.chatFailed(u.client.For(id).ChatCancel(u.ctx, id)) }()
		}
	}
}

// sendChat hands the composer's message to the agent, once it waited
// chatSendHold, and reports whether it had any; a refused one goes back into
// the composer. /new alone starts an empty conversation instead, /resume
// alone opens the palette on the History of its project and /resume <id> the
// chat on that conversation, and a "!" line runs in the shell.
func (u *window) sendChat(p *chatPane, id string) bool {
	if u.takeShell(p, id) {
		return true
	}
	m := p.composed()
	if m.empty() || (len(m.files) == 0 && u.openTools(p, id, m.text)) {
		return false
	}
	p.clearComposer()
	if m.text == chatResumeCommand && len(m.files) == 0 {
		w := u.model.paletteWorld()
		u.palette.showHistory(turnsAmong(w.sessions), projectOfSession(w.sessions, id))
		return true
	}
	if conv, ok := resumeTarget(m.text); ok && len(m.files) == 0 {
		go func() { u.chatFailed(u.client.For(id).ChatResume(u.ctx, id, conv)) }()
		return true
	}
	if isNewCommand(m.text) && len(m.files) == 0 {
		go func() { u.chatFailed(u.client.For(id).ChatNew(u.ctx, id)) }()
		return true
	}
	// A message sent while the agent's questions wait declines them, and goes
	// at once: Esc there is the questions'.
	if u.model.chat.isRunning(id) {
		u.model.passMerge(id)
		go func() {
			if err := u.client.For(id).ChatPrompt(u.ctx, id, m.text, m.files); err != nil {
				u.chatRefused(p, m, err)
			}
		}()
		return true
	}
	u.holdChat(p, id, m)
	return true
}

func (u *window) answerChat(id, item, option string) {
	if option == "" {
		return
	}
	go func() { u.chatFailed(u.client.For(id).ChatAnswer(u.ctx, id, item, option)) }()
}

func (u *window) chatFailed(err error) {
	if err == nil {
		return
	}
	u.toaster.Show(ui.Toast{ID: "chat.view.failed:" + backend.ErrorText(err), Variant: ui.ToastError, Title: i18n.T("chat.view.failed"), Description: backend.ErrorText(err)})
	u.model.invalidate()
}

// chatComposer is the message field with the provider's chips and Send, or
// Stop while a turn runs, inside its box, and the project and branch with the
// changes under it. Every pane has its own line; only the session the footer
// follows has the context ring.
func (u *window) chatComposer(gtx C, th *ui.Theme, p *chatPane, sv sessionView, working bool) D {
	name := sv.Kind
	if info, ok := u.model.providers.find(sv.Kind); ok && info.name != "" {
		name = info.name
	}
	// The line under the box is the session's own, followed by the footer or
	// not. The context ring belongs to the followed one.
	in := u.footer.shown
	followed := in.sessionID == sv.ID
	if !followed {
		in = u.footer.sessionInput(u.model, sv, in.now)
	}
	l, _ := u.footer.snapshot()
	ft := chatFootSlots(l, in)
	if !followed {
		ft.context = nil
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return u.chatAsking(gtx, th, p, sv) }),
		layout.Rigid(func(gtx C) D { return u.chatPermitting(gtx, th, p, sv) }),
		layout.Rigid(func(gtx C) D { return u.chatWorkflow(gtx, th, p, sv.ID) }),
		layout.Rigid(func(gtx C) D {
			d := u.chatTray(gtx, th, p, sv, working)
			p.trayH = d.Size.Y
			return d
		}),
		layout.Rigid(func(gtx C) D {
			_, shell := p.shellLine(sv.Kind)
			fill := composerFill(th, shell)
			on := th.On(fill)
			hint := u.shownSuggestion(p, sv.ID)
			if hint == "" && p.queues {
				hint = i18n.T("chat.composer.queuePlaceholder")
			}
			if hint == "" {
				hint = i18n.T("chat.composer.placeholder", i18n.Args{"provider": name})
				if bot := sv.botName(); bot != "" {
					hint = i18n.T("chat.composer.botPlaceholder", i18n.Args{"name": bot})
				}
				if c, m, ok := u.model.channels.seatOf(sv.ID); ok {
					hint = i18n.T("bots.channels.seatComposer", i18n.Args{"name": m.Label, "channel": c.Name})
				}
			}
			ta := composerField(on, p, hint)
			ta.Size, ta.Leading = markdown.BodySize, markdown.BodySize*markdown.LineHeightScale
			// the cards and the comments stand over the text, adding to the
			// box's ceiling rather than taking from the text's room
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
			ta.Foot = u.chatChips(on, p, sv, working, ft)
			d := drawComposerBox(gtx, th, p, ta, shell)
			p.slash.refresh(gtx, &p.editor, slashCommands(u.model.chat.commandsOf(sv.ID), sv.Kind), u.theme.Overlays)
			gtx.Constraints.Max.X = d.Size.X
			// the lists open over the tray
			over := op.Offset(image.Pt(0, -p.trayH)).Push(gtx.Ops)
			corner := clip.Rect{Max: image.Pt(1, 1)}.Push(gtx.Ops)
			event.Op(gtx.Ops, &p.boxTop)
			corner.Pop()
			p.slash.layout(gtx, th, p.slashRoom-p.trayH-d.Size.Y-gtx.Dp(2*chatComposerGap))
			files, _, _ := p.files.get()
			p.mention.refresh(gtx, &p.editor, files, nil, u.theme.Overlays)
			p.mention.layout(gtx, th, p.slashRoom-p.trayH-d.Size.Y-gtx.Dp(2*chatComposerGap))
			p.refPick.refresh(gtx, &p.editor, func() []api.Ref { refs, _ := u.model.refs.latest(sv.path); return refs }, u.theme.Overlays)
			p.refPick.layout(gtx, th, p.slashRoom-p.trayH-d.Size.Y-gtx.Dp(2*chatComposerGap))
			over.Pop()
			u.chatToolsPanel(gtx, th, p, sv, working, p.slashRoom-d.Size.Y-gtx.Dp(2*chatComposerGap))
			return d
		}),
		layout.Rigid(func(gtx C) D {
			// on the start screen the line sits on the backdrop, and reads in
			// the foreground
			crumbs, size := th, ui.TextXS
			if p.start.empty {
				bright := *th
				bright.Palette.MutedForeground = th.Foreground
				crumbs = &bright
				// a bot's composer already stands at the foot: its line keeps
				// its size, so nothing moves as the first message goes
				if sv.look == "" {
					size = chatStartCrumbSize
				}
			}
			line := func(gtx C) D { return u.chatCrumbs(gtx, crumbs, sv, in, ft, size) }
			if p.start.empty {
				line = cleared(th, line)
			}
			d := line(gtx)
			p.start.lineH = d.Size.Y
			return d
		}),
	)
}

// cleared draws w over a patch of the pane's ground as wide as w is, so
// small text never lies on the backdrop's dots.
func cleared(th *ui.Theme, w layout.Widget) layout.Widget {
	return func(gtx C) D {
		gtx.Constraints.Min.X = 0
		m := op.Record(gtx.Ops)
		d := w(gtx)
		call := m.Stop()
		if d.Size.Y > 0 {
			paint.FillShape(gtx.Ops, th.Surface, clip.UniformRRect(image.Rectangle{Max: d.Size}, gtx.Dp(ui.RadiusLG)).Op(gtx.Ops))
		}
		call.Add(gtx.Ops)
		return d
	}
}

// clearedPadded is cleared for centred text with no inset of its own: the
// patch reaches past it at the sides, or a dot beside it reads as punctuation.
func clearedPadded(th *ui.Theme, w layout.Widget) layout.Widget {
	return cleared(th, func(gtx C) D {
		return layout.Inset{Left: ui.Space(3), Right: ui.Space(3)}.Layout(gtx, w)
	})
}

// composerFill is the composer's box: Raised, leaning to ToneWait in shell
// mode, where the command runs with no permission check.
func composerFill(th *ui.Theme, shell bool) color.NRGBA {
	if shell {
		return th.Over(ui.Alpha(th.ToneWait, chatComposerFillTint))
	}
	return th.Raised()
}

// composerField is the composer's text, on the theme of its box's fill.
func composerField(on *ui.Theme, p *chatPane, hint string) ui.TextareaStyle {
	ta := on.Textarea(&p.editor, hint)
	ta.Bare, ta.History = true, &p.undo
	ta.MaxHeight, ta.MinHeight = chatComposerMax, chatComposerMin
	ta.PadX, ta.PadY = chatComposerPadX, chatComposerPadY
	return ta
}

// drawComposerBox draws ta on the composer's fill. The box has no edge at rest,
// the caret says where the keyboard is; a file dragged over it and shell mode
// draw one.
func drawComposerBox(gtx C, th *ui.Theme, p *chatPane, ta ui.TextareaStyle, shell bool) D {
	fill := composerFill(th, shell)
	d := layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, fill, ui.RadiusXL) },
		ta.Layout,
	)
	switch {
	case p.dragging:
		dragRing(gtx, th, d.Size)
	case shell:
		ui.InsetBorder(gtx, d.Size, gtx.Dp(ui.RadiusXL), th.Over(ui.Alpha(th.ToneWait, chatComposerTint)))
	}
	return d
}

// chatUser is the person's message, in an Accent balloon against the column's
// right edge, its text
// Markdown as the answers' is; key names it in p's cache.
func (u *window) chatUser(gtx C, th *ui.Theme, p *chatPane, key, text string) D {
	return chatBalloon(gtx, th, func(gtx C) D { return u.userMarkdown(gtx, th.On(th.Accent), p, key, text) })
}

// userMarkdown is the person's text as Markdown at the box's TextSM: the
// renderer sets prose at markdown.BodySize, so the sp are scaled to match.
// Every line they broke stays broken, as they typed it.
func (u *window) userMarkdown(gtx C, th *ui.Theme, p *chatPane, key, text string) D {
	comment := u.commentButton(p, u.theme, gtx.Metric)
	gtx.Metric.PxPerSp *= float32(ui.TextSM) / float32(markdown.BodySize)
	notify := func(t ui.Toast) { u.toaster.Show(t) }
	open := func(url string) { openLink(u.client, notify, url) }
	links := markdown.Links{Open: open, Menu: u.urlMenu(open), Root: &u.root, Paths: p.paths, Refs: p.refs, Mentions: p.mentions, Comment: comment, Marks: p.marks()}
	dims := p.md.LayoutMessageWindow(gtx, th, "user:"+key, hardBreaks(text), links, p.window)
	// the message as typed, for whoever reads the window without seeing it
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	semantic.LabelOp(text).Add(gtx.Ops)
	return dims
}

// hardBreaks ends every line of text that another follows in a Markdown
// hard break, two spaces, except inside a fenced code block: a chat message's
// newline is a new line, where Markdown would fold it into a space.
func hardBreaks(text string) string {
	lines := strings.Split(text, "\n")
	fenced := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if fenced || i == len(lines)-1 || line == "" || lines[i+1] == "" || strings.HasPrefix(strings.TrimSpace(lines[i+1]), "```") {
			continue
		}
		lines[i] = line + "  "
	}
	return strings.Join(lines, "\n")
}

// The prose sizes in chatAnswerGapMin's and chatTurnGapMin's rhythm.
const (
	chatAnswerGapLines = 1.8
	chatTurnGapLines   = 2.8
)

// chatRowTop is the room over row r, prev the row above it; each gap is r's
// alone, so two never stack.
func chatRowTop(gtx C, r, prev chatRow) unit.Dp {
	body := gtx.Metric.PxToDp(gtx.Sp(markdown.BodySize))
	switch {
	case startsTurn(r, prev):
		return max(chatTurnGapMin, chatTurnGapLines*body)
	// The answer's foot, empty at rest, is already the room over the files.
	case r.editAbove, prev.foot && (r.kind == chatRowFiles || r.kind == chatRowEdit):
		return 0
	case r.kind == chatRowFiles, prev.tucked != "" && r.tucked == "":
		return chatPartGap
	case prev.kind == chatRowItem && prev.item.Kind == api.ItemUser && (r.kind != chatRowItem || r.item.Kind != api.ItemUser):
		return max(chatAnswerGapMin, chatAnswerGapLines*body)
	}
	return chatRowGap
}

// startsTurn is whether row r starts a turn after row prev: the person's
// message, or the day line over it; not the message a day line already opened,
// nor a notification right under another, which read as one list of rows.
func startsTurn(r, prev chatRow) bool {
	switch {
	case r.kind == chatRowDay:
		return true
	case r.kind == chatRowItem && r.item.Kind == api.ItemUser:
		return prev.kind != chatRowDay && !(isEnvelope(r) && isEnvelope(prev))
	}
	return false
}

// isEnvelope is whether row r is a notification lich or the harness handed the
// agent: not a task or a request, which stand as a message of the person's and
// start a turn.
func isEnvelope(r chatRow) bool {
	if r.kind != chatRowItem || r.item.Kind != api.ItemUser {
		return false
	}
	if _, ok := parseTaskNotes(r.item.Text); ok {
		return true
	}
	if !strings.HasPrefix(r.item.Text, envelopeOpen) {
		return false
	}
	head, _, _ := strings.Cut(r.item.Text, "\n")
	return !strings.Contains(head, ` kind="request"`) && !strings.Contains(head, ` kind="task"`)
}
