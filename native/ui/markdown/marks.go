package markdown

import (
	"image"
	"slices"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/lichdotdev/lich/native/ui"
)

// markAlpha is how much of the selection's color a mark keeps.
const markAlpha = 0.5

// Passage is a stretch of a body, taken from a selection and kept on its text
// after the selection is gone. Text is what it reads, "" for no passage.
type Passage struct {
	// Body is the key the body is drawn under.
	Body, Text string
	spans      []passageSpan
}

// passageSpan is a passage's text in one cell. It counts what is read, not
// what is drawn: a path found later is drawn as its file's name, and a
// sentence streamed in loses the asterisks that open its bold.
type passageSpan struct {
	cell int
	// at is how many runes of the cell are read before text.
	at   int
	text string
}

// Same is whether p and o are one stretch of one body.
func (p Passage) Same(o Passage) bool { return p.Body == o.Body && slices.Equal(p.spans, o.spans) }

// Marks is the passages a body keeps marked.
type Marks struct {
	Passages []Passage
	// Open takes a click on Passages[i], unless it landed on a link.
	Open func(i int)
	// Active is the index of the passage drawn as a selection, -1 for none.
	// From and To stand at the top of its start and the foot of its end
	// (input.Source.Origin), for what opens beside it.
	Active   int
	From, To event.Tag
}

// cellMark is Marks.Passages[i] in a cell: its runes from to to, and whether
// the passage begins and ends there.
type cellMark struct {
	i, from, to int
	first, last bool
}

// passage is the selection of t, drawn under key.
func (t *markdownText) passage(key string) Passage {
	p := Passage{Body: key, Text: t.selection(readCellGap)}
	for i, c := range t.cells {
		from, to := c.sel.span()
		text := c.visibleText(from, to)
		if text == "" {
			continue
		}
		before := utf8.RuneCountInString(c.visibleText(0, to)) - utf8.RuneCountInString(text)
		p.spans = append(p.spans, passageSpan{cell: i, at: before, text: text})
	}
	return p
}

// Passage is the selection of the body drawn under key.
func (m Cache) Passage(key string) Passage {
	if t, ok := m[key]; ok {
		return t.passage(key)
	}
	return Passage{Body: key}
}

// placeMarks finds the passages of marks that are in the body drawn under
// key, unless the cells hold them already.
func (t *markdownText) placeMarks(key string, marks *Marks) {
	var passages []Passage
	if marks != nil {
		passages = marks.Passages
	}
	if slices.EqualFunc(t.marked, passages, Passage.Same) {
		return
	}
	t.marked = slices.Clone(passages)
	for _, c := range t.cells {
		c.marks = nil
	}
	for i, p := range passages {
		if p.Body != key {
			continue
		}
		for n, s := range p.spans {
			if s.cell >= len(t.cells) {
				continue
			}
			c := t.cells[s.cell]
			if from, to, ok := c.find(s); ok {
				c.marks = append(c.marks, cellMark{i: i, from: from, to: to, first: n == 0, last: n == len(p.spans)-1})
			}
		}
	}
}

// find is where s is drawn in c: at its place, or the nearest one that reads
// the same when the text before it changed.
func (c *markdownCell) find(s passageSpan) (from, to int, ok bool) {
	drawn := c.readRunes()
	read, want := []rune(c.visibleText(0, len(drawn))), []rune(s.text)
	at := nearestRunes(read, want, s.at)
	if at < 0 {
		return 0, 0, false
	}
	end := at + len(want)
	for i, r := range drawn {
		if r.from < r.to && r.from < end && r.to > at {
			if !ok {
				from = i
			}
			to, ok = i+1, true
		}
	}
	return from, to, ok
}

// nearestRunes is the start of the want in text closest to at, -1 for none.
func nearestRunes(text, want []rune, at int) int {
	best := -1
	for i := 0; i+len(want) <= len(text); i++ {
		if (best < 0 || abs(i-at) < abs(best-at)) && slices.Equal(text[i:i+len(want)], want) {
			best = i
		}
	}
	return best
}

// readRange is the runes of visibleText a drawn rune stands for, none for the
// room around code and before a mark.
type readRange struct{ from, to int }

func (c *markdownCell) readRunes() []readRange {
	var out []readRange
	at := 0
	for i, s := range c.spans {
		n := utf8.RuneCountInString(s.Content)
		var d decoration
		if i < len(c.decor) {
			d = c.decor[i]
		}
		start := at
		for k := range n {
			r := readRange{at, at}
			if k >= d.lead && k < n-d.trail {
				switch {
				case d.written != "":
					r = readRange{start, start + utf8.RuneCountInString(d.written)}
				case k == d.lead && d.mention != "":
					r.to += 2 // its @ too
				default:
					r.to++
				}
			}
			out = append(out, r)
			if d.written == "" {
				at = r.to
			}
		}
		if d.written != "" {
			at = start + utf8.RuneCountInString(d.written)
		}
	}
	return out
}

// lines is the box of each line of runes from to to.
func (g *cellGeometry) lines(from, to int) []image.Rectangle {
	var out []image.Rectangle
	for _, b := range g.boxes[min(from, len(g.boxes)):min(to, len(g.boxes))] {
		r := image.Rect(b.x0, b.top, b.x1, b.top+b.height)
		if n := len(out); n > 0 && out[n-1].Min.Y == r.Min.Y {
			out[n-1].Max.X = max(out[n-1].Max.X, r.Max.X)
			continue
		}
		out = append(out, r)
	}
	return out
}

// paintMarks fills the cell's marks under its text, the active one as the
// selection it was, and stands the active one's tags.
func (c *markdownCell) paintMarks(gtx C, th *ui.Theme, l Links) {
	for _, m := range c.marks {
		active := m.i == l.Marks.Active
		fill := th.Over(ui.Alpha(th.Code.Selection, markAlpha))
		if active {
			fill = th.Over(th.Code.Selection)
		}
		lines := c.geometry(gtx, th.Shaper).lines(m.from, m.to)
		for _, r := range lines {
			paint.FillShape(gtx.Ops, fill, clip.Rect(r).Op())
		}
		if !active || len(lines) == 0 {
			continue
		}
		if m.first {
			standTag(gtx, l.Marks.From, lines[0].Min)
		}
		if m.last {
			standTag(gtx, l.Marks.To, lines[len(lines)-1].Max)
		}
	}
}

// standTag puts tag at at, taking no event from what is under it.
func standTag(gtx C, tag event.Tag, at image.Point) {
	defer op.Offset(at).Push(gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(1, 1)}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
}

// markHands lays the hand over the marks, which a click opens.
func (c *markdownCell) markHands(gtx C, th *ui.Theme) {
	for _, m := range c.marks {
		for _, r := range c.geometry(gtx, th.Shaper).lines(m.from, m.to) {
			area := clip.Rect(r).Push(gtx.Ops)
			pointer.CursorPointer.Add(gtx.Ops)
			area.Pop()
		}
	}
}

// openMark opens the mark a click at landed on.
func (c *markdownCell) openMark(gtx C, th *ui.Theme, l Links, at image.Point) {
	if l.Marks == nil || l.Marks.Open == nil {
		return
	}
	g := c.geometry(gtx, th.Shaper)
	for _, m := range c.marks {
		for i := m.from; i < min(m.to, len(g.boxes)); i++ {
			b := g.boxes[i]
			if at.In(image.Rect(b.x0, b.top, b.x1, b.top+b.height)) {
				if c.opener(c.spanOf(i), l) == nil {
					l.Marks.Open(m.i)
				}
				return
			}
		}
	}
}

// spanOf is the span rune i of the cell is in.
func (c *markdownCell) spanOf(i int) int {
	for n, s := range c.spans {
		if i -= utf8.RuneCountInString(s.Content); i < 0 {
			return n
		}
	}
	return len(c.spans)
}
