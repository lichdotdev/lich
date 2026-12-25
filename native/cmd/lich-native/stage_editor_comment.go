package main

// A comment for the session on lines of the file: written in the comment box,
// which floats by them, and marked in the code until it is sent.

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// editorComment is the box on lines of the file: id is the comment of the batch
// it rewords, 0 for a new one.
type editorComment struct {
	commentBox
	id    int
	lines string
	// was is the text the box was opened over.
	was string
	// focus asks for the keyboard until the box has it.
	focus bool
}

// openComment opens the box on lines, over what was left unfiled there, else
// over text.
func (f *fileEditor) openComment(id int, lines, text string) {
	b := &editorComment{id: id, lines: lines, was: text}
	b.wordsOnly = true
	b.start(text, i18n.T("dock.editor.commentPlaceholder"), i18n.T("diff.reviewSlots.addToBatch"))
	if i := slices.IndexFunc(f.unfiled, func(o *editorComment) bool { return o.id == id && o.lines == lines }); i >= 0 {
		b = f.unfiled[i]
		f.unfiled = slices.Delete(f.unfiled, i, i+1)
	}
	b.under, b.focus = true, true
	f.comment = b
}

// commentActs runs what was done in the box and in the bar of the comments
// waiting, and answers whether there is a bar to draw.
func (f *fileEditor) commentActs(gtx C, th *ui.Theme) (waiting bool) {
	f.laid = true
	if f.comment != nil {
		f.boxAct(f.comment.acts(gtx, th.Overlays))
	}
	return f.env.batch != nil && f.env.batch.waiting(gtx, f.env.comments, f.checkout, f.env.submit, f.env.notify)
}

// leaveComment shuts the box as a press outside it does.
func (f *fileEditor) leaveComment() {
	if f.comment != nil {
		f.boxAct(commentLeft)
	}
}

// boxAct carries out act. Words that change nothing, or are gone, leave
// nothing behind.
func (f *fileEditor) boxAct(act commentAct) {
	b, store := f.comment, f.env.comments
	c := reviewComment{id: b.id, path: f.rel, lines: b.lines, txt: b.words()}
	filed := act == commentAdd || act == commentSend
	switch act {
	case commentNone:
		return
	case commentAdd:
		store.keep(f.checkout, c)
	case commentSend:
		if !store.sendAlone(f.checkout, c, f.env.steer, f.env.notify) {
			return
		}
	default:
		switch {
		case c.txt == "" || c.txt == b.was:
		case act == commentLeft && b.id != 0:
			store.keep(f.checkout, c)
		default:
			f.unfiled = append(f.unfiled, b)
		}
	}
	f.comment = nil
	f.focus = f.focus || act != commentLeft
	if f.ed != nil && (filed || b.id != 0) {
		// The lines are selected, and the next key typed would replace them.
		at := f.ed.State().Selection().Main().Head()
		f.selectText(at, at)
	}
}

func (f *fileEditor) selectText(from, to int) {
	_ = f.ed.Dispatch(godemirror.TransactionSpec{Selection: godemirror.SingleSelection(from, to), UserEvent: "select"})
}

// marked are the comments the code shows: the file's, but for the one the box
// is open on, whose lines are selected.
func (f *fileEditor) marked() []reviewComment {
	if f.dir != "" || f.env.comments == nil {
		return nil
	}
	var out []reviewComment
	for _, c := range f.env.comments.list(f.checkout) {
		if c.path == f.rel && (f.comment == nil || f.comment.id != c.id) {
			out = append(out, c)
		}
	}
	return out
}

// commentMarks tints the lines of comments as a selection does, lighter. Lines
// with no text to tint are tinted whole.
func commentMarks(st godemirror.EditorState, comments []reviewComment, selection color.NRGBA) []godemirror.LineDecorationAt {
	tint := ui.Alpha(selection, markdown.MarkAlpha)
	marks := map[int]godemirror.LineDecoration{}
	for _, c := range comments {
		first, last := textLines(st, c.lines)
		blank := strings.TrimSpace(st.Doc()[first.From:last.To]) == ""
		for n := first.Number; n <= last.Number; n++ {
			if blank {
				marks[n] = godemirror.LineDecoration{Background: tint}
				continue
			}
			marks[n] = godemirror.LineDecoration{Spans: []godemirror.Span{{To: utf8.RuneCountInString(st.Line(n).Text), Color: tint}}}
		}
	}
	var out []godemirror.LineDecorationAt
	for n, d := range marks {
		out = append(out, godemirror.LineDecorationAt{Pos: st.Line(n).From, Decoration: d})
	}
	return out
}

// endLines are the first and last line of "19" or "12-30".
func endLines(lines string) (first, last int) {
	if first, last = lineSpan(lines); first == 0 {
		first = last
	}
	return first, last
}

// textLines are the first and last line of lines ("12-30"), kept in the text.
func textLines(st godemirror.EditorState, lines string) (first, last godemirror.Line) {
	from, to := endLines(lines)
	from = min(max(from, 1), st.Lines())
	return st.Line(from), st.Line(min(max(to, from), st.Lines()))
}

// followLines moves the file's comments with their lines as was becomes doc.
func (f *fileEditor) followLines(was, doc string) {
	marked := f.marked()
	boxes := f.unfiled
	if f.comment != nil {
		boxes = append(slices.Clone(boxes), f.comment)
	}
	if len(marked)+len(boxes) == 0 {
		return
	}
	d := diffLines(was, doc)
	for _, c := range marked {
		if at := movedLines(d.kept, c.lines); at != c.lines {
			f.env.comments.moveLines(f.checkout, c.id, at)
		}
	}
	for _, b := range boxes {
		b.lines = movedLines(d.kept, b.lines)
		if b.id != 0 {
			f.env.comments.moveLines(f.checkout, b.id, b.lines)
		}
	}
}

// movedLines is where lines stand in a text whose line i was line kept[i], -1
// for a new one. An end that is gone gives way to what took its place, next to
// the nearest line still there.
func movedLines(kept []int, lines string) string {
	from, to := endLines(lines)
	first, last := slices.Index(kept, from-1), slices.Index(kept, to-1)
	if first < 0 {
		for i, k := range kept {
			if k >= 0 && k < from-1 {
				first = i
			}
		}
		first++
	}
	if last < 0 {
		last = slices.IndexFunc(kept, func(k int) bool { return k > to-1 })
		if last < 0 {
			last = len(kept)
		}
		last--
	}
	first = min(first, len(kept)-1)
	return formatLineRef(first+1, max(first, last)+1)
}

// layoutComment draws the open box under its lines, over them with no room
// there, its left edge on the code's first column. size is the code's; it is
// laid out after the code, whose lines it reads.
func (f *fileEditor) layoutComment(gtx C, th *ui.Theme, size image.Point) {
	b := f.comment
	if b == nil {
		return
	}
	if th.Overlays.Open() {
		// Laid out before the code, a dialog would be under the box. It gives
		// the keyboard back once it is gone.
		b.focus = true
		return
	}
	if b.focus = !gtx.Focused(&b.editor) && b.focus; b.focus {
		gtx.Execute(key.FocusCmd{Tag: &b.editor})
		gtx.Execute(op.InvalidateCmd{})
	}
	first, last := textLines(f.ed.State(), b.lines)
	top, started := f.ed.CoordsAtPos(first.From, 1)
	foot, ended := f.ed.CoordsAtPos(last.To, -1)
	if !started || !ended {
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	// The box keeps its edge from its room's sides, so the room starts that
	// much before the column.
	edge := gtx.Dp(commentBoxEdge)
	x := f.ed.Geometry().TextX - edge
	defer op.Offset(image.Pt(x, 0)).Push(gtx.Ops).Pop()
	gtx.Constraints.Max = image.Pt(size.X-x, size.Y)
	b.layout(gtx, th, f.env.root, image.Rect(edge, top.Min.Y, edge, foot.Max.Y), size.Y)
}

// markTapSlop is how far the pointer may move in a click.
const markTapSlop = unit.Dp(3)

// markTap is a press on the code that may turn out a click on a mark.
type markTap struct {
	down bool
	at   f32.Point
}

// tapMarks opens the comment whose mark is clicked. It only listens: the press
// is the editor's, which puts the cursor there, and one that selects opens
// nothing.
func (f *fileEditor) tapMarks(gtx C, size image.Point) {
	func() {
		defer pointer.PassOp{}.Push(gtx.Ops).Pop()
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &f.markTap)
	}()
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &f.markTap, Kinds: pointer.Press | pointer.Release})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		if e.Kind == pointer.Press {
			f.markTap = markTap{down: e.Buttons == pointer.ButtonPrimary && e.Modifiers == 0, at: e.Position}
			continue
		}
		moved := e.Position.Sub(f.markTap.at)
		slop := float32(gtx.Dp(markTapSlop))
		if f.markTap.down && e.Kind == pointer.Release && max(moved.X, -moved.X, moved.Y, -moved.Y) <= slop {
			f.openMark(e.Position.Round())
			gtx.Execute(op.InvalidateCmd{})
		}
		f.markTap.down = false
	}
}

// openMark opens the last comment marked at a point the cursor was just put.
func (f *fileEditor) openMark(at image.Point) {
	st := f.ed.State()
	main := st.Selection().Main()
	line := st.LineAt(main.Head())
	end, ok := f.ed.CoordsAtPos(line.To, -1)
	past := at.Y >= end.Max.Y || at.Y >= end.Min.Y && at.X > end.Max.X && line.Text != ""
	if !ok || !main.Empty() || past || at.X < f.ed.Geometry().GutterWidth {
		return
	}
	for _, c := range slices.Backward(f.marked()) {
		if first, last := textLines(st, c.lines); first.Number <= line.Number && line.Number <= last.Number {
			f.openComment(c.id, c.lines, c.txt)
			f.selectText(first.From, last.To)
			return
		}
	}
}
