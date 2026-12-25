// Package markdown draws Markdown text: GFM tables and task lists, links handed
// back to the caller, and only the blocks a viewport can show.
package markdown

import (
	"image"
	"image/color"
	"math"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/x/richtext"
	"github.com/lichdotdev/godemirror"

	"github.com/lichdotdev/lich/native/ui"
)

type (
	C = layout.Context
	D = layout.Dimensions
)

const (
	BodySize        = unit.Sp(15)
	LineHeightScale = 1.5
	// markdownHeadingLineHeightScale is GitHub's line-height for headings,
	// which keeps an h1 or h2's rule close to its text.
	markdownHeadingLineHeightScale = 1.25
	// markdownCodeLineHeightScale sets a code block as the code view sets
	// source, on the mono face's own line, about 1.3 of its size, not prose's.
	markdownCodeLineHeightScale = 1.3
)

func markdownProseColor(th *ui.Theme) color.NRGBA {
	return ui.MixOKLab(th.Foreground, th.MutedForeground, 0.35)
}

// markdownText is one rendered Markdown body: its blocks, parsed once per
// text and theme, each keeping the link state it is laid out with.
type markdownText struct {
	src    string
	fg     [3]color.NRGBA
	fonts  [2]font.Typeface
	shaper *text.Shaper
	blocks []markdownBlock
	look   look
	// heights is each block's height as last laid out, 0 for one never laid
	// out.
	heights []int
	// linked is the Paths.Version the path marks were checked against, the
	// Refs.Version the #numbers were marked from, and the Mentions' names.
	linked [3]any
	// highlight is the style the code blocks were highlighted with.
	highlight *godemirror.HighlightStyle
	// copies is each code block's copy button, in the order they are written.
	copies []*codePanel
	// cells are the blocks' cells a selection can be made in, in the order
	// they are written, and sels the selection of each.
	sels  []*textSelection
	cells []*markdownCell
	group selectGroup
	// marked are the passages the cells hold the marks of.
	marked []Passage
}

// markdownBlock is prose, a GFM table, or a list with individually laid-out items.
type markdownBlock struct {
	prose *markdownCell
	table *markdownTable
	list  *markdownList
	// heading is a heading's prose, which sits closer to what it opens than
	// to what is above it.
	heading bool
	// props is a document's frontmatter, drawn in place of prose.
	props []property
	// rule is a thematic break, drawn as a line across the body.
	rule bool
	// quote draws the prose behind a bar, a blockquote; panel draws it on a
	// fill of its own, a code block.
	quote, panel bool
	// nowrap is a panel of a named language: its lines scroll sideways.
	nowrap bool
	// alert is the kind of GitHub alert a quote is, noAlert for a quote.
	alert Alert
	// code is a panel's code as written, and copy its copy button.
	code string
	copy *codePanel
	// diff is the tone of each line of a diff block, nil for other code.
	diff []diffTone
	// blocks is what a quote holds when that is more than paragraphs, each
	// drawn as it is outside one; the quote then has no prose.
	blocks []markdownBlock
	// written is the paths written in code in the block, set on the body's
	// own blocks only: Paths.Shots shows them under the whole block.
	written []string
}

// markdownCell is rendered Markdown and the link state it is laid out with.
type markdownCell struct {
	spans []richtext.SpanStyle
	code  []bool
	// decor is what each span is drawn with besides its text: an underline,
	// a mark before it.
	decor []decoration
	// pointers is the pointer on each span that opens something, by span and
	// by the line it stands on.
	pointers [][]*spanPointer
	// tips is the tooltip of each span that opens something.
	tips  []ui.Tooltip
	state richtext.InteractiveText
	// align is a table cell's column alignment.
	align text.Alignment
	// view is the stretch of the cell a panel scrolled sideways shows, empty
	// for a cell that shows whole.
	view struct{ min, max int }
	// fitted is the room the struts were last placed for.
	fitted struct {
		width  int
		metric unit.Metric
	}
	// lineHeight is the line height scale, LineHeightScale when 0.
	lineHeight float32
	// sel is the cell's selection, nil for text no selection is made in.
	sel *textSelection
	geo *cellGeometry
	// marks are the passages of Links.Marks the cell holds a part of.
	marks []cellMark
	// table is the table the cell stands in, nil outside one, and row and
	// column its place there.
	table       *markdownTable
	row, column int
	// laid is the room and scale the cell was last laid out with.
	laid struct {
		constraints layout.Constraints
		metric      unit.Metric
	}
}

// Cache keeps each body's markdownText by a key of the caller's, so
// a frame does not parse the same text again and a link's hover survives.
type Cache map[string]*markdownText

// BlockGap is the room between blocks.
const BlockGap = 4

// Window is the stretch of a body, in its own pixels, a frame can
// show. A block outside it is not laid out and keeps the height it last had.
type Window struct{ Top, Bottom int }

var whole = Window{Top: math.MinInt, Bottom: math.MaxInt}

// ViewportWindow is the window of a body whose top sits top pixels above
// the viewport's, a viewport of room either side so a scroll lands on drawn
// blocks.
func ViewportWindow(top, viewport int) Window {
	return Window{Top: top - viewport, Bottom: top + 2*viewport}
}

// layout draws src as Markdown; a link clicked lands in open.
func (m Cache) Layout(gtx C, th *ui.Theme, key, src string, open func(url string)) D {
	return m.layout(gtx, th, key, src, Links{Open: open}, whole)
}

// LayoutWindow is layout drawing only the blocks within window.
func (m Cache) LayoutWindow(gtx C, th *ui.Theme, key, src string, open func(url string), window Window) D {
	return m.layout(gtx, th, key, src, Links{Open: open}, window)
}

// LayoutDocumentWindow is LayoutWindow for a file opened to read: a reading
// column, its frontmatter as properties, headings a size up.
func (m Cache) LayoutDocumentWindow(gtx C, th *ui.Theme, key, src string, open func(url string), window Window) D {
	return m.layoutAs(gtx, th, key, src, Links{Open: open}, window, documentLook)
}

// LayoutCompact is Layout with every block's text at TextXS, for Markdown
// among a panel's small facts.
func (m Cache) LayoutCompact(gtx C, th *ui.Theme, key, src string) D {
	return m.layoutAs(gtx, th, key, src, Links{}, whole, compactLook)
}

// LayoutLinks is layout handing what src links to, paths included, to l.
func (m Cache) LayoutLinks(gtx C, th *ui.Theme, key, src string, l Links) D {
	return m.layout(gtx, th, key, src, l, whole)
}

// LayoutLinksWindow is LayoutLinks drawing only the blocks within window.
func (m Cache) LayoutLinksWindow(gtx C, th *ui.Theme, key, src string, l Links, window Window) D {
	return m.layout(gtx, th, key, src, l, window)
}

// LayoutMessageWindow is LayoutLinksWindow for a message the person sent: a
// quote stands close over what they say of it.
func (m Cache) LayoutMessageWindow(gtx C, th *ui.Theme, key, src string, l Links, window Window) D {
	on := *th
	on.Border = th.Over(ui.Alpha(th.Foreground, messageEdge))
	l.message = true
	return m.layoutAs(gtx, &on, key, src, l, window, messageLook)
}

func (m Cache) layout(gtx C, th *ui.Theme, key, src string, l Links, window Window) D {
	return m.layoutAs(gtx, th, key, src, l, window, inlineLook)
}

func (m Cache) layoutAs(gtx C, th *ui.Theme, key, src string, l Links, window Window, lk look) D {
	t := m.text(th, key, src, l, lk)
	t.selectKeys(gtx)
	t.group.kept = false
	if l.commentAt = t.commentAt(l); l.commentAt >= 0 {
		l.commentOn = t.passage(key)
	}
	t.placeMarks(key, l.Marks)
	estimate := t.estimate(gtx)
	y, width, left := 0, gtx.Constraints.Min.X, 0
	if column := gtx.Dp(lk.column); column > 0 && gtx.Constraints.Max.X > column {
		left, gtx.Constraints.Max.X = (gtx.Constraints.Max.X-column)/2, column
	}
	var rules []int
	for i, b := range t.blocks {
		if i > 0 {
			y += gtx.Dp(ui.Space(lk.gapBefore(t.blocks, i)))
		}
		h := t.heights[i]
		if h == 0 {
			h = estimate
		}
		if y+h < window.Top || y > window.Bottom {
			y += h
			continue
		}
		g := gtx
		g.Constraints.Min = image.Point{}
		stack := op.Offset(image.Pt(left, y)).Push(gtx.Ops)
		if b.rule && lk.answers {
			// drawn once the text says how wide the message is
			g.Constraints.Max.X = 0
		}
		dims := b.layout(g, th, l)
		dims.Size.Y += b.layoutShots(g, th, l, dims.Size.Y)
		stack.Pop()
		t.heights[i] = dims.Size.Y
		if b.rule && lk.answers {
			rules = append(rules, y)
		}
		y += dims.Size.Y
		width = max(width, left+dims.Size.X)
	}
	if width == 0 && len(rules) > 0 {
		width = gtx.Constraints.Max.X
	}
	for _, at := range rules {
		g := gtx
		g.Constraints.Max.X = width
		stack := op.Offset(image.Pt(0, at)).Push(gtx.Ops)
		th.Separator(g)
		stack.Pop()
	}
	t.settleSelection(gtx, th)
	return D{Size: image.Pt(width, y)}
}

// text is the cache's entry for key, parsed again when src, the theme or
// the listing paths looks paths up in changes.
func (m Cache) text(th *ui.Theme, key, src string, l Links, lk look) *markdownText {
	t, ok := m[key]
	if !ok {
		t = new(markdownText)
		m[key] = t
	}
	fg := [3]color.NRGBA{markdownProseColor(th), th.Foreground, th.TonePass}
	fonts := [2]font.Typeface{th.Sans, th.Mono}
	var linked [3]any
	if l.Paths != nil {
		linked[0] = l.Paths.Version
	}
	if l.Refs != nil {
		linked[1] = l.Refs.Version
	}
	if l.Mentions != nil {
		linked[2] = strings.Join(l.Mentions.Names, "\n")
	}
	if t.src != src || t.fg != fg || t.fonts != fonts || t.shaper != th.Shaper || t.blocks == nil || t.linked != linked || t.highlight != th.Code.Highlight || t.look != lk {
		// A body streamed in only grows at its last block: every block keeps
		// its height, or the blocks out of the window fall back to the
		// estimate and the body shrinks and grows back frame after frame. The
		// last one keeps the height of its shorter text: dropped, a long table
		// being written fell to the estimate, out of the window placed by its
		// old height, and was skipped at every token.
		kept := t.heights
		if t.fonts != fonts || t.shaper != th.Shaper || t.look != lk || !strings.HasPrefix(src, t.src) {
			kept = nil
		}
		t.src, t.fg, t.fonts, t.shaper, t.look, t.blocks = src, fg, fonts, th.Shaper, lk, renderLook(th, src, lk)
		t.heights, t.linked, t.highlight = make([]int, len(t.blocks)), linked, th.Code.Highlight
		copy(t.heights, kept)
		t.keepCopies()
		setWritten(t.blocks)
		nameLinks(th, t.blocks, l)
		if l.Refs != nil {
			markRefs(th, t.blocks, l.Refs.Look)
		}
		fitMarks(th.Shaper, t.blocks)
		if l.Mentions != nil {
			markMentions(th, t.blocks, l.Mentions.Names)
		}
		t.keepSelections()
		t.marked = nil
	}
	return t
}

// estimate is the height a block not laid out yet is given: the average of
// those that were, or two lines of text.
func (t *markdownText) estimate(gtx C) int {
	sum, measured := 0, 0
	for _, h := range t.heights {
		if h > 0 {
			sum, measured = sum+h, measured+1
		}
	}
	if measured == 0 {
		return 2 * gtx.Sp(BodySize)
	}
	return sum / measured
}

func (b markdownBlock) layout(gtx C, th *ui.Theme, l Links) D {
	if b.table != nil {
		return b.table.layout(gtx, th, l)
	}
	if b.list != nil {
		return b.list.layout(gtx, th, l)
	}
	if b.quote {
		bar, inset := quoteBar, quoteInset
		if l.message {
			bar, inset = MessageQuoteBar, MessageQuoteInset
		}
		return layoutQuote(gtx, b.alert.tone(th), bar, inset, func(gtx C) D {
			if b.alert != noAlert {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return layoutAlertHead(gtx, th, b.alert) }),
					ui.VGap(alertHeadGap),
					layout.Rigid(func(gtx C) D { return layoutBlocks(gtx, th, l, b.blocks, BlockGap) }))
			}
			if b.blocks != nil {
				return layoutBlocks(gtx, th, l, b.blocks, BlockGap)
			}
			return b.prose.layout(gtx, th, l)
		})
	}
	if b.panel {
		return b.layoutPanel(gtx, th, l)
	}
	if b.props != nil {
		return layoutProps(gtx, th, b.props)
	}
	if b.rule {
		return th.Separator(gtx)
	}
	return b.prose.layout(gtx, th, l)
}

func (c *markdownCell) layout(gtx C, th *ui.Theme, l Links) D {
	c.laid.constraints, c.laid.metric = gtx.Constraints, gtx.Metric
	c.fitStruts(gtx, th.Shaper)
	c.selectEvents(gtx, th, l)
	if c.sel != nil {
		c.sel.keep = image.Rectangle{}
	}
	style := richtext.Text(&c.state, th.Shaper, c.spans...)
	style.LineHeight, style.LineHeightScale, style.Alignment = c.lineSize(), c.lineHeightScale(), c.align
	m := op.Record(gtx.Ops)
	c.decorate(gtx, th, l)
	c.paintMarks(gtx, th, l)
	c.paintSelection(gtx, th)
	dims := style.Layout(gtx)
	c.selectArea(gtx, th, dims.Size, m.Stop())
	c.comment(gtx, th, l, dims.Size.X)
	return dims
}

// dragged is whether the press the cell last took became a selection, which
// opens nothing.
func (c *markdownCell) dragged() bool { return c.sel != nil && c.sel.dragged }

// lineSize is what the cell's line height scales: its largest span's size.
// styledtext otherwise scales each line's glyph height, ascent plus descent,
// which is already past the size and differs by font: a body line came to
// about 2.25 times its size, against the composer's 1.5.
func (c *markdownCell) lineSize() unit.Sp {
	var size unit.Sp
	for _, s := range c.spans {
		size = max(size, s.Size)
	}
	return size
}

func (c *markdownCell) lineHeightScale() float32 {
	if c.lineHeight != 0 {
		return c.lineHeight
	}
	return LineHeightScale
}
