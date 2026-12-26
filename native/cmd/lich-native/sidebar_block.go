package main

import (
	"image/color"
	"maps"
	"slices"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"github.com/lichdotdev/lich/native/ui"
)

// blockState is one block's widget state, kept per project and block.
type blockState struct {
	toggle   ui.Clickable
	cards    ui.Sortable
	presence ui.Presence
	tree     treeMotion
	drag     dragLine
	closing  closingCards
	options  ui.MenuState
	context  ui.MenuState // the header's right click, the …'s entries
	more     ui.Clickable
	rename   ui.InlineEdit
	drawn    bool // laid out this frame, else pruned
}

func (s *sidebar) blockState(b blockView) *blockState {
	key := foldKey(b.sessions[0].projectID, b.key)
	st, ok := s.blocks[key]
	if !ok {
		st = new(blockState)
		s.blocks[key] = st
	}
	st.drawn = true
	return st
}

// blockFrame is what every block of one frame reads.
type blockFrame struct {
	view      sidebarView
	active    string
	filtering bool
	// headerDragEnded is a block drag that ended this frame: its release lands
	// on the header it carried, which is not a click on its fold.
	headerDragEnded bool
	// settled is a list drawn before in this project: a block new to it came
	// in now, and its rows with it.
	settled bool
	act     *sidebarAction
}

// blockList is the sidebar's scrolling list. Sessions is the no-match Notice,
// the pinned block, fixed first, then every other block in one sortable list
// dragged by their headers, each opening and closing in its own motion, which
// holds the gap below it, so a block closing takes its gap along. Bots is
// botsList.
func (s *sidebar) blockList(gtx C, th *ui.Theme, view sidebarView, active string, act *sidebarAction) D {
	s.dropUndrawnRenames(view.blocks, view.channels)
	f := blockFrame{view: view, active: active, filtering: s.header.filter().narrows(), act: act}
	if view.bots || f.filtering {
		return s.botsList(gtx, th, f)
	}
	s.botsSettled = ""
	f.settled = s.motion.last != nil && s.motion.project == view.project
	var pinned *blockView
	var movable []blockView
	shown := s.motion.shown(gtx.Now, view.project, view.blocks)
	for i := range shown {
		if shown[i].kind == blockPinned {
			pinned = &shown[i]
		} else {
			movable = append(movable, shown[i])
		}
	}
	keys := make([]string, len(movable))
	for i, b := range movable {
		keys[i] = b.key
	}
	f.headerDragEnded = s.dropBlocks(gtx, f, keys)
	for _, st := range s.blocks {
		st.drawn = false
	}
	item := func(gtx C, b blockView) D {
		if b.move != nil {
			// The block moves by its rows and its header; the gap below goes
			// with the header.
			head := b.move.head(gtx.Now)
			b.head = &head
			gtx.Execute(op.InvalidateCmd{})
			return layout.Inset{Bottom: ui.Space(1.5) * unit.Dp(head.height)}.Layout(gtx, func(gtx C) D { return s.block(gtx, th, b, f) })
		}
		return s.motion.motion.Layout(gtx, b.key, func(gtx C) D {
			return layout.Inset{Bottom: ui.Space(1.5)}.Layout(gtx, func(gtx C) D { return s.block(gtx, th, b, f) })
		})
	}
	var children []layout.FlexChild
	if view.notice != "" {
		children = append(children, layout.Rigid(func(gtx C) D { return noticeText(gtx, th, view.notice) }), ui.VGap(1.5))
	}
	if pinned != nil {
		children = append(children, layout.Rigid(func(gtx C) D { return item(gtx, *pinned) }))
	}
	children = append(children, layout.Rigid(func(gtx C) D {
		return s.sort.List(gtx, ui.SortList{Within: true}, keys, func(gtx C, i int) D { return item(gtx, movable[i]) })
	}))
	trail := unit.Dp(0)
	if len(shown) > 0 {
		trail = ui.Space(1.5)
	}
	d := s.listColumn(gtx, th, children, trail)
	s.pruneBlocks()
	return d
}

// listColumn is the list's rows in its scroll area, less the trail the last
// block leaves under itself.
func (s *sidebar) listColumn(gtx C, th *ui.Theme, children []layout.FlexChild, trail unit.Dp) D {
	return s.scrollColumn(gtx, th).Layout(gtx, 1, func(gtx C, _ int) D {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		// The column reaches into the panel's padding up to the resize strip
		// (panel); the rows give that reach back, so they end on the island's
		// 8px edge as they start on it.
		return layout.Inset{Right: ui.Space(2) - ui.ResizeWidth}.Layout(gtx, func(gtx C) D {
			d := layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			d.Size.Y = max(d.Size.Y-gtx.Dp(trail), 0)
			return d
		})
	})
}

// botsList is the Bots list: a block per bot, its sessions under it, and a row
// per channel, the latest active first, with no headings. The order holds
// while the person is on the list (holdsOrder) and catches up once when they
// leave it.
func (s *sidebar) botsList(gtx C, th *ui.Theme, f blockFrame) D {
	view := f.view
	f.settled = s.botsSettled == view.project
	s.botsSettled = view.project
	// Back on Sessions, its blocks are drawn as they stand, not as arriving.
	s.motion = blockPresence{}
	order := view.order
	s.holding = s.holdsOrder(gtx, view)
	if s.holding {
		order = heldOrder(s.held, order)
	}
	s.held = order
	for _, st := range s.blocks {
		st.drawn = false
	}
	children := s.resultRows(th, f, order)
	d := s.listColumn(gtx, th, children, 0)
	s.pruneBlocks()
	// The whole column, under the last row too, is the list to the pointer.
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	s.listHover.Add(gtx.Ops)
	return d
}

// dropUndrawnRenames closes the renames whose row is not drawn, gone from the
// list or folded away, which would hold the keyboard unseen.
func (s *sidebar) dropUndrawnRenames(blocks []blockView, channels []channelView) {
	drawn := map[string]bool{}
	for _, c := range channels {
		drawn[channelRowPrefix+c.ID] = true
	}
	for _, b := range blocks {
		for _, r := range foldedRows(b, blockRows(b, b.sessions)) {
			drawn[r.key] = true
		}
	}
	maps.DeleteFunc(s.renames, func(key string, _ *ui.InlineEdit) bool { return !drawn[key] })
}

// holdsOrder is whether the Bots list may not move under the person: the
// pointer is over it, a row's menu is open or the keyboard is on a row.
func (s *sidebar) holdsOrder(gtx C, view sidebarView) bool {
	held := s.listHover.Update(gtx.Source)
	row := func(key string) bool {
		menu, more, click, rename := s.menus[key], s.moreMenus[key], s.cards[key], s.renames[key]
		if click == nil {
			click = s.checkoutRows[key]
		}
		return menu != nil && menu.Opened() || more != nil && more.Opened() || rename != nil && rename.Active() ||
			click != nil && gtx.Focused(&click.Clickable)
	}
	for _, c := range view.channels {
		held = row(channelRowPrefix+c.ID) || held
	}
	for _, b := range view.blocks {
		for _, sv := range b.sessions {
			held = row(sv.ID) || held
		}
	}
	return held
}

// dropBlocks reads the block drag, a reorder by their headers, which only
// the live blocks take part in. It reports a drag that ended this frame.
func (s *sidebar) dropBlocks(gtx C, f blockFrame, keys []string) bool {
	s.sort.Disabled = f.filtering || len(f.view.blocks) < 2
	before := s.sort.Dragging()
	if d, ok := s.sort.Update(gtx); ok && d.ID != d.Over && !s.motion.leaving(d.Over) {
		f.act.blockOrder = arrayMove(liveKeys(keys, s.motion.leaving), d.ID, d.Over)
	}
	return before != "" && s.sort.Dragging() == ""
}

// liveKeys is keys without the blocks drawn only for their exit, what a drag
// commits.
func liveKeys(keys []string, leaving func(key string) bool) []string {
	return slices.DeleteFunc(slices.Clone(keys), leaving)
}

// scrollColumn is the block list's scroll area: an 8px thumb on a transparent
// track that takes room only once the list overflows, as a classic scrollbar
// does.
// Overflow is read off the previous frame's list.
func (s *sidebar) scrollColumn(gtx C, th *ui.Theme) ui.ListStyle {
	list := th.ThinScrollArea(&s.list)
	if s.list.Position.Length > gtx.Constraints.Max.Y {
		list.AnchorStrategy = material.Occupy
	}
	return list
}

func (s *sidebar) pruneBlocks() {
	for key, st := range s.blocks {
		if !st.drawn {
			delete(s.blocks, key)
		}
	}
}

// arrayMove is dnd-kit's arrayMove: id taken out and put back at over's slot.
func arrayMove(ids []string, id, over string) []string {
	from, to := slices.Index(ids, id), slices.Index(ids, over)
	if from < 0 || to < 0 {
		return slices.Clone(ids)
	}
	moved := slices.Delete(slices.Clone(ids), from, from+1)
	return slices.Insert(moved, to, id)
}

// block draws one block: the header, then its rows. A block dragged by its
// header wears the sidebar's fill, so it covers the blocks it passes over.
// While a card is carried, a block that takes it is a drop target as a whole,
// its rows included, not by its header alone.
func (s *sidebar) block(gtx C, th *ui.Theme, b blockView, f blockFrame) D {
	st := s.blockState(b)
	dragEnded := s.dropCards(gtx, st, b, f)
	body := func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				// The sessions filed nowhere are a list with no header, and a
				// bot's row heads its own sessions.
				if b.kind == blockLoose || b.kind == blockBots {
					return D{}
				}
				// Every header is a row's height, spaced like a card.
				header := func(gtx C) D {
					return layout.Inset{Bottom: cardGap}.Layout(gtx, func(gtx C) D { return s.groupHeader(gtx, th, b, st, f) })
				}
				if b.head == nil {
					return header(gtx)
				}
				return moveRow(gtx, sessionRow{motion: b.head}, header)
			}),
			layout.Rigid(func(gtx C) D { return s.blockCards(gtx, th, b, st, f, dragEnded) }),
		)
	}
	// A closed folder is its header alone, with nothing to set apart, once
	// its rows have left and until it is where a carried card would go.
	inner := body
	switch {
	case s.carry.Hovers(b.key):
		body = func(gtx C) D { return dropTray(gtx, th, b.color, inner) }
	case b.kind == blockFolder && (!b.collapsed || st.tree.hasRows()):
		body = func(gtx C) D { return folderTray(gtx, th, b.color, inner) }
	}
	if takes, _ := s.headerDrop(b, f.view); takes {
		return s.carry.Target(gtx, b.key, body)
	}
	if s.sort.Dragging() != b.key {
		return body(gtx)
	}
	return layout.Background{}.Layout(gtx, func(gtx C) D { return ui.Fill(gtx, th.Sidebar, ui.RadiusLG) }, body)
}

// dropCards reads the block's card drag: a reorder inside it, or a card
// carried onto another block's header and filed by it. A pinned card is
// never carried out (filesByDrag), and nothing is dragged under a filter,
// whose drawn ids are not the ones an order splices back. It reports a drag
// that ended this frame, whose release is not a click on the card.
func (s *sidebar) dropCards(gtx C, st *blockState, b blockView, f blockFrame) bool {
	st.cards.Disabled = f.filtering
	st.cards.Carry = &s.carry
	if b.kind == blockPinned {
		st.cards.Carry = nil
	}
	before := st.cards.Dragging()
	d, ok := st.cards.Update(gtx)
	ended := before != "" && st.cards.Dragging() == ""
	if !ok {
		return ended
	}
	if d.Carried {
		// The card leaves the block by its tree's motion, not into a slot.
		st.drag = dragLine{}
	}
	if !d.Carried {
		if d.ID != d.Over {
			f.act.cardOrder = blockReorder{key: b.key, ids: arrayMove(blockIDs(b), d.ID, d.Over)}
		}
		return ended
	}
	if i := slices.IndexFunc(f.view.blocks, func(t blockView) bool { return t.key == d.Over }); i >= 0 {
		f.act.file = fileRequest{ids: []string{d.ID}, folder: f.view.blocks[i].folder}
	}
	return ended
}

// cardGap is the gap under every card of a block: none, so the tree's links
// run from row to row unbroken, each row clipped to its own box.
var cardGap = unit.Dp(0)

// foldedRows is rows as b draws them: none while it is folded, so folding it
// takes its rows out by the tree's motion, as folding a mother takes hers.
func foldedRows(b blockView, rows []sessionRow) []sessionRow {
	if b.collapsed {
		return nil
	}
	return rows
}

// blockCards is the block's rows, each in its CardTransition: the gap between
// rows lives inside the motion, so a closing card takes it along, and the list
// cancels the one the last row trails. The rows are the block's sessions as
// trees (sessionRows), drawn from the shown sessions so a closing card keeps
// its place while it leaves.
func (s *sidebar) blockCards(gtx C, th *ui.Theme, b blockView, st *blockState, f blockFrame, dragEnded bool) D {
	b = carriedFold(b, st.cards.Dragging())
	shown, _ := st.closing.shown(b.sessions, gtx.Now)
	live, placed := foldedRows(b, blockRows(b, b.sessions)), foldedRows(b, blockRows(b, shown))
	switch {
	case b.move != nil && b.move.leaving:
		live = nil
	case b.move != nil:
		st.tree.arrive(b.move.start.Add(blockRowsAfter))
	case f.settled:
		st.tree.arrive(time.Time{})
	}
	if st.tree.update(gtx.Now, live) {
		gtx.Execute(op.InvalidateCmd{})
	}
	rows := st.tree.place(gtx.Now, placed)
	byKey := make(map[string]sessionRow, len(rows))
	tree := false
	for _, r := range rows {
		byKey[r.key] = r
		tree = tree || r.depth > 0 || r.kids > 0
	}
	order := make([]string, len(live))
	for i, r := range live {
		order[i] = r.key
	}
	drawn := map[string]bool{}
	for _, key := range st.presence.Update(gtx.Now, order) {
		drawn[key] = true
	}
	var keys []string
	for _, r := range rows {
		if r.motion != nil && !r.motion.closing {
			st.presence.Settle(r.key)
		}
		if drawn[r.key] || r.motion != nil {
			keys = append(keys, r.key)
		}
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	dragging := s.dragLinks(gtx, st, keys, byKey)
	// A card carried out of the sidebar goes back to its slot; the window
	// draws what follows the pointer over the panes (drawCarried).
	list := ui.SortList{Leaves: st.cards.Carry != nil, Snap: treeSnap(b, keys)}
	d := st.cards.List(gtx, list, keys, func(gtx C, i int) D {
		return s.blockRow(gtx, th, st, b, byKey[keys[i]], tree, f, dragEnded)
	})
	if at, length, ok := st.cards.Landing(); ok && dragging != "" {
		st.drag.hold(byKey[dragging], at, length)
	}
	if st.drag.showsSlot(gtx.Now) {
		s.dragSlot(gtx, th, &st.drag)
	}
	if len(keys) > 0 {
		d.Size.Y = max(d.Size.Y-gtx.Dp(cardGap), 0)
	}
	return d
}

// blockRow is one row in its motion: a session's browser, an editor, or a
// card. Every card drags, but a reorder only moves it among the stored
// order: the tree is read off the origins, so a child stays under its mother.
func (s *sidebar) blockRow(gtx C, th *ui.Theme, st *blockState, b blockView, r sessionRow, tree bool, f blockFrame, dragEnded bool) D {
	if r.kind == rowBrowser {
		row := func(gtx C) D {
			return layout.Inset{Bottom: cardGap}.Layout(gtx, func(gtx C) D {
				return s.browserRow(gtx, th, r, b, f.act, tree, r.sv.ID == f.active, dragEnded)
			})
		}
		if r.motion != nil {
			return moveRow(gtx, r, row)
		}
		return st.presence.Layout(gtx, r.key, row)
	}
	if r.kind == rowEditor {
		row := func(gtx C) D {
			return layout.Inset{Bottom: cardGap}.Layout(gtx, func(gtx C) D { return s.editorRow(gtx, th, r, b, f.act, tree, dragEnded) })
		}
		if r.motion != nil {
			return moveRow(gtx, r, row)
		}
		return st.presence.Layout(gtx, r.key, row)
	}
	sv := *r.sv
	sv.place = r.place(tree)
	sv.place.onTray = b.kind == blockFolder && b.color != "" && sv.Color == b.color
	sv.place.ground = nodeGround(th, b)
	sv.place.cut, sv.place.loose = st.drag.cut(sv.ID, gtx.Now), st.drag.loose(sv.ID, gtx.Now)
	if b.ofLayout {
		sv.place.kids = 0
	} else {
		sv.place.descendants = descendantsOf(b.sessions, sv.ID)
	}
	folders := slices.DeleteFunc(slices.Clone(f.view.folders), func(name string) bool { return name == sv.Folder })
	face := func(gtx C) D {
		var a sidebarAction
		card := func(gtx C) D {
			var d D
			d, a = s.card(gtx, th, &sv, sv.ID == f.active && !sv.web.focused, folders)
			return d
		}
		var d D
		if sv.ID == f.active {
			d = s.tour.Anchor(gtx, tourSession, card)
		} else {
			d = card(gtx)
		}
		if dragEnded {
			a.activate = ""
		}
		f.act.takeCard(a)
		return d
	}
	if r.motion != nil {
		return moveRow(gtx, r, func(gtx C) D { return layout.Inset{Bottom: cardGap}.Layout(gtx, face) })
	}
	return st.presence.Layout(gtx, sv.ID, func(gtx C) D {
		return layout.Inset{Bottom: cardGap}.Layout(gtx, func(gtx C) D {
			if st.presence.Leaving(sv.ID) {
				return face(gtx)
			}
			return st.cards.Item(gtx, sv.ID, face, nil)
		})
	})
}

// folderTrayAlpha is how strongly the accent tints a folder's tray.
const folderTrayAlpha = 0.45

// trayFoot is the room under a tray's last row.
var trayFoot = ui.Space(0.5)

// trayColor is a folder's tray: the accent, or the folder's color.
func trayColor(th *ui.Theme, tint string) color.NRGBA {
	if c, ok := cardColors[tint]; ok {
		return th.Over(ui.MixOKLab(color.NRGBA{}, c, tintRest))
	}
	return th.Over(ui.Alpha(th.Accent, folderTrayAlpha))
}

// folderTray lays a folder's header and rows on a tray, so where the folder
// ends shows against the checkouts that follow it. A folder painted a color
// wears it on the whole tray, as its cards wore it at rest. The rows run to
// the tray's edges, clipped to its corners, so a lit row fills it to the end.
func folderTray(gtx C, th *ui.Theme, tint string, w layout.Widget) D {
	return ui.Tray(gtx, trayColor(th, tint), func(gtx C) D {
		return layout.Inset{Bottom: trayFoot}.Layout(gtx, w)
	})
}

// dropTray is the tray of a block a carried card would go to if let go:
// tinted as its cards are under the pointer, with a border in its color.
func dropTray(gtx C, th *ui.Theme, tint string, w layout.Widget) D {
	fill, edge := th.Over(th.Accent), th.MutedForeground
	if c, ok := cardColors[tint]; ok {
		fill, edge = th.Over(ui.MixOKLab(color.NRGBA{}, c, tintHover)), c
	}
	return ui.DropTray(gtx, fill, edge, w)
}

func (s *sidebar) resultRows(th *ui.Theme, f blockFrame, order []string) []layout.FlexChild {
	view := f.view
	var children []layout.FlexChild
	if f.filtering {
		if !view.matched {
			children = append(children, layout.Rigid(func(gtx C) D { return s.searchNotice(gtx, th, view.notice) }))
		}
		if view.sessionHits > 0 {
			children = append(children, searchHeading(th, false, view.sessionHits))
		}
		for _, b := range view.blocks {
			if b.kind != blockBots {
				children = append(children, layout.Rigid(func(gtx C) D { return s.block(gtx, th, b, f) }))
			}
		}
		if view.botHits > 0 {
			children = append(children, searchHeading(th, true, view.botHits))
		}
	}
	blocks := map[string]blockView{}
	for _, b := range view.blocks {
		blocks[b.key] = b
	}
	channels := map[string]channelView{}
	for _, c := range view.channels {
		channels[channelRowPrefix+c.ID] = c
	}
	for _, key := range order {
		if c, ok := channels[key]; ok {
			r := sessionRow{kind: rowChannel, key: key, channel: c}
			children = append(children, layout.Rigid(func(gtx C) D { return s.channelRow(gtx, th, r, f.act, view.named) }))
		} else if b, ok := blocks[key]; ok {
			children = append(children, layout.Rigid(func(gtx C) D { return s.block(gtx, th, b, f) }))
		}
	}

	return children
}
