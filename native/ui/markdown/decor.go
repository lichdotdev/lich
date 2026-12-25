package markdown

import (
	"image"
	"image/color"
	"math"
	"net/url"
	"regexp"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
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
}

const (
	// codeIconRoom is the room two cells of the mono face leave for the mark
	// before a path in code; linkIconRoom, the room before a link's or a file's
	// name, is no-break so no line ends between the mark and the name, and
	// fitMarks repeats it to the mark's width in the name's font.
	codeIconRoom = "\u00a0\u00a0"
	linkIconRoom = "\u00a0"
	// codeTrailRoom is the room after inline code. The word joiner keeps the
	// no-break space off a line's end, where the wrapper lets trailing
	// whitespace hang at no width and the code's ground loses its right edge.
	codeTrailRoom = "\u00a0\u2060"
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

// besideName is whether span i's mark stands markGap before its name, not in
// the cells code leaves a path's.
func (c *markdownCell) besideName(i int) bool {
	d := c.decor[i]
	return d.icon != nil && (d.path == "" || !c.code[i])
}

// fitMarks gives each mark beside a name the fewest spaces that hold it: a
// space is over twice as wide in a mono font.
func fitMarks(shaper *text.Shaper, blocks []markdownBlock) {
	const em = 1000
	eachCell(blocks, func(c *markdownCell) {
		for i := range c.decor {
			if !c.besideName(i) {
				continue
			}
			s, d := &c.spans[i], &c.decor[i]
			space := spacesWidth(shaper, s.Font, em, 1) / em * float32(s.Size)
			if space <= 0 {
				continue
			}
			name := string([]rune(s.Content)[d.lead:])
			d.lead = int(math.Ceil(float64((markSize + markGap - markBlank) / space)))
			s.Content = strings.Repeat(linkIconRoom, d.lead) + name
		}
	})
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
		drawn = drawn || code || (i < len(c.decor) && (c.decor[i].icon != nil || c.opener(i, l) != nil || c.decor[i].mention != ""))
	}
	if !drawn {
		return
	}
	lit := c.targetEvents(gtx, l)
	spans := make([]styledtext.SpanStyle, len(c.spans))
	for i, span := range c.spans {
		spans[i] = styledtext.SpanStyle{Font: span.Font, Size: span.Size, Color: color.NRGBA{}, Content: span.Content}
	}
	style := styledtext.Text(th.Shaper, spans...)
	style.LineHeight, style.LineHeightScale = c.lineSize(), c.lineHeightScale()
	marked, last, line := -1, -1, 0
	style.Layout(gtx, func(gtx layout.Context, i int, dims layout.Dimensions) {
		if dims.Size.X == 0 || dims.Size.Y == 0 {
			return
		}
		if c.code[i] {
			rect := image.Rectangle{Max: dims.Size}.Inset(gtx.Dp(1))
			paint.FillShape(gtx.Ops, codeFill(th), clip.UniformRRect(rect, gtx.Dp(ui.RadiusSM)).Op(gtx.Ops))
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
			x := gtx.Sp(2)
			if c.besideName(i) {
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
