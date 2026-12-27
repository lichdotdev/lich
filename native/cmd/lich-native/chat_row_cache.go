package main

import (
	"slices"
	"time"
	"unsafe"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// chatRowCache keeps the rows a conversation was last folded to. Most frames
// move something else than the conversation, and a turn being written changes
// its own rows alone, while folding a long conversation again costs megabytes.
type chatRowCache struct {
	items   []backend.ChatItem
	kind    string
	running bool
	fold    turnFold
	rows    []chatRow
	// ticking are the rows whose took still runs.
	ticking []int
	// The turns before the last one: their items, their rows, the first of
	// rows, and the day the last of them began.
	headItems, headRows int
	headDay             time.Time

	sentIn []backend.ChatItem
	sent   []string
}

// rowsOf is fold's rows, good until the next call, and the first row that may be
// another than the last call's, their times aside: len(rows) for none.
func (c *chatRowCache) rowsOf(items []backend.ChatItem, kind string, running bool, now time.Time, fold turnFold) (rows []chatRow, changed int) {
	moved := c.fold.checkout != fold.checkout
	c.fold = fold
	if c.rows != nil && !moved && c.kind == kind && c.running == running && sameItems(c.items, items) {
		for _, i := range c.ticking {
			c.rows[i].tick(now)
		}
		return c.rows, len(c.rows)
	}
	head := lastTurnStart(items)
	if moved || c.kind != kind || c.headItems != head || len(c.items) < head || !slices.EqualFunc(c.items[:head], items[:head], sameItem) {
		c.rows, c.headDay = fold.rows(time.Time{}, items[:head], kind, false, now)
		c.headItems, c.headRows = head, len(c.rows)
	} else {
		changed = c.headRows
	}
	tail, _ := fold.rows(c.headDay, items[head:], kind, running, now)
	c.rows = append(c.rows[:c.headRows], tail...)
	c.items, c.kind, c.running = items, kind, running
	c.ticking = c.ticking[:0]
	for i := c.headRows; i < len(c.rows); i++ {
		if r := &c.rows[i]; r.since > 0 && (r.live || r.kind == chatRowLive) {
			c.ticking = append(c.ticking, i)
		}
	}
	return c.rows, changed
}

// sentOf is sentHistory.
func (c *chatRowCache) sentOf(items []backend.ChatItem) []string {
	if !sameItems(c.sentIn, items) {
		c.sentIn, c.sent = items, sentHistory(items)
	}
	return c.sent
}

// lastTurnStart is where the conversation's last turn begins when the turns
// before it can be folded without it: 0 when turns are out of order, when it
// opens with a call, whose row may join the one above, or when one before it
// still waits on the person, which keeps the last turn from folding.
func lastTurnStart(items []backend.ChatItem) int {
	at := len(items)
	for at > 0 && items[at-1].Turn == items[len(items)-1].Turn {
		at--
	}
	if at == 0 || items[at].Kind != api.ItemUser && items[at].Kind != api.ItemAgent {
		return 0
	}
	for i := range at {
		if items[i].Turn >= items[at].Turn {
			return 0
		}
	}
	if head := items[:at]; questionWaiting(head) != nil || permissionWaiting(head) != nil {
		return 0
	}
	return at
}

// sameItem is whether a and b are one item untouched: the store replaces an
// item whole, so one that changed has other pointers.
func sameItem(a, b backend.ChatItem) bool {
	return a.ID == b.ID && a.Kind == b.Kind && a.Turn == b.Turn && a.Text == b.Text && a.At == b.At &&
		a.Model == b.Model && a.Effort == b.Effort && a.Login == b.Login &&
		a.Notice == b.Notice && a.Detail == b.Detail && a.Again == b.Again &&
		a.Tool == b.Tool && a.Permission == b.Permission && a.Question == b.Question && a.Plan == b.Plan && a.Compaction == b.Compaction &&
		len(a.Files) == len(b.Files) && unsafe.SliceData(a.Files) == unsafe.SliceData(b.Files)
}
