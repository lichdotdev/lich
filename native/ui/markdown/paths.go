package markdown

import (
	"image"
	"slices"

	"gioui.org/op"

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
	// Root, when set, is the window the whole address of a link or a path
	// stands over in a tooltip, and only then is a long address cut.
	Root *ui.Root
	// Menu, when set, takes a right press on a link: at is the line of it
	// pressed, in the window. The link stays lit while open answers true.
	Menu func(url string, at image.Rectangle) (open func() bool)
	// Comment, when set, draws a control for the body's selection while there
	// is one and no press is still making it. The body stands it over the
	// selection's first line, outside its layout, and a press on it keeps the
	// selection.
	Comment func(gtx C, on Passage) D
	// commentAt is the cell Comment stands over, -1 for none, and commentOn
	// the selection it is handed.
	commentAt int
	// message is that the body is one the person sent.
	message   bool
	commentOn Passage
	// Marks, when set, are the passages of the body that stay marked.
	Marks *Marks
}

// Paths makes the paths written in code that Link takes files and folders: each
// reads as its name and opens with Open on a click.
type Paths struct {
	Link func(path string) bool
	// Resolve is a linked path as the checkout holds it and whether it is a
	// folder; nil leaves it as written, a file.
	Resolve func(path string) (full string, dir bool)
	// Open and Menu take the path as written, its :line included: a click and
	// a right press.
	Open func(written string)
	// Menu is Links.Menu for a path.
	Menu func(written string, at image.Rectangle) (open func() bool)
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
