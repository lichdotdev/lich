package markdown

import (
	"image"
	"image/color"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/x/styledtext"
	"golang.org/x/image/math/fixed"

	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// iconTone is the color a span's mark is drawn in.
type iconTone uint8

const (
	iconMuted iconTone = iota // a file or a folder: MutedForeground
	iconLink                  // a link's mark: the link's color
)

// decoration is what a span is drawn with besides its text: a mark in room
// the text leaves before it, and what it opens. path is the path the span's
// code spells without its line, ":42", url a link's address and ref the
// #number it writes; a span opens at most one of them. Spans of one target are
// one link, lit together. written is the text a copy gives in place of the
// span's own, "" for its own. lead and trail are the runes of room the
// renderer added at the span's ends, which are no text to copy.
type decoration struct {
	icon       *icons.Icon
	tone       iconTone
	path, line string
	url        string
	ref        int
	target     int
	written    string
	// mention is the name of the @name the span writes, "" for any other: its
	// face stands where the @ was.
	mention     string
	lead, trail int
	room        roomKind
	// struck is text written between ~~, drawn with a line through it.
	struck bool
}

// roomKind is a span that holds no text, only room around inline code.
type roomKind uint8

const (
	roomNone  roomKind = iota
	roomStrut          // no width: prose's height, or the line break before the code
	roomLead
	roomTrail
)

const (
	// linkIconRoom, the room before a link's or a file's name, is no-break so
	// no line ends between the mark and the name, and fitMarks repeats it to
	// the mark's width in the name's font.
	linkIconRoom = "\u00a0"
	// strut is a span of no width.
	strut = "\u2060"
	// codePad is the ground inline code has on each side of its text.
	codePad = 4
	// struckAt is how far over the baseline a struck line runs, of the size.
	struckAt = 0.28
	// markSize is the mark's side.
	markSize = 13
	// markGap is the room between a link's or a file's mark and its name.
	markGap = 4
	// markBlank is the empty edge of a mark's square, which may stand over
	// the space before it: a whole space more would push the mark away.
	markBlank = 1
)

// spacesWidth is the width of n no-break spaces of font at pxPerEm.
func spacesWidth(shaper *text.Shaper, f font.Font, pxPerEm, n int) float32 {
	shaper.LayoutString(text.Parameters{Font: f, PxPerEm: fixed.I(pxPerEm), MaxWidth: math.MaxInt32, DisableSpaceTrim: true}, "\u00a0")
	g, _ := shaper.NextGlyph()
	return float32(n) * float32(g.Advance) / 64
}

// besideName is whether span i's mark stands markGap before its name in the
// span's own room, not in the room before inline code.
func (c *markdownCell) besideName(i int) bool {
	return c.decor[i].icon != nil && !c.code[i]
}

// fitMarks gives each mark beside a name the fewest spaces that hold it: a
// space is over twice as wide in a mono font.
func fitMarks(shaper *text.Shaper, blocks []markdownBlock) {
	const em = 1000
	widths := map[font.Font]float32{}
	// spaceOf is the width of a space of f, per unit of size.
	spaceOf := func(f font.Font) float32 {
		w, ok := widths[f]
		if !ok {
			w = spacesWidth(shaper, f, em, 1) / em
			widths[f] = w
		}
		return w
	}
	eachCell(blocks, func(c *markdownCell) {
		c.fitted.width = 0
		for i := range c.decor {
			c.fitRoom(spaceOf, i)
			if !c.besideName(i) {
				continue
			}
			s, d := &c.spans[i], &c.decor[i]
			space := spaceOf(s.Font) * float32(s.Size)
			if space <= 0 {
				continue
			}
			name := string([]rune(s.Content)[d.lead:])
			d.lead = int(math.Ceil(float64((markSize + markGap - markBlank) / space)))
			s.Content = strings.Repeat(linkIconRoom, d.lead) + name
		}
	})
}

// trailOf is the span of the room after the inline code whose strut or text is
// span i, the last span where there is none.
func (c *markdownCell) trailOf(i int) int {
	for i < len(c.decor)-1 && c.decor[i].room != roomTrail {
		i++
	}
	return i
}

// fitRoom sizes the room on either side of inline code to codePad of width,
// the path's mark included, whatever a space of its font measures.
func (c *markdownCell) fitRoom(spaceOf func(font.Font) float32, i int) {
	d := &c.decor[i]
	if d.room != roomLead && d.room != roomTrail {
		return
	}
	want, code := float32(codePad), i-1
	if d.room == roomLead {
		code = i + 1
		if code < len(c.decor) && c.decor[code].icon != nil {
			want += markSize + markGap
		}
	}
	space := spaceOf(c.spans[i].Font)
	if space <= 0 || code < 0 || code >= len(c.spans) {
		return
	}
	// the text's own size at most: a bigger space would raise the line
	n := int(math.Ceil(float64(want / (space * float32(c.spans[code].Size)))))
	size := max(float32(math.Floor(float64(want/(space*float32(n))))), 1)
	if want-float32(math.Ceil(float64(space*size*float32(n)))) >= 1 {
		size++
	}
	c.spans[i].Size = unit.Sp(size)
	c.spans[i].Content = strings.Repeat(linkIconRoom, n)
	if d.room == roomLead {
		d.lead = n
		return
	}
	d.trail = n
}

// fitStruts breaks the line before inline code the wrapper would part from
// one of its rooms: they are spans of their own, to have a width of their own.
func (c *markdownCell) fitStruts(gtx C, shaper *text.Shaper) {
	if c.fitted.width == gtx.Constraints.Max.X && c.fitted.metric == gtx.Metric {
		return
	}
	c.fitted.width, c.fitted.metric = gtx.Constraints.Max.X, gtx.Metric
	if !c.unfit() {
		return
	}
	at := 0
	for i := range c.spans {
		if c.decor[i].room == roomStrut && c.cut(gtx, shaper, i, at) {
			c.spans[i].Content, c.geo = "\n", nil
			if c.cut(gtx, shaper, i, at) {
				c.spans[i].Content, c.geo = strut, nil
			}
		}
		at += utf8.RuneCountInString(c.spans[i].Content)
	}
}

// cut is whether a line ends between the inline code whose strut is span i, at
// rune at, and the room on either side of it.
func (c *markdownCell) cut(gtx C, shaper *text.Shaper, i, at int) bool {
	k := c.trailOf(i)
	if k < i+2 {
		return false
	}
	room := at + 1
	first := room + utf8.RuneCountInString(c.spans[i+1].Content)
	trail := first
	for _, s := range c.spans[i+2 : k] {
		trail += utf8.RuneCountInString(s.Content)
	}
	if c.parted(gtx, shaper, room, first) || c.parted(gtx, shaper, trail-1, trail) {
		return true
	}
	// the wrapper lets a space at a line's end hang narrower than it is
	boxes := c.geometry(gtx, shaper).boxes
	end := trail + utf8.RuneCountInString(c.spans[k].Content)
	return end <= len(boxes) && boxes[end-1].x1-boxes[trail].x0 < gtx.Sp(codePad)
}

// parted is whether runes a and b are drawn on two lines.
func (c *markdownCell) parted(gtx C, shaper *text.Shaper, a, b int) bool {
	boxes := c.geometry(gtx, shaper).boxes
	return b < len(boxes) && boxes[a].top != boxes[b].top
}

// keepLayout hands c the struts and the geometry of was, the cell at its place
// before the body was written again, when nothing that lays it out changed: a
// body streamed in shapes only the cells that grew.
func (c *markdownCell) keepLayout(was *markdownCell) {
	if was.geo == nil || was.align != c.align || was.lineHeight != c.lineHeight || len(was.spans) != len(c.spans) {
		return
	}
	for i, s := range c.spans {
		old := was.spans[i]
		strut := i < len(c.decor) && c.decor[i].room == roomStrut
		if old.Font != s.Font || old.Size != s.Size || !strut && old.Content != s.Content {
			return
		}
	}
	for i := range c.spans {
		c.spans[i].Content = was.spans[i].Content
	}
	c.geo, c.fitted = was.geo, was.fitted
}

// unfit takes back the line breaks fitStruts made, and reports whether the
// cell holds inline code at all.
func (c *markdownCell) unfit() (code bool) {
	for i, d := range c.decor {
		if d.room == roomStrut {
			c.spans[i].Content, c.geo, code = strut, nil, true
		}
	}
	return code
}

// codeGrounds is the ground of each line of inline code, its rooms included.
// A line holding only a room, the text wrapped off it, has none.
func (c *markdownCell) codeGrounds(boxes []runeBox) []image.Rectangle {
	var out []image.Rectangle
	var line image.Rectangle
	text, at := false, 0
	flush := func() {
		if text {
			out = append(out, line)
		}
		line, text = image.Rectangle{}, false
	}
	for i, s := range c.spans {
		n := utf8.RuneCountInString(s.Content)
		if !c.code[i] || c.decor[i].room == roomStrut {
			flush()
			at += n
			continue
		}
		for _, b := range boxes[min(at, len(boxes)):min(at+n, len(boxes))] {
			if !line.Empty() && line.Min.Y != b.top {
				flush()
			}
			line = line.Union(image.Rect(b.x0, b.top, b.x1, b.top+b.height))
			text = text || c.decor[i].room == roomNone && b.x1 > b.x0
		}
		at += n
	}
	flush()
	return out
}

var (
	icFile   = icons.Lucide("file")
	icFolder = icons.Lucide("folder")
	icGitHub = icons.Brand("github")
	icGlobe  = icons.Lucide("globe")
	icLocal  = icons.Lucide("file-text")
)

// linkMark is the mark a link to url wears: GitHub's, a globe for another
// site, a page for a file of this computer, nil for any other.
func linkMark(raw string) *icons.Icon {
	if strings.HasPrefix(raw, "/") {
		return icLocal
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return nil
	}
	if host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."); host == "github.com" {
		return icGitHub
	}
	return icGlobe
}

// pathLike is what a path written in code looks like: no spaces, made of what
// a path is made of, and either with a slash or ending in a short extension.
var pathLike = regexp.MustCompile(`^[~.]{0,2}/?[\w@.+-]+(/[\w@.+-]+)*/?$`)

var fileExtension = regexp.MustCompile(`\.[A-Za-z][A-Za-z0-9]{0,7}$`)

// pathIcon is the folder or file mark for code that spells one path, nil for
// any other code.
func pathIcon(t string) *icons.Icon {
	switch {
	case t == "" || !pathLike.MatchString(t) || strings.Contains(t, "://"):
		return nil
	case strings.HasSuffix(t, "/"):
		return icFolder
	case strings.HasPrefix(t, "/") && !strings.Contains(t[1:], "/") && !fileExtension.MatchString(t):
		// a slash and one bare word is how a slash command is written: /compact
		return nil
	case strings.Contains(t, "/") || fileExtension.MatchString(t):
		return icFile
	}
	return nil
}

// decorate draws what is under or beside the text of each span: the ground of
// inline code, the hover of what opens, and the marks of paths and links. The
// text is laid out invisibly to learn where each span stands.
func (c *markdownCell) decorate(gtx C, th *ui.Theme, l Links) {
	drawn := false
	for i, code := range c.code {
		drawn = drawn || code || (i < len(c.decor) && (c.decor[i].icon != nil || c.decor[i].struck || c.opener(i, l) != nil || c.decor[i].mention != ""))
	}
	if !drawn {
		return
	}
	lit := c.targetEvents(gtx, l)
	if slices.Contains(c.code, true) {
		for _, r := range c.codeGrounds(c.geometry(gtx, th.Shaper).boxes) {
			paint.FillShape(gtx.Ops, codeFill(th), clip.UniformRRect(r, gtx.Dp(ui.RadiusSM)).Op(gtx.Ops))
		}
	}
	spans := make([]styledtext.SpanStyle, len(c.spans))
	for i, span := range c.spans {
		spans[i] = styledtext.SpanStyle{Font: span.Font, Size: span.Size, Color: color.NRGBA{}, Content: span.Content}
	}
	style := styledtext.Text(th.Shaper, spans...)
	style.LineHeight, style.LineHeightScale, style.Alignment = c.lineSize(), c.lineHeightScale(), c.align
	marked, last, line := -1, -1, 0
	style.Layout(gtx, func(gtx layout.Context, i int, dims layout.Dimensions) {
		if dims.Size.X == 0 || dims.Size.Y == 0 {
			return
		}
		if i >= len(c.decor) {
			return
		}
		d := c.decor[i]
		if i != last {
			last, line = i, 0
		} else {
			line++
		}
		if d.struck {
			y := dims.Baseline - int(math.Round(float64(float32(gtx.Sp(c.spans[i].Size))*struckAt)))
			paint.FillShape(gtx.Ops, c.spans[i].Color, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(dims.Size.X, y+gtx.Dp(1))}.Op())
		}
		if c.opener(i, l) != nil {
			c.target(gtx, th, i, line, dims.Size, l, lit[d.target])
		}
		if d.mention != "" && l.Mentions != nil && marked != i {
			marked = i
			side := gtx.Sp(mentionSide)
			at := op.Offset(image.Pt(0, (dims.Size.Y-side)/2)).Push(gtx.Ops)
			l.Mentions.Face(gtx, th, d.mention, gtx.Metric.PxToDp(side))
			at.Pop()
		}
		// a span that wraps is called once per line; its mark belongs to the first
		if d.icon != nil && marked != i {
			marked = i
			tone := th.MutedForeground
			if d.tone == iconLink {
				tone = c.spans[i].Color
			}
			// in sp, as the room it stands in: a body set smaller (the
			// person's balloon) shrinks both
			side := gtx.Sp(markSize)
			var x int
			if c.code[i] {
				x = -side - gtx.Sp(markGap)
			} else {
				room := spacesWidth(th.Shaper, c.spans[i].Font, gtx.Sp(c.spans[i].Size), d.lead)
				x = int(math.Round(float64(room))) - gtx.Sp(markGap) - side
			}
			at := op.Offset(image.Pt(x, (dims.Size.Y-side)/2)).Push(gtx.Ops)
			if d.icon == icFile {
				// a file wears its language's icon, as in the Files tree
				th.FileIcon(d.path, gtx.Metric.PxToDp(side)).Layout(gtx)
			} else {
				d.icon.Layout(gtx, gtx.Metric.PxToDp(side), tone)
			}
			at.Pop()
		}
	})
}
