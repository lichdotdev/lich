package markdown

import (
	"image"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/ui"
)

const (
	// multiClick is how close in time presses count as one double or triple
	// click: gesture.Click's doubleClickDuration, which the text fields read.
	multiClick = 400 * time.Millisecond
	// dragSlop is how far a press travels before it selects instead of
	// clicking: gesture.Drag's touchSlop.
	dragSlop = unit.Dp(3)
	// multiClickSlop is how far apart the presses of a double click may land:
	// the pointer rarely stands still between two of them.
	multiClickSlop = unit.Dp(6)
	// selectionSlack is the room past the text a press still lands in, so a
	// glyph overhanging its advance is not clipped.
	selectionSlack = unit.Dp(2)
	// commentLift is the room between Links.Comment and the line it stands over.
	commentLift = unit.Dp(4)
)

// textSelection is the selected runes of one cell, from anchor to caret, and
// the press that is making it. It outlives the cell: a streaming answer
// renders its cells again on every change, and a drag must go on over them.
type textSelection struct {
	anchor, caret int
	// whole is a table cell selected with others of its table: an empty one
	// has no runes to select and still holds its place among them.
	whole   bool
	pressed bool
	// dragged is whether the last press moved past dragSlop: it selected,
	// and a link under it does not open.
	dragged   bool
	pid       pointer.ID
	pressAt   f32.Point
	pressedAt time.Duration
	clicks    int
	// elsewhere hears a press anywhere in the window, which drops the
	// selection unless it lands in bounds, the cell's area.
	elsewhere struct{ _ byte }
	bounds    image.Rectangle
	// keep is where Links.Comment stands, in this cell's pixels: a press on it
	// keeps the selection it is about.
	keep image.Rectangle
	// index is the cell's place among the body's cells, and group what the
	// cells of the body share while a drag runs across them.
	index int
	group *selectGroup
	// press is where the last press anywhere in the window was, in this
	// cell's pixels, and pressStamp when: two cells' presses at one stamp
	// are one point, which gives where the cells stand to each other.
	press      f32.Point
	pressStamp time.Duration
	// menu says whether the menu asked for on menuTarget, a link or a path of
	// this cell, is still open. It is kept here, what a cell keeps when its
	// body is written again.
	menu       func() bool
	menuTarget int
}

func (s *textSelection) empty() bool { return s == nil || s.anchor == s.caret }

func (s *textSelection) clear() { s.anchor, s.caret, s.whole = 0, 0, false }

func (s *textSelection) span() (from, to int) {
	return min(s.anchor, s.caret), max(s.anchor, s.caret)
}

// cellText is the cell's runes as drawn, the room left for marks included.
func (c *markdownCell) cellText() string {
	var b strings.Builder
	for i, s := range c.spans {
		if i < len(c.decor) && c.decor[i].room == roomStrut {
			// a line break or not by the width it was last drawn in
			b.WriteString(strut)
			continue
		}
		b.WriteString(s.Content)
	}
	return b.String()
}

// visibleText is the cell's runes [from, to) without the room the renderer
// leaves around inline code and before a mark: what a person reads there.
func (c *markdownCell) visibleText(from, to int) string {
	var b strings.Builder
	at := 0
	for i, s := range c.spans {
		n := utf8.RuneCountInString(s.Content)
		var d decoration
		if i < len(c.decor) {
			d = c.decor[i]
		}
		if d.written != "" {
			// drawn under another name, it is taken whole
			if from < at+n-d.trail && to > at+d.lead {
				b.WriteString(d.written)
			}
			at += n
			continue
		}
		k := 0
		for _, r := range s.Content {
			if at+k >= from && at+k < to && k >= d.lead && k < n-d.trail {
				// the @ the face stands for goes with the name's first rune
				if k == d.lead && d.mention != "" {
					b.WriteByte('@')
				}
				b.WriteRune(r)
			}
			k++
		}
		at += n
	}
	return b.String()
}

// selectEvents reads the pointer over the cell and the keys a selection
// answers before the cell is drawn.
func (c *markdownCell) selectEvents(gtx C, th *ui.Theme, l Links) {
	s := c.sel
	if s == nil {
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &s.elsewhere, Kinds: pointer.Press})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		s.press, s.pressStamp = e.Position, e.Time
		s.group.heard = e.Time
		if e.Position.Round().In(s.keep) {
			s.group.kept = true
		}
	}
	gtx.Event(pointer.Filter{Target: &s.elsewhere, Kinds: pointer.Release}) // unasked for, Gio may lose it and hold the pointer
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: s, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			c.selectPointer(gtx, th, l, e)
		}
	}
}

func (c *markdownCell) selectPointer(gtx C, th *ui.Theme, l Links, e pointer.Event) {
	s := c.sel
	switch e.Kind {
	case pointer.Press:
		if !e.Buttons.Contain(pointer.ButtonPrimary) {
			s.group.kept = s.group.kept || !s.empty()
			return
		}
		extend := e.Modifiers.Contain(key.ModShift) && s.group.anchored
		switch {
		case extend:
			s.clicks = 0
		case s.clicks > 0 && e.Time-s.pressedAt < multiClick && within(gtx, e.Position.Sub(s.pressAt), multiClickSlop):
			s.clicks++
		default:
			s.clicks = 1
		}
		// a Shift+click selects as a drag does, and opens no link under it
		s.pressed, s.dragged, s.pid, s.pressAt, s.pressedAt = true, extend, e.PointerID, e.Position, e.Time
		if !extend {
			unit := selectUnit(s.clicks)
			from, to := c.unitAt(gtx, th, e.Position, unit)
			s.group.anchored, s.group.anchor, s.group.from, s.group.to, s.group.unit = true, s.index, from, to, unit
		}
		s.group.stamp, s.group.pressAt = e.Time, e.Position
		s.group.moveTo(e.Position)
		if extend {
			gtx.Execute(pointer.GrabCmd{Tag: s, ID: e.PointerID})
		}
	case pointer.Drag:
		if !s.pressed || e.PointerID != s.pid {
			return
		}
		if !s.dragged {
			if within(gtx, e.Position.Sub(s.pressAt), dragSlop) {
				return
			}
			s.dragged = true
			gtx.Execute(pointer.GrabCmd{Tag: s, ID: e.PointerID})
		}
		s.group.moveTo(e.Position)
	case pointer.Release, pointer.Cancel:
		// Links.Comment waits for the press to end, and this frame was laid
		// out from where the press was still on. A cell's first frame hears a
		// Cancel with no press behind it, which must ask for nothing.
		if s.pressed && !s.empty() {
			gtx.Execute(op.InvalidateCmd{})
		}
		if s.pressed && !s.dragged && e.Kind == pointer.Release {
			c.openMark(gtx, th, l, e.Position.Round())
		}
		s.pressed = false
	}
}

// within is whether d is no longer than limit.
func within(gtx C, d f32.Point, limit unit.Dp) bool {
	l := float32(gtx.Dp(limit))
	return d.X*d.X+d.Y*d.Y <= l*l
}

// selectKeys copies the selected text of every cell of t on Ctrl+C (Cmd+C on
// macOS) and drops the selection on Escape. Both are asked for only while
// there is one, so the keys reach a focused field otherwise.
func (t *markdownText) selectKeys(gtx C) {
	for t.selected() {
		ev, ok := gtx.Event(key.Filter{Name: "C", Required: key.ModShortcut}, key.Filter{Name: key.NameEscape})
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Name == key.NameEscape {
			t.dropSelection()
			return
		}
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(t.selection(copiedCellGap)))})
	}
}

// What stands between two cells of a table's row in the selected text: a tab
// on the clipboard, which a spreadsheet pastes as columns, and a bar where the
// text is read or sent, since no font draws a tab.
const (
	copiedCellGap = "\t"
	readCellGap   = " | "
)

// selection is the selected text of every cell of t as read, a line each, the
// cells of one table row on one line with cellGap between them, an empty cell
// among them included.
func (t *markdownText) selection(cellGap string) string {
	if !t.selected() {
		return ""
	}
	var b strings.Builder
	var last *markdownCell
	for _, c := range t.cells {
		if c.sel.empty() && (!c.sel.whole || c.table == nil) {
			continue
		}
		switch {
		case last == nil:
		case c.table != nil && c.table == last.table && c.row == last.row:
			b.WriteString(cellGap)
		default:
			b.WriteByte('\n')
		}
		b.WriteString(c.visibleText(c.sel.span()))
		last = c
	}
	return b.String()
}

func (t *markdownText) dropSelection() {
	for _, c := range t.cells {
		c.sel.clear()
	}
	t.group.anchored = false
}

// DropSelection lets go of the selection in every body of m.
func (m Cache) DropSelection() {
	for _, t := range m {
		t.dropSelection()
	}
}

// commentAt is the first cell of t's selection, where l.Comment stands: -1
// without a Comment or a selection, or while a press is still making it.
func (t *markdownText) commentAt(l Links) int {
	at := -1
	if l.Comment == nil {
		return at
	}
	for i, c := range t.cells {
		if c.sel.pressed {
			return -1
		}
		if at < 0 && !c.sel.empty() {
			at = i
		}
	}
	return at
}

// comment draws l.Comment over the selection's first line when the cell, width
// wide, holds its start, kept inside the cell's width.
func (c *markdownCell) comment(gtx C, th *ui.Theme, l Links, width int) {
	s := c.sel
	if s == nil || l.Comment == nil || s.index != l.commentAt || s.empty() {
		return
	}
	from, _ := s.span()
	g := c.geometry(gtx, th.Shaper)
	if from >= len(g.boxes) {
		return
	}
	b := g.boxes[from]
	inner := gtx
	// the control's own width: a table cell is narrower than it
	inner.Constraints = layout.Constraints{Max: image.Pt(markdownUnbounded, gtx.Constraints.Max.Y)}
	m := op.Record(gtx.Ops)
	d := l.Comment(inner, l.commentOn)
	call := m.Stop()
	left := 0
	if c.view.max > 0 {
		left, width = c.view.min, min(width, c.view.max)
	}
	at := image.Pt(max(min(b.x0, width-d.Size.X), left), b.top-d.Size.Y-gtx.Dp(commentLift))
	s.keep = image.Rectangle{Max: d.Size}.Add(at)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

func (t *markdownText) selected() bool {
	for _, c := range t.cells {
		if !c.sel.empty() {
			return true
		}
	}
	return false
}

// SelectionKeys reads Ctrl+C and Escape for a selection in m. A screen whose
// focused field reads those keys before m is drawn calls it first, so a
// selection gets them: the chat's composer always holds the keyboard.
func (m Cache) SelectionKeys(gtx C) {
	for _, t := range m {
		t.selectKeys(gtx)
	}
}

// paintSelection fills the selected runes' boxes in the code views'
// selection color, under the glyphs.
func (c *markdownCell) paintSelection(gtx C, th *ui.Theme) {
	if c.sel.empty() {
		return
	}
	from, to := c.sel.span()
	g := c.geometry(gtx, th.Shaper)
	fill := th.Over(th.Code.Selection)
	for i := from; i < min(to, len(g.boxes)); i++ {
		b := g.boxes[i]
		paint.FillShape(gtx.Ops, fill, clip.Rect{Min: image.Pt(b.x0, b.top), Max: image.Pt(b.x1, b.top+b.height)}.Op())
	}
}

// selectArea makes size the cell's selectable area, the text cursor over it,
// and draws text inside it; while there is a selection, a press anywhere
// else in the window is heard to drop it.
func (c *markdownCell) selectArea(gtx C, th *ui.Theme, size image.Point, text op.CallOp) {
	if c.sel == nil {
		text.Add(gtx.Ops)
		return
	}
	slack := gtx.Dp(selectionSlack)
	c.sel.bounds = image.Rectangle{Max: size}.Inset(-slack)
	area := clip.Rect(c.sel.bounds).Push(gtx.Ops)
	event.Op(gtx.Ops, c.sel)
	// The text cursor sits on an area of its own under the text: on the one
	// that holds it, every fill drawn over a link or a path would take its
	// cursor from there and hide their hand.
	beam := clip.Rect(c.sel.bounds).Push(gtx.Ops)
	pointer.CursorText.Add(gtx.Ops)
	beam.Pop()
	c.markHands(gtx, th)
	text.Add(gtx.Ops)
	area.Pop()
	// Deferred, the area is laid over the whole window, past the clips of
	// whatever the cell is drawn in, and passes every press on. Every cell
	// hears it, selected or not: the press is how cells find each other.
	m := op.Record(gtx.Ops)
	whole := clip.Rect{Min: image.Pt(-markdownUnbounded, -markdownUnbounded), Max: image.Pt(markdownUnbounded, markdownUnbounded)}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &c.sel.elsewhere)
	pass.Pop()
	whole.Pop()
	op.Defer(gtx.Ops, m.Stop())
}

// wordClass sorts runes into words, spaces and the rest, so a double click
// takes a run of one of them.
// A mark, an accent or the selector of an emoji, goes with the rune it is on.
func wordClass(runes []rune, i int) int {
	for i > 0 && unicode.IsMark(runes[i]) {
		i--
	}
	switch r := runes[i]; {
	case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
		return 0
	case unicode.IsSpace(r):
		return 1
	}
	return 2
}

// wordAt is the run of runes of one class around rune i.
func wordAt(runes []rune, i int) (from, to int) {
	if len(runes) == 0 {
		return 0, 0
	}
	i = min(max(i, 0), len(runes)-1)
	class := wordClass(runes, i)
	from, to = i, i+1
	for from > 0 && wordClass(runes, from-1) == class {
		from--
	}
	for to < len(runes) && wordClass(runes, to) == class {
		to++
	}
	return from, to
}

// keepSelections hands each cell of t, in order, the selection the cell at its
// place had before, so a drag survives a new render. A selection stays only
// while the text up to its end is what it was: a streaming answer grows at
// its end and blinks its caret there.
func (t *markdownText) keepSelections() {
	before := t.cells
	t.cells = cellsOf(t.blocks)
	if g := &t.group; g.anchored {
		g.anchored = g.anchor < min(len(before), len(t.cells)) &&
			samePrefix(before[g.anchor].cellText(), t.cells[g.anchor].cellText(), g.to)
	}
	for i, c := range t.cells {
		if i == len(t.sels) {
			t.sels = append(t.sels, new(textSelection))
		}
		s := t.sels[i]
		c.sel, s.index, s.group = s, i, &t.group
		if i < len(before) {
			c.keepLayout(before[i])
		}
		if s.empty() {
			continue
		}
		_, to := s.span()
		if i >= len(before) || !samePrefix(before[i].cellText(), c.cellText(), to) {
			s.clear()
		}
	}
}

// samePrefix is whether a and b hold the same first n runes.
func samePrefix(a, b string, n int) bool {
	if utf8.RuneCountInString(a) < n || utf8.RuneCountInString(b) < n {
		return false
	}
	return a[:runeBytes(a, n)] == b[:runeBytes(b, n)]
}

// cellsOf is every cell of blocks a selection can be made in, in the order
// they are written: a list's markers are not text.
func cellsOf(blocks []markdownBlock) []*markdownCell {
	var out []*markdownCell
	for i := range blocks {
		b := &blocks[i]
		if b.prose != nil {
			out = append(out, b.prose)
		}
		if b.table != nil {
			for _, row := range b.table.rows {
				out = append(out, row...)
			}
		}
		if b.list != nil {
			for j := range b.list.items {
				out = append(out, cellsOf(b.list.items[j].blocks)...)
			}
		}
		out = append(out, cellsOf(b.blocks)...)
	}
	return out
}
