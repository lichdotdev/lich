package main

import (
	"slices"

	"github.com/lichdotdev/lich/native/backend"
)

// The block keys: the pinned block, the sessions filed nowhere, and each
// folder, prefixed so a folder can never be named like another key.
const (
	pinnedBlockKey  = "__pinned__"
	rootBlockKey    = "__root__"
	botsBlockKey    = "__bots__"
	folderKeyPrefix = "__folder__:"
)

// blockKind is which block a session is drawn in.
type blockKind int

const (
	// blockLoose is the sessions filed nowhere, whatever checkout they run in.
	blockLoose blockKind = iota
	blockPinned
	blockFolder
	// blockBots is the project's bots, in a section of their own: no folder
	// or pin files a bot.
	blockBots
)

// The marks a folded block draws for the cards it hides (collapsedMark).
const (
	markNone = ""
	markWait = "wait"
	markDone = "done"
)

// sessionBlock is one sidebar block over the stored session order. path is
// the checkout ("" for the project root) and folder the folder's name; both
// are "" for the kinds they do not apply to.
type sessionBlock struct {
	key      string
	kind     blockKind
	folder   string
	path     string
	sessions []backend.Session
}

// blockOf orders the checks by precedence: pin, then folder, then the one
// list of sessions filed nowhere.
func blockOf(s backend.Session) blockKind {
	switch {
	case s.Pinned:
		return blockPinned
	case s.Folder != "":
		return blockFolder
	}
	return blockLoose
}

func folderKey(name string) string { return folderKeyPrefix + name }

// blockKeyOf is the block s lands in: its folder, or the one list of the
// sessions filed nowhere, whatever checkout they run in.
func blockKeyOf(s backend.Session) string {
	if blockOf(s) == blockFolder {
		return folderKey(s.Folder)
	}
	return rootBlockKey
}

// sessionBlocks groups the sessions into blocks, without walls: the pinned
// block first, then folders and checkouts interleaved, each landing where its
// first card sits in the stored list and keeping that order inside. Block
// order lives nowhere else, which is what lets a drag move a folder past a
// checkout by moving its cards in the flat list. A child goes where its tree's
// root goes (placedBy), so it sits with its mother whatever checkout it runs in.
func sessionBlocks(sessions []backend.Session) []sessionBlock {
	var blocks []sessionBlock
	var pinned []backend.Session
	at := map[string]int{}
	byID := make(map[string]backend.Session, len(sessions))
	for _, s := range sessions {
		byID[s.ID] = s
	}
	roots := rootsOf(sessions)
	for _, s := range sessions {
		place := placedBy(s, byID, roots)
		kind := blockOf(place)
		if kind == blockPinned {
			pinned = append(pinned, s)
			continue
		}
		key := blockKeyOf(place)
		i, ok := at[key]
		if !ok {
			i = len(blocks)
			at[key] = i
			b := sessionBlock{key: key, kind: kind}
			if kind == blockFolder {
				b.folder = place.Folder
			}
			blocks = append(blocks, b)
		}
		blocks[i].sessions = append(blocks[i].sessions, s)
	}
	// The sessions filed nowhere come first, the folders after them.
	if i := slices.IndexFunc(blocks, func(b sessionBlock) bool { return b.key == rootBlockKey }); i > 0 {
		loose := blocks[i]
		blocks = slices.Insert(slices.Delete(blocks, i, i+1), 0, loose)
	}
	if len(pinned) == 0 {
		return blocks
	}
	return append([]sessionBlock{{key: pinnedBlockKey, kind: blockPinned, sessions: pinned}}, blocks...)
}

// splitBots takes the bots out of sessions, each with the children no folder
// or pin took: a bot's tree goes where the bot goes.
func splitBots(sessions []backend.Session, isBot func(id string) bool) (bots, rest []backend.Session) {
	roots := rootsOf(sessions)
	for _, s := range sessions {
		if isBot(s.ID) || (!s.Pinned && s.Folder == "" && isBot(roots[s.ID])) {
			bots = append(bots, s)
			continue
		}
		rest = append(rest, s)
	}
	return bots, rest
}

// collapsedMark is what a folded block says about its hidden cards: a session
// waiting on the user outranks a finished turn nobody read, and neither says
// how many. It reads the notification queue, already "everything worth
// surfacing", so it needs no rule of its own about what counts as news.
func collapsedMark(pending []pendingStatus, ids []string) string {
	done := false
	for _, p := range pending {
		if !slices.Contains(ids, p.ID) {
			continue
		}
		if p.Status == statusWaiting {
			return markWait
		}
		done = done || p.Status == statusDone
	}
	if done {
		return markDone
	}
	return markNone
}

// checkoutsOf names the checkouts ("" for the project root) a block's cards
// belong to, once each in card order: where a folder's + can open a session.
func checkoutsOf(sessions []backend.Session) []string {
	var paths []string
	for _, s := range sessions {
		if !slices.Contains(paths, s.Path) {
			paths = append(paths, s.Path)
		}
	}
	return paths
}

// foldersOf names a project's folders in the order their first card sits,
// the order their blocks are drawn in. Read off the unfiltered list: a folder
// hidden by a filter is still one the user can file into.
func foldersOf(sessions []backend.Session) []string {
	var names []string
	for _, s := range sessions {
		if s.Folder != "" && !slices.Contains(names, s.Folder) {
			names = append(names, s.Folder)
		}
	}
	return names
}

// sharedColor is the palette color every card of a folder wears, "" when they
// differ or are untinted.
func sharedColor(sessions []backend.Session) string {
	if len(sessions) == 0 {
		return ""
	}
	first := sessions[0].Color
	if _, ok := cardColors[first]; !ok {
		return ""
	}
	for _, s := range sessions[1:] {
		if s.Color != first {
			return ""
		}
	}
	return first
}

// reorderSubset hands ids to the slots of the sessions member picks and
// leaves every other session where it is. ids not naming that subset exactly
// yields a repeat rather than a gap, which applyOrder (and the backend's
// caller) rejects whole: that is how a drag raced by a close is dropped.
func reorderSubset(stored []backend.Session, ids []string, member func(backend.Session) bool) []string {
	queue := slices.Clone(ids)
	out := make([]string, len(stored))
	for i, s := range stored {
		out[i] = s.ID
		if member(s) && len(queue) > 0 {
			out[i], queue = queue[0], queue[1:]
		}
	}
	return out
}

// orderBlocks is the flat id order laying blocks out in keys order, each
// keeping its own. A key naming no block contributes nothing, so the result
// fails applyOrder rather than silently dropping that block's sessions.
func orderBlocks(blocks []sessionBlock, keys []string) []string {
	var ids []string
	for _, key := range keys {
		if i := slices.IndexFunc(blocks, func(b sessionBlock) bool { return b.key == key }); i >= 0 {
			for _, s := range blocks[i].sessions {
				ids = append(ids, s.ID)
			}
		}
	}
	return ids
}

// dragOrder is the stored order that lays the movable blocks (all but the
// pinned one) out in keys. The slots it may fill are the cards those blocks
// drew, so a pinned card keeps its slot and lands back among its neighbors
// once unpinned.
func dragOrder(stored []backend.Session, blocks []sessionBlock, keys []string) []string {
	moved := map[string]bool{}
	var movable []sessionBlock
	for _, b := range blocks {
		if b.kind == blockPinned {
			continue
		}
		movable = append(movable, b)
		for _, s := range b.sessions {
			moved[s.ID] = true
		}
	}
	return reorderSubset(stored, orderBlocks(movable, keys), func(s backend.Session) bool { return moved[s.ID] })
}

// blockOrder is the order a drag inside block commits: ids fill the slots of
// the cards that block drew, asked of the block rather than restated as a rule
// about pins and paths.
func blockOrder(stored []backend.Session, block sessionBlock, ids []string) []string {
	drawn := map[string]bool{}
	for _, s := range block.sessions {
		drawn[s.ID] = true
	}
	return reorderSubset(stored, ids, func(s backend.Session) bool { return drawn[s.ID] })
}

// applyOrder returns sessions in ids order, false when
// ids does not name exactly that set (a close raced the drag).
func applyOrder(sessions []backend.Session, ids []string) ([]backend.Session, bool) {
	if len(ids) != len(sessions) {
		return nil, false
	}
	next := make([]backend.Session, 0, len(ids))
	for _, id := range ids {
		i := slices.IndexFunc(sessions, func(s backend.Session) bool { return s.ID == id })
		if i < 0 || slices.ContainsFunc(next, func(s backend.Session) bool { return s.ID == id }) {
			return nil, false
		}
		next = append(next, sessions[i])
	}
	return next, true
}

// fileSessions files the sessions ids names under folder, or unfiled for "",
// the stored order untouched. false when ids names none of them.
func fileSessions(sessions []backend.Session, ids []string, folder string) ([]backend.Session, bool) {
	return refile(sessions, func(s backend.Session) bool { return slices.Contains(ids, s.ID) }, folder)
}

// renameFolder moves every session filed under from to to, or out of any folder
// for "". An empty from is refused, or it would sweep every unfiled session
// into a folder nobody asked for.
func renameFolder(sessions []backend.Session, from, to string) ([]backend.Session, bool) {
	if from == "" {
		return sessions, false
	}
	return refile(sessions, func(s backend.Session) bool { return s.Folder == from }, to)
}

func refile(sessions []backend.Session, picked func(backend.Session) bool, folder string) ([]backend.Session, bool) {
	if !slices.ContainsFunc(sessions, picked) {
		return sessions, false
	}
	next := slices.Clone(sessions)
	for i := range next {
		if picked(next[i]) {
			next[i].Folder = folder
		}
	}
	return next, true
}

// folderTint is the color a folder wears (its cards' shared one) and the
// sessions of ids filed into it that must take it, so it keeps wearing it:
// a folder's color is its cards', and one card without it would take it off.
// A pinned card is drawn out of the folder, so it has no say.
func folderTint(sessions []backend.Session, ids []string, folder string) (string, []string) {
	if folder == "" {
		return "", nil
	}
	members := slices.DeleteFunc(slices.Clone(sessions), func(s backend.Session) bool {
		return s.Folder != folder || s.Pinned || slices.Contains(ids, s.ID)
	})
	tint := sharedColor(members)
	if tint == "" {
		return "", nil
	}
	var repaint []string
	for _, s := range sessions {
		if slices.Contains(ids, s.ID) && s.Color != tint {
			repaint = append(repaint, s.ID)
		}
	}
	return tint, repaint
}
