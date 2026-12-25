package markdown

import (
	"image"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/lichdotdev/lich/native/ui"
)

// Links is where what a body links to goes: Open takes a clicked URL, and
// Paths, when set, makes the paths written in code links too.
type Links struct {
	Open  func(url string)
	Paths *Paths
	// Refs, when set, marks the #numbers written in prose.
	Refs *Refs
	// Mentions, when set, marks the @names written in prose.
	Mentions *Mentions
	// Quote, when set, draws a control for the body's selection while there
	// is one and no press is still making it, text being what Ctrl+C copies.
	// The body stands it over the selection's first line, outside its
	// layout, and a press on it keeps the selection.
	Quote func(gtx C, text string) D
	// quoteAt is the cell Quote stands over, -1 for none, and quoteText the
	// selection it is handed.
	quoteAt   int
	quoteText string
}

// Paths makes the paths written in code that Link takes open with Open on a
// click with the shortcut modifier (Ctrl, Cmd on macOS), as a terminal's do.
// Held is that modifier held down: only then does the hovered one underline
// and take a hand, so prose reads as prose until it is asked to link.
type Paths struct {
	Link func(path string) bool
	Open func(path string)
	Held bool
	// Version is what Link answers from, a comparable value such as the
	// listing's pointer: a body checks its path marks again when it changes.
	Version any
	// Shots, when set, lays out under a block what the paths written in code
	// in it show, an image's picture say: written is each of them once, in
	// order, whether Link finds it or not. A zero size adds nothing.
	Shots func(gtx C, th *ui.Theme, written []string) D
}

// setWritten gives each block the paths written in code anywhere in it, for
// Paths.Shots. Read before unmarkUnlinked, which forgets the ones Link does
// not find.
func setWritten(blocks []markdownBlock) {
	for i := range blocks {
		blocks[i].written = blockPaths(&blocks[i], nil)
	}
}

func blockPaths(b *markdownBlock, seen []string) []string {
	if b.prose != nil {
		seen = b.prose.writtenPaths(seen)
	}
	if b.table != nil {
		for _, row := range b.table.rows {
			for _, c := range row {
				seen = c.writtenPaths(seen)
			}
		}
	}
	if b.list != nil {
		for _, item := range b.list.items {
			for j := range item.blocks {
				seen = blockPaths(&item.blocks[j], seen)
			}
		}
	}
	for j := range b.blocks {
		seen = blockPaths(&b.blocks[j], seen)
	}
	return seen
}

func (c *markdownCell) writtenPaths(seen []string) []string {
	for _, d := range c.decor {
		if d.path != "" && !slices.Contains(seen, d.path) {
			seen = append(seen, d.path)
		}
	}
	return seen
}

// layoutShots lays out Paths.Shots of what b writes, top pixels down, and is
// the height it adds, the gap over it included.
func (b markdownBlock) layoutShots(gtx C, th *ui.Theme, l Links, top int) int {
	if l.Paths == nil || l.Paths.Shots == nil || len(b.written) == 0 {
		return 0
	}
	gap := gtx.Dp(ui.Space(BlockGap))
	stack := op.Offset(image.Pt(0, top+gap)).Push(gtx.Ops)
	dims := l.Paths.Shots(gtx, th, b.written)
	stack.Pop()
	if dims.Size.Y == 0 {
		return 0
	}
	return gap + dims.Size.Y
}

// unmarkUnlinked takes the file or folder mark off code that Link does not
// find and gives its room back: with a listing to look in, only code that
// names something there wears one, not a branch, a repository or a dotted
// name that only looks like a path.
func unmarkUnlinked(blocks []markdownBlock, link func(string) bool) {
	for i := range blocks {
		b := &blocks[i]
		if b.prose != nil {
			b.prose.unmarkUnlinked(link)
		}
		if b.table != nil {
			for _, row := range b.table.rows {
				for _, c := range row {
					c.unmarkUnlinked(link)
				}
			}
		}
		if b.list != nil {
			for j := range b.list.items {
				unmarkUnlinked(b.list.items[j].blocks, link)
			}
		}
		unmarkUnlinked(b.blocks, link)
	}
}

func (c *markdownCell) unmarkUnlinked(link func(string) bool) {
	for i := range c.decor {
		d := &c.decor[i]
		if d.path == "" || link(d.path) {
			continue
		}
		d.icon, d.path = nil, ""
		d.lead--
		c.spans[i].Content = "\u00a0" + strings.TrimPrefix(c.spans[i].Content, codeIconRoom)
	}
}

// pathPointer is whether the pointer is over a path's span, and the
// modifiers its last event there held.
type pathPointer struct {
	over bool
	mods key.Modifiers
	// pressed is a shortcut press on the path not yet let go: the path
	// opens on its release, unless the press became a selection.
	pressed bool
}

// followPath gives span i, a path size big, the pointer: it opens with Open.
func (c *markdownCell) followPath(gtx C, i int, size image.Point, paths *Paths) bool {
	path := c.decor[i].path
	return c.follow(gtx, i, size, paths.Held, func() { paths.Open(path) })
}

// follow gives span i, size big, the pointer: open runs on a shortcut click
// that selected nothing while held, and it reports whether the span shows as
// a link this frame.
func (c *markdownCell) follow(gtx C, i int, size image.Point, held bool, open func()) bool {
	if len(c.paths) != len(c.decor) {
		c.paths = make([]pathPointer, len(c.decor))
	}
	p := &c.paths[i]
	kinds := pointer.Enter | pointer.Leave | pointer.Cancel | pointer.Move
	if held || p.pressed {
		// Taken only while it opens, so the span is no click target to
		// anything that reads them otherwise.
		kinds |= pointer.Press | pointer.Release
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: p, Kinds: kinds})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		p.mods = e.Modifiers
		switch e.Kind {
		case pointer.Enter, pointer.Move:
			p.over = true
		case pointer.Leave:
			p.over = false
		case pointer.Cancel:
			p.over, p.pressed = false, false
		case pointer.Press:
			p.pressed = e.Buttons.Contain(pointer.ButtonPrimary) && e.Modifiers.Contain(key.ModShortcut)
		case pointer.Release:
			if p.pressed && !c.dragged() {
				open()
			}
			p.pressed = false
		}
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, p)
	// Held alone can outlive the key: a release the frame never read, the
	// stage given to the file a click opened, leaves it set.
	link := p.over && held && p.mods.Contain(key.ModShortcut)
	if link {
		pointer.CursorPointer.Add(gtx.Ops)
	}
	return link
}

// Written is the paths written in code in the body cached under key, each
// once, in the order they are read.
func (m Cache) Written(key string) []string {
	t := m[key]
	if t == nil {
		return nil
	}
	var all []string
	for i := range t.blocks {
		for _, w := range t.blocks[i].written {
			if !slices.Contains(all, w) {
				all = append(all, w)
			}
		}
	}
	return all
}
