package main

import (
	"slices"
	"strconv"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// chatFilesShown is how many of a turn's files show under its answer: a long
// list would push the answer out of view.
const chatFilesShown = 5

// turnFold is what folding finished turns takes besides their rows: how the
// turn called ended, "" when nobody said, and the checkout its files are in.
type turnFold struct {
	stop     func(turn int) string
	checkout string
}

// rows is chatRowsAfter with every finished turn folded.
func (f turnFold) rows(turnDay time.Time, items []backend.ChatItem, kind string, running bool, now time.Time) ([]chatRow, time.Time) {
	rows, day := chatRowsAfter(turnDay, items, kind, running, now)
	last := 0
	for _, it := range items {
		last = max(last, it.Turn)
	}
	open := running || questionWaiting(items) != nil || permissionWaiting(items) != nil
	pieces := map[int]int{}
	for i, r := range rows {
		if i == 0 || chatRowTurn(rows[i-1]) != chatRowTurn(r) {
			pieces[chatRowTurn(r)]++
		}
	}
	out := make([]chatRow, 0, len(rows)+2)
	for i := 0; i < len(rows); {
		turn, j := chatRowTurn(rows[i]), i+1
		for j < len(rows) && chatRowTurn(rows[j]) == turn {
			j++
		}
		// A turn a late item split around another is left as it came.
		if turn == last && open || pieces[turn] > 1 {
			out = append(out, rows[i:j]...)
		} else {
			out = append(out, f.turn(rows[i:j], turn)...)
		}
		i = j
	}
	return out, day
}

// turn folds one finished turn: each stretch of work between what the person
// said is tucked under a line of its own but for its answer, and the files the
// turn changed stand once each at its end.
func (f turnFold) turn(rows []chatRow, turn int) []chatRow {
	reason := ""
	if f.stop != nil {
		reason = f.stop(turn)
	}
	// The marker of the person's compaction closes its turn, however it ended.
	if slices.ContainsFunc(rows, func(r chatRow) bool { return isItemOf(r, api.ItemCompaction) && !r.item.Compaction.Auto }) {
		reason = ""
	}
	if slices.ContainsFunc(rows, func(r chatRow) bool { return isItemOf(r, api.ItemNotice) && r.item.Login }) {
		reason = stopError
	}
	// The notice that says why is the line the failed turn ends on.
	if failedRows(rows) {
		reason = ""
	}
	out := make([]chatRow, 0, len(rows)+2)
	var edits []backend.ChatItem
	stretch := 0
	for i := 0; i <= len(rows); {
		j := i
		for j < len(rows) && !standsAlone(rows[j]) {
			j++
		}
		head := chatRow{kind: chatRowDone, turn: turn, run: "done:" + strconv.Itoa(turn)}
		if stretch > 0 {
			head.run += ":" + strconv.Itoa(stretch)
		}
		if j == len(rows) {
			head.reason = reason
		}
		if i > 0 && isItemOf(rows[i-1], api.ItemUser) && !rows[i-1].command {
			head.since = rows[i-1].item.At
		}
		at := len(out)
		out, edits = foldStretch(out, edits, head, rows[i:j])
		if carriesOn(rows[j:]) {
			for k := at; k < len(out); k++ {
				out[k].foot = false
			}
		}
		if len(out) > at && out[at].kind == chatRowDone {
			stretch++
		}
		if j < len(rows) {
			out = append(out, rows[j])
		}
		i = j + 1
	}
	return append(out, f.files(edits, turn)...)
}

// carriesOn is whether rest opens on a compaction the agent wrote through: the
// text before it is on the way to the answer.
func carriesOn(rest []chatRow) bool {
	if len(rest) == 0 || !isItemOf(rest[0], api.ItemCompaction) || !rest[0].item.Compaction.Auto {
		return false
	}
	_, last := answerOf(rest)
	return last >= 0
}

// foldStretch adds to out the stretch of work rows under head, left out when it
// has nothing to fold or to say, and to edits the calls that changed a file.
func foldStretch(out []chatRow, edits []backend.ChatItem, head chatRow, rows []chatRow) ([]chatRow, []backend.ChatItem) {
	first, last := answerOf(rows)
	at := len(out)
	out = append(out, head)
	began, ended := int64(0), int64(0)
	for i, r := range rows {
		from, to := rowSpan(r)
		if from > 0 && (began == 0 || from < began) {
			began = from
		}
		ended = max(ended, to)
		if r.kind == chatRowEdit && r.item.Tool.State != api.ToolFailed && !callRunning(r.item) {
			edits = append(edits, r.item)
			continue
		}
		answer := i >= first && i <= last
		r.foot = answer && !r.more
		if !answer && tucks(r) {
			r.tucked, head.folds = head.run, true
		}
		out = append(out, r)
	}
	if head.since > 0 {
		began = head.since
	}
	if began > 0 {
		head.took = time.Duration(max(ended-began, 0)) * time.Millisecond
	}
	head.since = 0
	if !head.folds && head.reason != stopCancelled && head.reason != stopError {
		return slices.Delete(out, at, at+1), edits
	}
	out[at] = head
	return out, edits
}

// answerOf is the last run of the agent's texts in rows, first after last for
// none.
func answerOf(rows []chatRow) (first, last int) {
	for i, row := range slices.Backward(rows) {
		if !isItemOf(row, api.ItemAgent) {
			continue
		}
		first = i
		for first > 0 && rows[first-1].more {
			first--
		}
		return first, i
	}
	return 0, -1
}

func isItemOf(r chatRow, kind string) bool { return r.kind == chatRowItem && r.item.Kind == kind }

// standsAlone is whether r is the person's or marks the conversation, and so
// ends a stretch of work: a message, an answer to a question, their command, a
// day or a compaction.
func standsAlone(r chatRow) bool {
	return r.kind == chatRowDay ||
		isItemOf(r, api.ItemUser) || isItemOf(r, api.ItemQuestion) || isItemOf(r, api.ItemCompaction)
}

// tucks is whether r is the agent's way to its answer. A notice is lich's or
// the provider's word to the person, and is never hidden.
func tucks(r chatRow) bool {
	return r.kind == chatRowWork || r.kind == chatRowEdit || isItemOf(r, api.ItemAgent) || isItemOf(r, api.ItemThought) || isItemOf(r, api.ItemPermission)
}

// rowSpan is when r began and ended, unix ms, 0 for unknown.
func rowSpan(r chatRow) (from, to int64) {
	if r.kind == chatRowWork {
		return r.since, r.ended
	}
	from, to = r.item.At, r.item.At
	if r.item.Tool != nil {
		to = max(to, r.item.Tool.Ended)
	}
	return from, to
}

// files are the rows of what a turn's edits changed: one a file with all its
// edits, under a head when there are several, those past chatFilesShown
// behind a line that shows them.
func (f turnFold) files(edits []backend.ChatItem, turn int) []chatRow {
	var paths []string
	of := map[string][]backend.ChatItem{}
	for _, it := range edits {
		p := editPath(it.Tool, f.checkout)
		if of[p] == nil {
			paths = append(paths, p)
		}
		of[p] = append(of[p], it)
	}
	n := strconv.Itoa(turn)
	var rows []chatRow
	if len(paths) > 1 {
		rows = append(rows, chatRow{kind: chatRowFiles, turn: turn, edits: edits, count: len(paths), cardTop: true})
	}
	// One more is as tall as the line that would hide it.
	shown := len(paths)
	if shown > chatFilesShown+1 {
		shown = chatFilesShown
	}
	for i, p := range paths {
		r := chatRow{kind: chatRowEdit, turn: turn, edits: of[p], editAbove: len(paths) > 1,
			item: backend.ChatItem{ID: "changed:" + n + "#" + p, Kind: api.ItemTool, Turn: turn, Tool: of[p][0].Tool}}
		if i >= shown {
			r.tucked = "files-rest:" + n
		}
		r.cardTop = i == 0 && len(paths) == 1
		r.cardEnd = i == len(paths)-1 && shown == len(paths)
		rows = append(rows, r)
	}
	if hidden := len(paths) - shown; hidden > 0 {
		rows = append(rows, chatRow{kind: chatRowFilesRest, turn: turn, run: "files-rest:" + n, count: hidden, editAbove: true, cardEnd: true})
	}
	return rows
}
