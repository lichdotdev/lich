package markdown

import (
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/op"
	"github.com/go-text/typesetting/segmenter"

	"github.com/lichdotdev/lich/native/ui"
)

// selectUnit is what a selection grows by: the clicks that began it.
type selectUnit int

const (
	byRune selectUnit = iota + 1
	byWord
	byCell
)

// selectGroup is a body's selection: where it began, and where the pointer
// that extends it is. The cells' places are only known to each other through
// the press all of them heard, so the pointer travels in the pixels of the
// cell that press landed in and every other one finds itself in them.
type selectGroup struct {
	// anchored is whether there is a place a drag or a Shift+click extends
	// from: runes from to to of cell anchor, by unit.
	anchored bool
	anchor   int
	from, to int
	unit     selectUnit
	// pressAt is the last press on the body's text, in the pixels of the cell
	// it landed in, stamp when, and pos where the pointer is now, in the same
	// pixels. moved is a pos the cells do not show yet.
	pressAt f32.Point
	stamp   time.Duration
	pos     f32.Point
	moved   bool
	// heard is the last press anywhere in the window, settled the last one the
	// selection answered.
	heard, settled time.Duration
	// kept is a press of this frame that lets no selection go: on Links.Comment,
	// or a right click on the selected text.
	kept bool
}

func (g *selectGroup) moveTo(p f32.Point) { g.pos, g.moved = p, true }

// settleSelection makes the cells show what the frame's events asked for, once
// every cell has heard them: a press outside the text lets the selection go,
// and a pointer that moved extends it.
func (t *markdownText) settleSelection(gtx C, th *ui.Theme) {
	g := &t.group
	if g.heard != g.settled {
		g.settled = g.heard
		if g.stamp != g.heard && !g.kept {
			if t.selected() {
				gtx.Execute(op.InvalidateCmd{})
			}
			t.dropSelection()
		}
	}
	if !g.moved {
		return
	}
	g.moved = false
	if !g.anchored || g.anchor >= len(t.cells) {
		return
	}
	target := t.cellUnder()
	if target < 0 {
		return
	}
	c := t.cells[target]
	from, to := c.unitAt(c.laidContext(gtx), th, g.inCell(c), g.unit)
	t.selectTo(target, from, to)
	gtx.Execute(op.InvalidateCmd{})
}

// laidContext is gtx with the room and scale the cell was laid out with.
func (c *markdownCell) laidContext(gtx C) C {
	gtx.Constraints, gtx.Metric = c.laid.constraints, c.laid.metric
	return gtx
}

// inCell is the group's pointer in c's pixels.
func (g *selectGroup) inCell(c *markdownCell) f32.Point {
	return g.pos.Sub(g.pressAt).Add(c.sel.press)
}

// cellUnder is the cell the pointer is on or, between two, the one before it,
// -1 when no cell heard the press. In a table it is the cell of the pointer's
// row and column.
func (t *markdownText) cellUnder() int {
	g := &t.group
	at := -1
	for i, c := range t.cells {
		if c.sel.pressStamp != g.stamp {
			continue
		}
		y := int(g.inCell(c).Y)
		if at < 0 || y >= c.sel.bounds.Min.Y {
			at = i
		}
		if y >= c.sel.bounds.Min.Y && y < c.sel.bounds.Max.Y {
			break
		}
	}
	if at < 0 || t.cells[at].table == nil {
		return at
	}
	return t.cells[at].tableCellUnder(g).sel.index
}

// tableCellUnder is the cell of c's row in the last column that begins left of
// the pointer, among those that heard the press, as c did: one that arrived
// since does not know where it stands.
func (c *markdownCell) tableCellUnder(g *selectGroup) *markdownCell {
	var under *markdownCell
	for _, cell := range c.table.rows[c.row] {
		if cell.sel.pressStamp == g.stamp && (under == nil || int(g.inCell(cell).X) >= cell.sel.bounds.Min.X) {
			under = cell
		}
	}
	return under
}

// unitAt is the runes a press or a drag at p takes: none by rune, only the
// place between two, the word under it by word, and the whole cell by cell.
func (c *markdownCell) unitAt(gtx C, th *ui.Theme, p f32.Point, unit selectUnit) (from, to int) {
	runes := []rune(c.cellText())
	if unit >= byCell {
		return 0, len(runes)
	}
	geometry := c.geometry(gtx, th.Shaper)
	if unit == byWord {
		return wordAt(runes, geometry.hit(p, true))
	}
	at := 0
	switch {
	case int(p.Y) >= c.sel.bounds.Max.Y && !c.sel.bounds.Empty():
		at = len(runes)
	case int(p.Y) >= c.sel.bounds.Min.Y:
		at = graphemeEdge(runes, geometry.hit(p, false))
	}
	return at, at
}

// graphemeEdge is at, or the end of the character it falls inside of: an emoji
// of several runes, or a letter and its accent, is selected whole.
func graphemeEdge(runes []rune, at int) int {
	var s segmenter.Segmenter
	s.Init(runes)
	for it := s.GraphemeIterator(); it.Next(); {
		g := it.Grapheme()
		if end := g.Offset + len(g.Text); at > g.Offset && at < end {
			return end
		}
	}
	return at
}

// selectTo selects from the group's anchor to runes from to to of cell target.
// Two cells of one table take the rectangle of whole cells between them, as a
// spreadsheet does, and a selection that leaves or enters a table takes its
// rows whole. Anything else goes in reading order.
func (t *markdownText) selectTo(target, from, to int) {
	g := &t.group
	a, b := t.cells[g.anchor], t.cells[target]
	if a.table != nil && a.table == b.table && a != b {
		for _, c := range t.cells {
			c.sel.clear()
			if c.table == a.table && between(c.row, a.row, b.row) && between(c.column, a.column, b.column) {
				c.selectAll()
				c.sel.whole = true
			}
		}
		return
	}
	// first and last are the ends in reading order, start and end their runes
	first, start, last, end := g.anchor, g.from, target, to
	switch {
	case target == g.anchor:
		start, end = min(g.from, from), max(g.to, to)
	case target < g.anchor:
		first, start, last, end = target, from, g.anchor, g.to
	}
	if first != last {
		if c := t.cells[first]; c.table != nil {
			first, start = first-c.column, 0
		}
		if c := t.cells[last]; c.table != nil {
			last += len(c.table.rows[c.row]) - 1 - c.column
			end = utf8.RuneCountInString(t.cells[last].cellText())
		}
	}
	for i, c := range t.cells {
		c.sel.clear()
		if i < first || i > last {
			continue
		}
		c.selectAll()
		c.sel.whole = c.table != nil && first != last
		if i == first {
			c.sel.anchor = min(start, c.sel.caret)
		}
		if i == last {
			c.sel.caret = min(end, c.sel.caret)
		}
	}
}

func (c *markdownCell) selectAll() {
	c.sel.anchor, c.sel.caret = 0, utf8.RuneCountInString(c.cellText())
}

// between is whether v lies from a to b, in either order.
func between(v, a, b int) bool { return v >= min(a, b) && v <= max(a, b) }
