package main

import (
	"image"
	"image/color"
	"maps"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// SidebarRail's buttons hover bg-accent/60.
const railHoverFill = 0.6

var icExpand = icons.Lucide("panel-left")

// sidebarRail is SidebarRail: the collapsed sidebar, the same tree in the
// same order reduced to its nodes in one column. The nodes only show; the
// pointer on them brings the open sidebar out, which does everything else.
type sidebarRail struct {
	// motion is the rail's tree motion, as a block's is in the open sidebar,
	// and last the rows it last drew, which a row leaving is drawn from.
	motion treeMotion
	last   map[string]railItem
	expand ui.Clickable
	list   widget.List
	foot   railFooter
}

// layout draws the rail as an island like the open sidebar, its content on
// the island's 8px edge: expand where the open header's collapse sits, the
// open sidebar's tree in one column (railItems), then the footer.
func (r *sidebarRail) layout(gtx C, th *ui.Theme, s *sidebar, m *model, active string) (D, sidebarAction) {
	var act sidebarAction
	if r.expand.Clicked(gtx) {
		s.setOpen(gtx, true, &act)
	}
	size := image.Pt(gtx.Dp(railWidth), gtx.Constraints.Max.Y)
	gtx.Constraints = layout.Exact(size)
	ui.Fill(gtx, th.Sidebar, ui.RadiusLG)
	th = th.On(th.Sidebar)
	defer ui.InsetBorder(gtx, size, gtx.Dp(ui.RadiusLG), th.Over(th.Border))
	s.header.clicks(gtx)
	blocks := m.sidebarBlocks(s.header.filter()).blocks
	layout.UniformInset(ui.Space(2)).Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			// Expand sits in a row of the open header's height, so it lands
			// where collapse sits in the open sidebar.
			layout.Rigid(func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(railHeaderRow)))
				return layout.Center.Layout(gtx, r.button(th, s, &r.expand, icExpand, i18n.T("sidebar.sidebarRail.expand"), glyphToggle))
			}),
			ui.VGap(2),
			layout.Flexed(1, func(gtx C) D {
				d := r.sessions(gtx, th, s, blocks, active)
				// Only the tree brings the sidebar out: the panel would cover
				// expand and the footer's buttons on their way to a click.
				s.watchRail(gtx, gtx.Constraints.Max)
				return d
			}),
			layout.Rigid(func(gtx C) D { return r.footer(gtx, th, s, m, &act) }),
		)
	})
	return D{Size: size}, act
}

// button is one of the rail's buttons under its hint.
func (r *sidebarRail) button(th *ui.Theme, s *sidebar, click *ui.Clickable, ic *icons.Icon, hint, glyph string) layout.Widget {
	return func(gtx C) D {
		tip := th.Tooltip(s.root, s.hint("rail:"+hint), hint)
		tip.Side = ui.SideRight
		return tip.Layout(gtx, sideButton{click: click, icon: ic, hover: railHoverFill, morph: &s.morph, glyph: glyph}.layout(th))
	}
}

// railRow is a rail row's height, a tree row's: its node and the row's
// padding, so a ring sits where it sits in the open sidebar.
var (
	// railWidth is the rail's island: a column inside the island's 8px
	// edge whose nodes centre where the open sidebar's do (rowInset +
	// sessionTreeRingR from the edge).
	railWidth = 2*(sessionTreeRingR+rowInset) + 2*ui.Space(2)
	// railHeaderRow is the open sidebar's header row (sideLabel).
	railHeaderRow = ui.Space(8)
	railRow       = 2 * (sessionTreeRingR + treeRowPad)
	// railItemRow is a session's, a bot's: the open sidebar's item row.
	railItemRow  = itemNode + 2*treeRowPad
	railChildR   = unit.Dp(8)    // a child's node: smaller, on its mother's line
	railBlockGap = ui.Space(1.5) // the gap between blocks, blockList's
)

// railKind is what a rail row draws.
type railKind int

const (
	railCard   railKind = iota
	railHead            // a folder's or the pinned block's glyph
	railGap             // the space between two blocks
	railEditor          // a checkout's editor node
)

// railItem is one row of the rail's tree, the open sidebar's in one column.
type railItem struct {
	kind railKind
	// id is the row among the rail's rows, and depth its level in its tree:
	// what the rail's motion reads off them frame to frame.
	id     string
	depth  int
	motion *rowMotion
	key    string // the block or checkout row it stands for, which names its node
	block  string // the block the row is in, whose menu its node opens
	kids   int    // railCard: the sessions under a mother
	folded bool   // railCard: a mother folded over them
	sv     *sessionView
	path   string      // railEditor
	editor editorNode  // railEditor
	glyph  *icons.Icon // railHead
	tint   string      // railHead: a folder's color
	title  string      // railHead: the folder's name, or Pinned
	// small is a child's node.
	small bool
	// tray is the folder's color for a row on its tray (tray set), with top
	// and bottom its ends.
	tray        string
	onTray      bool
	top, bottom bool
}

// railItems lays the blocks out as the rail's rows: each block's head, then
// its rows as the open sidebar's tree has them, a mother's folded children
// left out with her, one line through each tree.
func railItems(blocks []blockView) []railItem {
	var items []railItem
	for _, b := range blocks {
		folder := b.kind == blockFolder
		// Blocks stand apart as the open sidebar's do, so every node keeps
		// its height across the morph.
		if len(items) > 0 {
			items = append(items, railItem{kind: railGap, id: "gap:" + b.key, block: b.key})
		}
		first := len(items)
		switch {
		case folder:
			items = append(items, railItem{kind: railHead, id: "head:" + b.key, key: b.key, glyph: folderGlyph(b), tint: b.color, title: b.title})
		case b.kind == blockPinned:
			items = append(items, railItem{kind: railHead, id: "head:" + b.key, key: b.key, glyph: icMenuPin, title: b.title})
		}
		// The rail has no section headings, so a folded bots' section would
		// leave nothing to unfold from.
		if !b.collapsed || b.kind == blockBots {
			items = append(items, railRows(b)...)
		}
		for i := first; i < len(items); i++ {
			items[i].block = b.key
		}
		if folder {
			for i := first; i < len(items); i++ {
				items[i].onTray, items[i].tray = true, b.color
			}
			items[first].top, items[len(items)-1].bottom = true, true
		}
	}
	return items
}

// railRows is a block's rows past its head.
func railRows(b blockView) []railItem {
	const base = 0
	var items []railItem
	for _, r := range blockRows(b, b.sessions) {
		if r.kind == rowBrowser {
			continue
		}
		if r.kind == rowEditor {
			items = append(items, railItem{kind: railEditor, id: r.key, depth: r.depth, key: r.key, path: r.path, editor: r.editor, small: r.depth > base})
			continue
		}
		sv := r.sv
		items = append(items, railItem{kind: railCard, id: r.key, depth: r.depth, sv: &sv, small: r.depth > base, kids: r.kids, folded: r.folded})
	}
	return items
}

func (r *sidebarRail) sessions(gtx C, th *ui.Theme, s *sidebar, blocks []blockView, active string) D {
	items := r.move(gtx, railItems(blocks))
	// The thumb floats over the list: a reserved gutter would leave 32px cells
	// a narrower column, cutting them off on the right.
	list := th.ScrollArea(&r.list)
	list.AnchorStrategy = material.Overlay
	return list.Layout(gtx, len(items), func(gtx C, i int) D { return r.item(gtx, th, s, items[i], active) })
}

// move runs the rail's rows through the tree's motion: rows that came in
// open, and rows that left are put back while they close, each with its
// share of its run.
func (r *sidebarRail) move(gtx C, items []railItem) []railItem {
	byID := make(map[string]railItem, len(items)+len(r.last))
	maps.Copy(byID, r.last)
	rows := make([]sessionRow, len(items))
	for i, it := range items {
		rows[i] = sessionRow{key: it.id, depth: it.depth}
		byID[it.id] = it
	}
	if r.motion.update(gtx.Now, rows) {
		gtx.Execute(op.InvalidateCmd{})
	}
	placed := r.motion.place(gtx.Now, rows)
	out := make([]railItem, 0, len(placed))
	for _, row := range placed {
		if it, ok := byID[row.key]; ok {
			it.motion = row.motion
			out = append(out, it)
		}
	}
	r.last = make(map[string]railItem, len(items))
	for _, it := range items {
		r.last[it.id] = it
	}
	for _, run := range r.motion.runs {
		for _, row := range run.rows {
			if it, ok := byID[row.key]; ok {
				r.last[row.key] = it
			}
		}
	}
	return out
}

// forget drops the rail's motion while the open sidebar is drawn: what
// changed meanwhile is not news to the rail.
func (r *sidebarRail) forget() { r.motion, r.last = treeMotion{}, nil }

// item draws one rail row in its motion, if it has one.
func (r *sidebarRail) item(gtx C, th *ui.Theme, s *sidebar, it railItem, active string) D {
	if it.motion == nil {
		return r.row(gtx, th, s, it, active)
	}
	return ui.Reveal(gtx.Disabled(), it.motion.height, func(gtx C) D { return r.row(gtx, th, s, it, active) })
}

// row draws one rail row: its tray, its node, then its line.
func (r *sidebarRail) row(gtx C, th *ui.Theme, s *sidebar, it railItem, active string) D {
	width := gtx.Constraints.Max.X
	if it.kind == railGap {
		return D{Size: image.Pt(width, gtx.Dp(railBlockGap))}
	}
	height := railRow
	if it.kind == railCard {
		height = railItemRow
	}
	size := image.Pt(width, gtx.Dp(height))
	gtx.Constraints = layout.Exact(size)
	if it.onTray {
		railTray(gtx, th, it, size)
	}
	return r.node(gtx, th, s, it, active)
}

// node draws a row's node: a head's glyph, an editor's file, or a session.
// The pointer on the rail brings the open sidebar out over it, so no node
// takes a click, a hover or a menu: what they would open is the panel's.
func (r *sidebarRail) node(gtx C, th *ui.Theme, s *sidebar, it railItem, active string) D {
	switch it.kind {
	case railHead:
		c := headGlyphColor(th, it.tint)
		return layout.Center.Layout(gtx, func(gtx C) D {
			// The open header's size, so the glyph flies without resizing.
			faded := ui.Alpha(c, 1-it.entry().glyph)
			return s.morph.glyph(gtx, glyphNode+it.key, func(gtx C) D { return it.glyph.Layout(gtx, ui.Space(3), faded) })
		})
	case railEditor:
		return r.editorNode(gtx, th, it)
	}
	return r.session(gtx, th, s, it, active)
}

// railGround is the surface under a row's node: its folder's tray, or the
// rail.
func railGround(th *ui.Theme, it railItem) color.NRGBA {
	if it.onTray {
		return trayColor(th, it.tray)
	}
	return th.Surface
}

// railTray paints a folder's tray behind a row, rounded at its ends.
func railTray(gtx C, th *ui.Theme, it railItem, size image.Point) {
	rr := gtx.Dp(ui.RadiusLG)
	shape := clip.RRect{Rect: image.Rectangle{Max: size}}
	if it.top {
		shape.NW, shape.NE = rr, rr
	}
	if it.bottom {
		shape.SW, shape.SE = rr, rr
	}
	paint.FillShape(gtx.Ops, trayColor(th, it.tray), shape.Op(gtx.Ops))
}

// entry is how much of the row's node is still to come in, 0 at rest.
func (it railItem) entry() treeEntry {
	if it.motion == nil {
		return treeEntry{}
	}
	return it.motion.entry
}

// railSmall draws w, a 22px node, at a child's size around its centre.
func railSmall(gtx C, small bool, w layout.Widget) D {
	if !small {
		return w(gtx)
	}
	side := float32(gtx.Dp(2 * sessionTreeRingR))
	k := float32(gtx.Dp(railChildR)) * 2 / side
	defer op.Affine(f32.Affine2D{}.Scale(f32.Pt(side/2, side/2), f32.Pt(k, k))).Push(gtx.Ops).Pop()
	return w(gtx)
}

// session is RailSession: a row-tall face around the card's provider mark,
// or a bot's look, lit while active, with the card's status (railBadge) on
// its corner. A child's mark is a child's size.
func (r *sidebarRail) session(gtx C, th *ui.Theme, s *sidebar, it railItem, active string) D {
	sv := it.sv
	sv.place.tree = true
	sv.place.ground = railGround(th, it)
	sv.place.entry = it.entry()
	ground := sv.place.ground
	if sv.ID == active {
		ground = th.Over(th.Accent)
	}
	return layout.Background{}.Layout(gtx,
		func(gtx C) D { return ui.Fill(gtx, ground, ui.RadiusMD) },
		func(gtx C) D {
			return layout.Stack{}.Layout(gtx,
				layout.Stacked(func(gtx C) D {
					gtx.Constraints = layout.Exact(gtx.Constraints.Max)
					return layout.Center.Layout(gtx, func(gtx C) D {
						if sv.look != "" {
							// Only a whole multiple of a frame keeps its pixels
							// square, so a child bot keeps a bot's size.
							return drawLook(gtx, sv.look, sv.pose(gtx.Now), lookSize)
						}
						if it.small {
							return railSmall(gtx, true, func(gtx C) D { return s.statusGlyph(gtx, th, sv) })
						}
						return s.statusRing(gtx, th, sv)
					})
				}),
				layout.Expanded(func(gtx C) D { return s.railBadge(gtx, th, sv, ground) }),
			)
		})
}

// editorNode is a checkout's editor: the file glyph in the card's square,
// lit while the editor is on the stage.
func (r *sidebarRail) editorNode(gtx C, th *ui.Theme, it railItem) D {
	var bg color.NRGBA
	if it.editor.shown {
		bg = th.Over(th.Accent)
	}
	return sideFace(gtx, gtx.Constraints.Max.X, bg, func(gtx C) D {
		return railSmall(gtx, it.small, func(gtx C) D {
			return editorFileNode(gtx, onGround(th, railGround(th, it)), it.editor.rel, it.entry())
		})
	})
}
