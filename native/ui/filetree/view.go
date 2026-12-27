package filetree

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

type (
	C = layout.Context
	D = layout.Dimensions
)

var (
	icTreeOpen       = icons.Lucide("chevron-down")
	icTreeClosed     = icons.Lucide("chevron-right")
	icTreeFolder     = icons.Lucide("folder")
	icTreeFolderOpen = icons.Lucide("folder-open")
)

// Tree geometry: rows indented 0.75rem a level from a 0.5rem base, 0.875rem
// glyphs.
var (
	Indent     = ui.Space(3)
	IndentBase = ui.Space(2)
	Glyph      = ui.Space(3.5)
)

// look is how a list's rows are drawn: as tall as every list row, in the
// interface face.
type look struct {
	height, radius unit.Dp
}

var listLook = look{height: ui.RowHeight, radius: ui.RadiusLG}

// Rows is the tree on screen: its list, its rows' clickables and the tree
// the caller built, with the line counts by path Stats keeps for it.
type Rows struct {
	List   widget.List
	clicks map[string]*treeClickable

	// The tree scrolls sideways once a row is wider than the column: widest
	// is the widest row the last frame laid out, offsetX how far it scrolled.
	hscroll gesture.Scroll
	hbar    widget.Scrollbar
	vbar    widget.Scrollbar
	widest  int
	measure int
	offsetX int

	// BarMargin is the room kept at the right and along the bottom for the
	// bars to stand in; 0 takes the vertical bar's lane off the rows, only
	// while they overflow.
	BarMargin unit.Dp
	// Root shows the Code tree's tooltips; nil draws none.
	Root *ui.Root

	Tree  []*Node
	Stats map[string]Delta
	// NonZero leaves a count of zero out of Stats, as ui.DiffStatStyle does.
	NonZero bool
	States  map[string]State
}

// treeClickable is a row's clickable and the node it was last drawn for,
// which clicked answers with.
type treeClickable struct {
	click ui.Clickable
	node  *Node
	tip   ui.Tooltip
}

func (t *Rows) click(node *Node) *ui.Clickable {
	if t.clicks == nil {
		t.clicks = map[string]*treeClickable{}
	}
	c, ok := t.clicks[node.Path]
	if !ok {
		c = new(treeClickable)
		t.clicks[node.Path] = c
	}
	c.node = node
	return &c.click
}

// Clicked is every row clicked since the last frame. Callers act on it
// before they read which rows show: a click handled after the rows were read
// draws the frame it arrived in from the old tree, and nothing redraws until
// the next event.
func (t *Rows) Clicked(gtx C) []*Node {
	var nodes []*Node
	for _, c := range t.clicks {
		for c.click.Clicked(gtx) {
			nodes = append(nodes, c.node)
		}
	}
	return nodes
}

// LayoutList is Layout with the rows of a list beside a diff.
func (t *Rows) LayoutList(gtx C, th *ui.Theme, rows []Row, selected string) D {
	return t.layout(gtx, th, len(rows), func(gtx C, i int) D { return t.row(gtx, th, rows[i], selected, listLook) })
}

// Layout is the Code tab's rows, scrolling down with every name cut to the
// column. While they overflow they stop short of the vertical bar, as the
// sidebar's Occupy keeps its cards off it.
func (t *Rows) Layout(gtx C, th *ui.Theme, rows []Row, selected string) D {
	return t.layout(gtx, th, len(rows), func(gtx C, i int) D { return t.codeRow(gtx, th, rows[i], selected) })
}

// layout scrolls count rows down and, once one measures wider than the column,
// sideways, with its own bar along the bottom.
func (t *Rows) layout(gtx C, th *ui.Theme, count int, row layout.ListElement) D {
	view := gtx.Constraints.Max
	style := th.ScrollArea(&t.List).ScrollbarStyle
	content := view
	margin := gtx.Dp(t.BarMargin)
	if margin > 0 {
		style.Track.MinorPadding = (t.BarMargin - style.Indicator.MinorWidth) / 2
		content = content.Sub(image.Pt(margin, margin))
	}
	overflowsY := t.overflows(content.Y, count)
	if overflowsY && margin == 0 {
		content.X -= gtx.Dp(style.Width())
	}
	width := max(content.X, t.widest)
	t.offsetX += t.hscroll.Update(gtx.Metric, gtx.Source, gtx.Now, gesture.Horizontal,
		pointer.ScrollRange{Min: -t.offsetX, Max: width - content.X - t.offsetX}, pointer.ScrollRange{})
	t.offsetX = min(max(t.offsetX, 0), width-content.X)
	defer clip.Rect{Max: view}.Push(gtx.Ops).Pop()
	t.hscroll.Add(gtx.Ops)
	t.measure = 0
	rowsClip := clip.Rect{Max: content}.Push(gtx.Ops)
	stack := op.Offset(image.Pt(-t.offsetX, 0)).Push(gtx.Ops)
	inner := gtx
	inner.Constraints = layout.Exact(image.Pt(width, content.Y))
	layout.Inset{Top: ui.Space(1), Bottom: ui.Space(1)}.Layout(inner, func(gtx C) D {
		return t.List.List.Layout(gtx, count, row)
	})
	stack.Pop()
	rowsClip.Pop()
	// The lane and the sideways scroll were sized by the frame before, and a
	// caller that replays its frame draws no other unless asked.
	measured := t.overflows(content.Y, count)
	if measured != overflowsY || t.measure != t.widest {
		gtx.Execute(op.InvalidateCmd{})
	}
	t.widest = t.measure
	// With a margin the vertical bar takes no room from the rows just drawn.
	if margin > 0 {
		overflowsY = measured
	}
	t.bars(gtx, style, view, content, width, count, overflowsY)
	return D{Size: view}
}

// overflows is whether the list, as last laid out, runs past height.
func (t *Rows) overflows(height, rows int) bool {
	return rows > 0 && t.List.Position.Length > height
}

// bars draws the sideways bar along the bottom and the vertical one on the
// right, each only once its axis overflows.
func (t *Rows) bars(gtx C, style ui.ScrollbarStyle, view, content image.Point, width, rows int, overflowsY bool) {
	bar := func(gtx C, state *widget.Scrollbar, axis layout.Axis, start, end float32) D {
		style.Scrollbar = state
		return style.Layout(gtx, axis, start, end)
	}
	if width > content.X {
		start := float32(t.offsetX) / float32(width)
		under := gtx
		under.Constraints.Max.X = content.X
		// S centres on the minimum, which the margin leaves wider than the rows.
		if t.BarMargin > 0 {
			under.Constraints.Min.X = min(under.Constraints.Min.X, content.X)
		}
		layout.S.Layout(under, func(gtx C) D {
			return bar(gtx, &t.hbar, layout.Horizontal, start, start+float32(content.X)/float32(width))
		})
		t.offsetX += int(style.ScrollDistance() * float32(width))
	}
	if overflowsY {
		pos := t.List.Position
		row := pos.Length / rows
		start := float32(pos.First*row+pos.Offset) / float32(pos.Length)
		beside := gtx
		beside.Constraints.Max.Y = content.Y
		beside.Constraints.Min.Y = min(beside.Constraints.Min.Y, content.Y)
		layout.E.Layout(beside, func(gtx C) D {
			return bar(gtx, &t.vbar, layout.Vertical, start, start+float32(content.Y)/float32(pos.Length))
		})
		if d := style.ScrollDistance(); d != 0 {
			t.List.List.ScrollBy(d * float32(rows))
		}
	}
}

// measureRow notes the row's own width, its two ends side by side inside
// inset, which the next frame scrolls the tree by. The ends are measured
// apart: the spring between them would take all the room it is given.
func (t *Rows) measureRow(gtx C, inset layout.Inset, lead, stat layout.Widget) {
	macro := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(treeUnbounded, gtx.Constraints.Max.Y)}
	width := gtx.Dp(inset.Left) + lead(g).Size.X + stat(g).Size.X + gtx.Dp(inset.Right)
	macro.Stop()
	t.measure = max(t.measure, width)
}

// The state column: a letter's room, and a folder's dot.
var (
	markWidth = ui.Space(2)
	markDot   = ui.Space(1.5)
)

// treeUnbounded is the width a row is measured in, wider than any name.
const treeUnbounded = 1 << 20

// row is one list row: a file muted until hovered or current (selected), a
// folder in font-medium foreground, each with its +/- at the right.
func (t *Rows) row(gtx C, th *ui.Theme, r Row, selected string, as look) D {
	click := t.click(r.Node)
	return click.Layout(gtx, func(gtx C) D {
		// Read inside Layout, which takes the pointer events first: read
		// before it, the hover lags one event behind.
		lit := click.Hovered() || (!r.Node.Dir && r.Node.Path == selected)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Background{}.Layout(gtx,
			func(gtx C) D {
				if lit {
					return ui.Fill(gtx, th.Accent, as.radius)
				}
				return D{Size: gtx.Constraints.Min}
			},
			func(gtx C) D {
				on := th
				if lit {
					on = th.On(th.Accent)
				}
				indent := IndentBase + Indent*unit.Dp(r.Depth)
				inset := layout.Inset{Left: indent, Right: ui.Space(2), Top: ui.Space(0.5), Bottom: ui.Space(0.5)}
				lead, stat := t.rowParts(on, r, lit)
				t.measureRow(gtx, inset, lead, stat)
				gtx.Constraints.Min.Y = max(0, gtx.Dp(as.height-inset.Top-inset.Bottom))
				return inset.Layout(gtx, func(gtx C) D {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(lead),
						layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
						layout.Rigid(stat),
					)
				})
			},
		)
	})
}

// rowParts are a list row's two ends: the chevron, glyph and name, and its +/-
// (nothing for an unchanged path), which the row pushes apart.
func (t *Rows) rowParts(th *ui.Theme, r Row, lit bool) (lead, stat layout.Widget) {
	name := th.Text(ui.TextXS, r.Node.Name)
	name.MaxLines = 1
	var glyphs [2]layout.Widget
	if r.Node.Dir {
		chevron, folder := icTreeClosed, icTreeFolder
		if r.Open {
			chevron, folder = icTreeOpen, icTreeFolderOpen
		}
		glyphs[0] = func(gtx C) D { return chevron.Layout(gtx, Glyph, th.MutedForeground) }
		glyphs[1] = func(gtx C) D { return folder.Layout(gtx, Glyph, th.MutedForeground) }
		name = name.Weight(font.Medium)
	} else {
		glyphs[0] = layout.Spacer{Width: Glyph, Height: Glyph}.Layout
		glyphs[1] = th.FileIcon(r.Node.Path, Glyph).Layout
		if !lit {
			name = name.Muted()
		}
	}
	state := t.States[r.Node.Path]
	if state != Clean {
		name = name.In(stateColor(th, state))
	}
	lead = func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(glyphs[0]), ui.Gap(1.5), layout.Rigid(glyphs[1]), ui.Gap(1.5), layout.Rigid(name.Layout))
	}
	stat = func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				d, changed := t.Stats[r.Node.Path]
				if !changed {
					return D{}
				}
				return layout.Inset{Left: ui.Space(2)}.Layout(gtx, func(gtx C) D {
					s := th.DiffStat(d.Added, d.Deleted)
					s.NonZero = t.NonZero
					return s.Layout(gtx)
				})
			}),
			layout.Rigid(func(gtx C) D {
				if state == Clean {
					return D{}
				}
				return layout.Inset{Left: ui.Space(2)}.Layout(gtx, stateMark(th, state, r.Node.Dir))
			}),
		)
	}
	return lead, stat
}

// stateLetter is git's own letter for a file's state, the one VS Code shows;
// a conflict reads "!".
var stateLetter = [...]string{Untracked: "U", Added: "A", Renamed: "R", Modified: "M", Conflict: "!"}

// stateColor is the tone a changed path's name and mark take.
func stateColor(th *ui.Theme, s State) color.NRGBA {
	switch s {
	case Conflict:
		return th.Destructive
	case Modified:
		return th.ToneWait
	default:
		return th.TonePass
	}
}

// stateMark is a file's letter, or a folder's dot, in its state's color, in a
// column as wide as the widest letter so the +/- beside it lines up.
func stateMark(th *ui.Theme, s State, dir bool) layout.Widget {
	tone := stateColor(th, s)
	return func(gtx C) D {
		gtx.Constraints.Min.X = gtx.Dp(markWidth)
		return layout.E.Layout(gtx, func(gtx C) D {
			if dir {
				gtx.Constraints.Min = image.Pt(gtx.Dp(markDot), gtx.Dp(markDot))
				return ui.Fill(gtx, tone, markDot/2)
			}
			return th.Text(ui.TextXS, stateLetter[s]).Mono().Weight(font.SemiBold).In(tone).Layout(gtx)
		})
	}
}
