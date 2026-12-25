package markdown

// What a body opens, links, paths and #numbers: how each is named, and the
// pointer over it. A copy always gives the text as written.

import (
	"image"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/x/richtext"

	"github.com/lichdotdev/lich/native/ui"
)

// addressMax is the longest a bare address is drawn, in runes.
const addressMax = 48

var lineSuffix = regexp.MustCompile(`^(.+?)(:(\d+)(?::\d+)?)$`)

// splitLine cuts written, "name.go:42" or "name.go:42:7", into its path and the
// suffix that names the line, "" without one.
func splitLine(written string) (file, suffix string) {
	if m := lineSuffix.FindStringSubmatch(written); m != nil {
		return m[1], m[2]
	}
	return written, ""
}

// SplitLine is the path written spells and the line it names, 0 for none.
func SplitLine(written string) (file string, line int) {
	m := lineSuffix.FindStringSubmatch(written)
	if m == nil {
		return written, 0
	}
	line, _ = strconv.Atoi(m[3])
	return m[1], line
}

// bareAddress is text that reads as a site's address. Past the host it may
// hold blanks, or "google.com/a b" would pass for the site it names.
var bareAddress = regexp.MustCompile(`(?is)^((https?://|www\.)[^\s/?#]+([/?#].*)?|([\p{L}\p{N}-]+\.)+(com|org|net|io|dev|ai|app|co|br|gov|edu)(:\S*)?([/?#].*)?|([\p{L}\p{N}-]+\.)+\p{L}{2,}/.*)$`)

// addressIn is written without what may dress an address in a link's text:
// punctuation, symbols and blanks at its ends, and anywhere what draws nothing.
func addressIn(written string) string {
	drawn := strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector) {
			return -1
		}
		return r
	}, written)
	return strings.TrimFunc(drawn, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) })
}

// sameAddress is whether a and b name one page, the scheme, "www." and a
// last slash aside.
func sameAddress(a, b string) bool {
	canon := func(s string) string {
		if _, rest, ok := strings.Cut(s, "://"); ok {
			s = rest
		}
		host, rest, _ := strings.Cut(s, "/")
		return strings.TrimPrefix(strings.ToLower(host), "www.") + "/" + strings.TrimSuffix(rest, "/")
	}
	return canon(a) == canon(b)
}

// addressText is raw as a bare address is drawn: no https:// nor "www.", and
// no user name, which would read as the site. cut drops the middle of what
// follows the host, never the host.
func addressText(raw string, cut bool) string {
	scheme := ""
	if before, rest, ok := strings.Cut(raw, "://"); ok {
		raw = rest
		if !strings.EqualFold(before, "https") {
			scheme = strings.ToLower(before) + "://"
		}
	}
	end := strings.IndexAny(raw, `/?#\`)
	if end < 0 {
		end = len(raw)
	}
	host, rest := raw[:end], strings.TrimSuffix(raw[end:], "/")
	host = host[strings.LastIndex(host, "@")+1:]
	if bare, ok := strings.CutPrefix(host, "www."); ok && strings.Contains(bare, ".") {
		host = bare
	}
	if strings.ContainsFunc(host, func(r rune) bool { return r > unicode.MaxASCII }) {
		// a letter of another alphabet can pass for a Latin one
		host = url.PathEscape(host)
	}
	out := []rune(rest)
	if room := addressMax - len(scheme) - utf8.RuneCountInString(host); cut && len(out) > max(room, 2) {
		head := max(room/2, 1)
		tail := max(room-1-head, 0)
		out = slices.Concat(out[:head], []rune("…"), out[len(out)-tail:])
	}
	var b strings.Builder
	b.WriteString(scheme + host)
	for _, r := range out {
		if unicode.Is(unicode.Cf, r) {
			// an override would draw the address backwards
			b.WriteString(url.PathEscape(string(r)))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// nameLinks rewrites the spans that open something as they are drawn: a path
// l.Paths finds by its file's name, and a link whose text is an address short,
// showing where it goes.
func nameLinks(th *ui.Theme, blocks []markdownBlock, l Links) {
	if l.Paths != nil {
		namePaths(th, blocks, l.Paths)
	}
	var home func() (string, bool)
	if l.Refs != nil {
		home = l.Refs.Home
	}
	eachCell(blocks, func(c *markdownCell) { c.nameAddresses(l.Root != nil, home) })
}

// namedPath is a linked path as it is drawn.
type namedPath struct {
	full string
	dir  bool
}

// namePaths takes the mark off code that Link does not find and gives its room
// back, so only what names a file or a folder reads as one. A file reads as
// its name, with its folder where the body names two of one name.
func namePaths(th *ui.Theme, blocks []markdownBlock, paths *Paths) {
	found, sharing := map[string]namedPath{}, map[string]map[string]bool{}
	eachCell(blocks, func(c *markdownCell) {
		for i := range c.decor {
			d := &c.decor[i]
			if d.path == "" {
				continue
			}
			if !paths.Link(d.path) {
				d.icon, d.path, d.line, d.target = nil, "", "", 0
				continue
			}
			p := namedPath{full: strings.TrimSuffix(d.path, "/"), dir: strings.HasSuffix(d.path, "/")}
			if paths.Resolve != nil {
				p.full, p.dir = paths.Resolve(d.path)
			}
			found[d.path] = p
			if base := path.Base(p.full); !p.dir {
				if sharing[base] == nil {
					sharing[base] = map[string]bool{}
				}
				sharing[base][p.full] = true
			}
		}
	})
	eachCell(blocks, func(c *markdownCell) {
		for i := len(c.decor) - 1; i >= 0; i-- {
			v := c.decor[i]
			p, ok := found[v.path]
			if !ok || !c.code[i] {
				continue
			}
			label := p.full
			if base := path.Base(p.full); !p.dir {
				label = base
				if len(sharing[base]) > 1 {
					label = path.Join(path.Base(path.Dir(p.full)), base)
				}
			}
			// the name takes no ground: the rest of its code and its rooms go
			c.drop(i+1, c.trailOf(i)+1)
			c.drop(i-2, i)
			i -= 2
			c.namePath(th, i, label, p.dir)
		}
	})
}

// drop takes spans from to to out of the cell.
func (c *markdownCell) drop(from, to int) {
	c.spans = slices.Delete(c.spans, from, to)
	c.code = slices.Delete(c.code, from, to)
	c.decor = slices.Delete(c.decor, from, to)
}

// namePath draws span i, a linked path, as label in the text's own font with
// no ground, its ":42" muted after it.
func (c *markdownCell) namePath(th *ui.Theme, i int, label string, dir bool) {
	d := &c.decor[i]
	s := &c.spans[i]
	s.Content, s.Size = linkIconRoom+label, s.Size*BodySize/smallSize
	s.Font = font.Font{Typeface: th.Sans, Style: s.Font.Style, Weight: font.Medium}
	s.Color = th.Foreground
	c.code[i] = false
	d.icon = icFile
	if dir {
		d.icon = icFolder
	}
	d.written, d.lead, d.trail = d.path, utf8.RuneCountInString(linkIconRoom), 0
	if d.line == "" {
		return
	}
	suffix := s.DeepCopy()
	suffix.Content, suffix.Color, suffix.Font.Weight = d.line, th.MutedForeground, font.Normal
	rest := decoration{path: d.path, line: d.line, target: d.target}
	c.spans = slices.Insert(c.spans, i+1, suffix)
	c.code = slices.Insert(c.code, i+1, false)
	c.decor = slices.Insert(c.decor, i+1, rest)
}

// nameAddresses draws each link whose text is itself an address as
// addressText: of the text where it names the link's own page, of the link
// where it names another, so what is read is where a click goes.
func (c *markdownCell) nameAddresses(cut bool, home func() (string, bool)) {
	for i := 0; i < len(c.decor); i++ {
		d := c.decor[i]
		if d.url == "" {
			continue
		}
		var written strings.Builder
		end := i
		for ; end < len(c.decor) && c.decor[end].target == d.target; end++ {
			written.WriteString(drawnText(c.spans[end], c.decor[end]))
		}
		text := addressIn(written.String())
		if !bareAddress.MatchString(text) {
			continue
		}
		shown := d.url
		switch {
		case sameAddress(text, d.url):
			shown = addressText(text, cut)
		case strings.HasPrefix(d.url, "http"):
			shown = addressText(d.url, cut)
		}
		if cut {
			if short := otherRepo(d.url, home); short != "" && (sameAddress(text, d.url) || strings.HasPrefix(d.url, "http")) {
				shown = short
			}
		}
		if shown == text {
			continue
		}
		i = c.rename(i, end, shown, written.String())
	}
}

// rename draws the link of spans from to end as shown, copying as written,
// and answers its last span. A link that is one run of code stays code between
// its rooms. Any other becomes words, in the style of span from, which is
// words or the strut of the code that opens the link: a room left without the
// rest of its run would be laid out as one.
func (c *markdownCell) rename(from, end int, shown, written string) int {
	if c.decor[from].room == roomStrut && c.trailOf(from) == end-1 {
		code := from + 2
		c.spans[code].Content, c.decor[code].written = shown, written
		c.drop(code+1, end-1)
		return code + 1
	}
	d := c.decor[from]
	if d.room == roomStrut {
		d = c.decor[from+2] // the code's first span holds the link's mark
	}
	d.lead, d.written = 0, written
	if d.icon != nil {
		d.lead = utf8.RuneCountInString(linkIconRoom)
		shown = linkIconRoom + shown
	}
	c.spans[from].Content, c.code[from], c.decor[from] = shown, false, d
	c.drop(from+1, end)
	return from
}

var githubThread = regexp.MustCompile(`^https?://(?:www\.)?github\.com/([\w.-]+/[\w.-]+)/(?:issues|pull)/([1-9]\d*)/?$`)

// otherRepo is raw as "owner/repo #N" when it is the address of an issue or a
// pull request of a repository that is not the checkout's, "" for any other.
// home is nil with no checkout, and unknown until its repository is read.
func otherRepo(raw string, home func() (string, bool)) string {
	m := githubThread.FindStringSubmatch(raw)
	if m == nil {
		return ""
	}
	if home != nil {
		if repo, known := home(); !known || strings.EqualFold(repo, m[1]) {
			return ""
		}
	}
	return m[1] + " #" + m[2]
}

// drawnText is span's text without the room the renderer added.
func drawnText(span richtext.SpanStyle, d decoration) string {
	runes := []rune(span.Content)
	return string(runes[d.lead : len(runes)-d.trail])
}

// spanPointer is whether the pointer is over one line of a span that opens
// something, and a press on it not yet let go: it opens on the release, unless
// the press became a selection. size is the line's, for its menu to go under.
type spanPointer struct {
	over, pressed bool
	size          image.Point
}

// opener is what a click on span i runs, nil for a span that opens nothing.
func (c *markdownCell) opener(i int, l Links) func() {
	if i >= len(c.decor) {
		return nil
	}
	switch d := c.decor[i]; {
	case d.url != "" && l.Open != nil:
		return func() { l.Open(d.url) }
	case d.path != "" && l.Paths != nil && l.Paths.Open != nil:
		return func() { l.Paths.Open(d.path + d.line) }
	case d.ref > 0 && d.icon != nil && l.Refs != nil:
		return func() { l.Refs.Open(d.ref) }
	}
	return nil
}

// menu hands a right press on span i, whose pressed line stands at at in the
// window, to its menu.
func (c *markdownCell) menu(i int, l Links, at image.Rectangle) {
	var open func() bool
	switch d := c.decor[i]; {
	case d.url != "" && l.Menu != nil:
		open = l.Menu(d.url, at)
	case d.path != "" && l.Paths != nil && l.Paths.Menu != nil:
		open = l.Paths.Menu(d.path+d.line, at)
	}
	if open != nil && c.sel != nil {
		c.sel.menu, c.sel.menuTarget = open, c.decor[i].target
	}
}

// targetEvents reads the pointer on every span that opens something before any
// is drawn, so the spans of one link light together, and answers the lit
// targets: those under the pointer and the one whose menu is open.
func (c *markdownCell) targetEvents(gtx C, l Links) map[int]bool {
	if len(c.pointers) != len(c.decor) {
		c.pointers = make([][]*spanPointer, len(c.decor))
		c.tips = make([]ui.Tooltip, len(c.decor))
	}
	lit := map[int]bool{}
	for i := range c.decor {
		open := c.opener(i, l)
		if open == nil {
			continue
		}
		for _, p := range c.pointers[i] {
			c.pointerEvents(gtx, p, i, l, open)
			if p.over {
				lit[c.decor[i].target] = true
			}
		}
	}
	if s := c.sel; s != nil && s.menu != nil {
		if s.menu() {
			lit[s.menuTarget] = true
		} else {
			s.menu = nil
		}
	}
	return lit
}

// pointerEvents reads the pointer on p, a line of span i.
func (c *markdownCell) pointerEvents(gtx C, p *spanPointer, i int, l Links, open func()) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: p, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel | pointer.Press | pointer.Release})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter:
			p.over = true
		case pointer.Leave:
			p.over = false
		case pointer.Cancel:
			p.over, p.pressed = false, false
		case pointer.Press:
			p.pressed = e.Buttons == pointer.ButtonPrimary
			if e.Buttons.Contain(pointer.ButtonSecondary) {
				at := e.WindowPosition.Sub(e.Position).Round()
				c.menu(i, l, image.Rectangle{Min: at, Max: at.Add(p.size)})
			}
		case pointer.Release:
			if p.pressed && !c.dragged() {
				open()
			}
			p.pressed = false
		}
	}
}

// target gives line n of span i, size big, the hand and its tooltip, and draws
// it lit: a ground under a link or a path, an underline under a #number.
func (c *markdownCell) target(gtx C, th *ui.Theme, i, n int, size image.Point, l Links, lit bool) {
	for len(c.pointers[i]) <= n {
		line := new(spanPointer)
		c.pointers[i] = append(c.pointers[i], line)
		// asks for its events in the frame it first stands, not one later
		c.pointerEvents(gtx, line, i, l, c.opener(i, l))
	}
	p := c.pointers[i][n]
	p.size = size
	d := c.decor[i]
	switch {
	case lit && d.ref > 0:
		y := size.Y - gtx.Dp(3)
		paint.FillShape(gtx.Ops, c.spans[i].Color, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(size.X, y+gtx.Dp(1))}.Op())
	case lit:
		paint.FillShape(gtx.Ops, codeFill(th), clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(ui.RadiusSM)).Op(gtx.Ops))
	}
	func() {
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, p)
		pointer.CursorPointer.Add(gtx.Ops)
	}()
	bounds := func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} }
	switch {
	case d.ref > 0:
		if refs := l.Refs; refs.Tip != nil && refs.Root != nil {
			th.TooltipCard(refs.Root, &c.tips[i], func(gtx C) D { return refs.Tip(gtx, th, d.ref) }).Layout(gtx, bounds)
		}
	case l.Root != nil:
		th.Tooltip(l.Root, &c.tips[i], c.wholeAddress(d, l)).Layout(gtx, bounds)
	}
}

// wholeAddress is what d's tooltip says: a link's address, a path with its
// folders.
func (c *markdownCell) wholeAddress(d decoration, l Links) string {
	if d.url != "" {
		return d.url
	}
	full := d.path
	if l.Paths.Resolve != nil {
		full, _ = l.Paths.Resolve(d.path)
	}
	return full + d.line
}
