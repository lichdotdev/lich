package main

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
)

// isBot is whether the session is a bot, for every row and tree rule that
// draws or places one.
func (sv sessionView) isBot() bool { return sv.role != "" }

// treeMother is the session sv hangs under in the sidebar, the one that opened
// it. A bot hangs under nobody, though the store keeps who opened it: that link
// still routes its seats and a worker's checkout.
func (sv sessionView) treeMother() string {
	if sv.isBot() {
		return ""
	}
	return cmp.Or(sv.under, sv.OriginSessionID)
}

// motherKeyPrefix keys a session's fold among the block keys, which a path or
// a folder name cannot collide with.
const motherKeyPrefix = "__session__:"

func motherKey(id string) string { return motherKeyPrefix + id }

// rootsOf maps every session to the oldest ancestor its origin chain reaches
// among sessions: an origin closed or in another project ends the chain, so a
// child outlives its mother as a root of its own.
func rootsOf(sessions []backend.Session) map[string]string {
	origin := make(map[string]string, len(sessions))
	for _, s := range sessions {
		origin[s.ID] = s.OriginSessionID
	}
	roots := make(map[string]string, len(sessions))
	for _, s := range sessions {
		root, seen := s.ID, map[string]bool{s.ID: true}
		for {
			up, ok := origin[root]
			if !ok || up == "" || seen[up] {
				break
			}
			if _, open := origin[up]; !open {
				break
			}
			seen[up] = true
			root = up
		}
		roots[s.ID] = root
	}
	return roots
}

// placedBy is the session whose placement decides s's block: s itself when it
// was pinned or filed on its own, else the root of its tree, so a child sits
// with its mother whatever checkout it runs in.
func placedBy(s backend.Session, byID map[string]backend.Session, roots map[string]string) backend.Session {
	if s.Pinned || s.Folder != "" {
		return s
	}
	if root, ok := byID[roots[s.ID]]; ok {
		return root
	}
	return s
}

// sessionRowKind is what a tree row draws.
type sessionRowKind int

const (
	rowCard sessionRowKind = iota
	// rowBrowser is a running browser, first under its session or, for a
	// session with no card, under the one it works for.
	rowBrowser
	// rowEditor is a file open in the stage editor, under the session of its
	// checkout after its browser.
	rowEditor
	// rowChannel is a channel, in the sidebar's channels section.
	rowChannel
)

// sessionRow is one line of a block's tree.
type sessionRow struct {
	kind    sessionRowKind
	key     string
	sv      sessionView // rowCard, and rowBrowser's session
	seat    seatPage    // rowBrowser of a session with no card, else zero
	path    string      // rowEditor: the checkout
	editor  editorNode  // rowEditor
	channel channelView // rowChannel
	// depth is the row's level; its elbow leaves the ring of level depth-1.
	depth int
	// lanes says, per level under depth-1, whether that level's line runs on
	// past this row to a later sibling.
	lanes []bool
	tail  bool // the last row under its parent: the elbow stops here
	// stub is a line from the row's ring down to its first child.
	stub bool
	// inset is the room before a row under a bot, 0 for any other.
	inset  unit.Dp
	kids   int // sessions under a mother, drawn or folded
	folded bool
	mark   string // a folded mother's markWait / markDone
	// motion is the row's share of a run opening or closing it, nil at rest.
	motion *rowMotion
}

// sessionRows lays a block's sessions out as trees: every session but a bot
// whose origin is in the block hangs from it, a level deeper each generation,
// in stored order, with its browser and the files it holds open under it.
// folded reports a mother's stored fold.
func sessionRows(sessions []sessionView, folded func(id string) bool, editors map[string][]editorNode) []sessionRow {
	t, roots := rootTree(sessions, folded, editors)
	for i, root := range roots {
		t.walk(root, 0, nil, i == len(roots)-1, map[string]bool{})
	}
	return t.rows
}

// rootTree is the tree of sessions and its roots, the bots and the sessions
// whose mother is not among them, in stored order.
func rootTree(sessions []sessionView, folded func(id string) bool, editors map[string][]editorNode) (*tree, []*sessionView) {
	in := make(map[string]bool, len(sessions))
	for _, sv := range sessions {
		in[sv.ID] = true
	}
	children := map[string][]*sessionView{}
	roots := make([]*sessionView, 0, len(sessions))
	for i := range sessions {
		sv := &sessions[i]
		if up := sv.treeMother(); in[up] && up != sv.ID {
			children[up] = append(children[up], sv)
			continue
		}
		roots = append(roots, sv)
	}
	return &tree{children: children, folded: folded, editors: editors}, roots
}

const editorRowPrefix = "__editor__:"

// blockRows is a block's rows: its sessions, each with its browser and its
// open files under it.
func blockRows(b blockView, sessions []sessionView) []sessionRow {
	folded := func(id string) bool { return b.motherFolds[id] }
	if b.kind == blockBots && !b.ofLayout {
		sessions = hungUnder(sessions, strings.TrimPrefix(b.key, botBlockPrefix))
	}
	rows := withoutCarriedBrowser(sessionRows(sessions, folded, b.editors), b.carried)
	if b.kind == blockBots && !b.ofLayout {
		underBot(rows)
	}
	return rows
}

// hungUnder is sessions with every one whose mother is not among them hung from
// bot: a seat or a routine session has no row, and a closed opener leaves none.
func hungUnder(sessions []sessionView, bot string) []sessionView {
	in := make(map[string]bool, len(sessions))
	for _, sv := range sessions {
		in[sv.ID] = true
	}
	out := slices.Clone(sessions)
	for i := range out {
		if in[bot] && out[i].ID != bot && !in[out[i].treeMother()] {
			out[i].under = bot
		}
	}
	return out
}

// underBot sets the rows under a bot, the first one, a level up: they stand
// under it in its face's column, with no line to it.
func underBot(rows []sessionRow) {
	if len(rows) == 0 || rows[0].kind != rowCard || !rows[0].sv.isBot() {
		return
	}
	rows[0].stub = false
	for i := 1; i < len(rows); i++ {
		r := &rows[i]
		if r.depth == 0 {
			continue
		}
		// A browser or a file starts under the name, a session's mark under
		// the face.
		r.inset = underBotInset
		if r.kind != rowCard {
			r.inset = 2 * underBotInset
		}
		r.depth--
		if len(r.lanes) > 0 {
			r.lanes = r.lanes[1:]
		}
	}
}

// withoutCarriedBrowser is rows without the browsers under the session in the
// air, so its card moves alone in the list as a mother folded over her
// children does; they open under it again where it lands.
func withoutCarriedBrowser(rows []sessionRow, carried string) []sessionRow {
	at := slices.IndexFunc(rows, func(r sessionRow) bool { return r.kind == rowCard && r.sv.ID == carried })
	if at < 0 {
		return rows
	}
	end := at + 1
	for end < len(rows) && rows[end].kind == rowBrowser {
		end++
	}
	if rows[end-1].kind == rowBrowser && rows[end-1].tail {
		rows[at].stub = false
	}
	return slices.Delete(rows, at+1, end)
}

// tree builds sessionRows' rows depth first.
type tree struct {
	children map[string][]*sessionView
	folded   func(id string) bool
	editors  map[string][]editorNode
	rows     []sessionRow
}

// descendants is everything under id, its children's children included.
func (t *tree) descendants(id string, seen map[string]bool) []*sessionView {
	var out []*sessionView
	for _, kid := range t.children[id] {
		if seen[kid.ID] {
			continue
		}
		seen[kid.ID] = true
		out = append(append(out, kid), t.descendants(kid.ID, seen)...)
	}
	return out
}

// walk adds sv at depth and, unless it is folded, its browsers and its group
// under it. seen guards against an origin cycle.
func (t *tree) walk(sv *sessionView, depth int, lanes []bool, tail bool, seen map[string]bool) {
	if seen[sv.ID] {
		return
	}
	seen[sv.ID] = true
	all := t.descendants(sv.ID, maps.Clone(seen))
	row := sessionRow{kind: rowCard, key: sv.ID, sv: *sv, depth: depth, lanes: lanes, tail: tail, kids: len(all),
		folded: len(all) > 0 && t.folded(sv.ID)}
	if row.folded {
		row.mark = treeMark(all)
	}
	open := len(all) > 0 && !row.folded
	var browsers []sessionRow
	if sv.browser {
		browsers = append(browsers, sessionRow{sv: *sv})
	}
	for _, p := range sv.seatPages {
		browsers = append(browsers, sessionRow{sv: p.sv, seat: p})
	}
	if row.folded {
		browsers = nil
	}
	var files []editorNode
	if !row.folded {
		files = t.editors[sv.ID]
	}
	row.stub = open || len(browsers) > 0 || len(files) > 0
	t.rows = append(t.rows, row)
	for i, r := range browsers {
		r.kind, r.key, r.depth, r.lanes = rowBrowser, browserRowKey(r.sv.ID), depth+1, childLanes(row)
		r.tail = !open && len(files) == 0 && i == len(browsers)-1
		t.rows = append(t.rows, r)
	}
	for i, n := range files {
		t.rows = append(t.rows, sessionRow{kind: rowEditor, key: editorRowPrefix + sv.ID + ":" + n.path, path: sv.path, editor: n,
			depth: depth + 1, lanes: childLanes(row), tail: !open && i == len(files)-1})
	}
	if open {
		t.group(sv, depth+1, childLanes(row), seen)
	}
}

// childLanes are the lanes of a row's children: its own, and its parent's
// line when that runs on past it.
func childLanes(r sessionRow) []bool {
	if r.depth == 0 {
		return nil
	}
	return append(slices.Clone(r.lanes), !r.tail)
}

// group lays a mother's children out at depth, in stored order.
func (t *tree) group(mother *sessionView, depth int, lanes []bool, seen map[string]bool) {
	kids := t.children[mother.ID]
	for i, sv := range kids {
		t.walk(sv, depth, lanes, i == len(kids)-1, seen)
	}
}

// treeMark is what a folded mother says about her hidden children: one
// waiting on the user outranks a finished turn nobody read.
func treeMark(kids []*sessionView) string {
	mark := markNone
	for _, sv := range kids {
		if sv.status == statusWaiting {
			return markWait
		}
		if sv.unread {
			mark = markDone
		}
	}
	return mark
}
