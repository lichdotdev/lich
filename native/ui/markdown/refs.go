package markdown

import (
	"image"
	"image/color"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// Refs makes the #numbers a body writes in prose marks of the issues and pull
// requests they name: Look answers the mark of one, Open takes it on a click
// with the shortcut modifier (Ctrl, Cmd on macOS), and Tip is what the pointer
// resting on it shows. A number Look does not answer stays plain text.
type Refs struct {
	Look func(number int) (RefMark, bool)
	Open func(number int)
	Tip  func(gtx C, th *ui.Theme, number int) D
	Root *ui.Root
	Held bool
	// Version is what Look answers from: a body marks its numbers again when
	// it changes.
	Version any
}

// RefMark is how a #number is drawn: its state's icon, and the color of both.
type RefMark struct {
	Icon  *icons.Icon
	Color color.NRGBA
}

// refPattern is a #number standing as a word: not inside one (C#1, a&#1;),
// a path or a URL's fragment (page/#1), nor a run of #s (##1).
var refPattern = regexp.MustCompile(`(^|[^\w&/#])#([1-9][0-9]{0,6})\b`)

// splitRefs cuts s around the #numbers it writes: each piece is plain text,
// number 0, or one #number.
func splitRefs(s string) []refPiece {
	found := refPattern.FindAllStringSubmatchIndex(s, -1)
	if found == nil {
		return []refPiece{{text: s}}
	}
	var out []refPiece
	at := 0
	for _, m := range found {
		start := m[3] // the # itself, after the boundary rune
		if start > at {
			out = append(out, refPiece{text: s[at:start]})
		}
		n, _ := strconv.Atoi(s[m[4]:m[5]])
		out = append(out, refPiece{text: s[start:m[5]], number: n})
		at = m[5]
	}
	if at < len(s) {
		out = append(out, refPiece{text: s[at:]})
	}
	return out
}

type refPiece struct {
	text   string
	number int
}

// markRefs gives each #number Look answers its mark, color and the room the
// mark stands in, and forgets the others.
func markRefs(th *ui.Theme, blocks []markdownBlock, look func(int) (RefMark, bool)) {
	eachCell(blocks, func(c *markdownCell) {
		for i := range c.decor {
			d := &c.decor[i]
			if d.ref == 0 {
				continue
			}
			mark, ok := look(d.ref)
			if !ok {
				d.ref = 0
				continue
			}
			d.icon, d.tone = mark.Icon, iconLink
			d.lead += utf8.RuneCountInString(linkIconRoom)
			c.spans[i].Content = linkIconRoom + c.spans[i].Content
			c.spans[i].Color = th.Ink(mark.Color)
			c.spans[i].Font.Weight = font.Medium
		}
	})
}

// eachCell calls f on every cell of blocks: prose, table cells and the blocks
// of lists and quotes.
func eachCell(blocks []markdownBlock, f func(*markdownCell)) {
	for i := range blocks {
		b := &blocks[i]
		if b.prose != nil {
			f(b.prose)
		}
		if b.table != nil {
			for _, row := range b.table.rows {
				for _, c := range row {
					f(c)
				}
			}
		}
		if b.list != nil {
			for j := range b.list.items {
				eachCell(b.list.items[j].blocks, f)
			}
		}
		eachCell(b.blocks, f)
	}
}

// refNumber is the number span i of c names, 0 for none.
func (c *markdownCell) refNumber(i int) int {
	if i >= len(c.decor) {
		return 0
	}
	return c.decor[i].ref
}

// followRef gives span i, a marked #number size big, the pointer and the
// tooltip refs.Tip draws, and reports whether it shows as a link this frame.
func (c *markdownCell) followRef(gtx C, th *ui.Theme, i int, size image.Point, refs *Refs) bool {
	n := c.decor[i].ref
	link := c.follow(gtx, i, size, refs.Held, func() { refs.Open(n) })
	if refs.Tip == nil || refs.Root == nil {
		return link
	}
	if len(c.tips) != len(c.decor) {
		c.tips = make([]ui.Tooltip, len(c.decor))
	}
	th.TooltipCard(refs.Root, &c.tips[i], func(gtx C) D { return refs.Tip(gtx, th, n) }).
		Layout(gtx, func(gtx C) D { return layout.Dimensions{Size: size} })
	return link
}

// refText is s as a span writes it: a #number in prose becomes a span of
// its own, which markRefs marks if it names an issue or a pull request.
func (w *spanWriter) refText(s string) {
	if w.inlineCode || w.cur.Interactive || !strings.Contains(s, "#") {
		w.emit(s)
		return
	}
	for _, p := range splitRefs(s) {
		w.emit(p.text)
		w.decor[len(w.decor)-1].ref = p.number
	}
}
