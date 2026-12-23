package main

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

type chatRowKind uint8

const (
	chatRowItem      chatRowKind = iota // one item as it is
	chatRowWork                         // a run of tool calls between the agent's words, folded into one line
	chatRowEdit                         // a call that changed a file, its diff under it, out of the turn's fold
	chatRowLive                         // the turn in flight, unless a permission or a question says it waits
	chatRowDay                          // the day a turn starts on, when it is not the day of the turn before
	chatRowDone                         // the line a finished turn's work is folded under
	chatRowFiles                        // the head of the files a finished turn changed
	chatRowFilesRest                    // the line that shows the rest of them
)

// chatRow is one line of the chat view.
type chatRow struct {
	kind chatRowKind
	item backend.ChatItem // chatRowItem, chatRowEdit
	// day is a day row's moment, unix ms: when the turn it starts began.
	day int64
	// more marks an answer's text another follows in the turn, with nothing
	// between them: the run reads as one answer, so only its last text keeps
	// the time and copy line, and runText is what that copy takes, every text
	// of the run joined; empty for a text alone.
	more    bool
	runText string
	// live marks the row's item as alive: the thought being thought, the
	// answer being written, a turn's tool calls while one of them runs.
	// movable marks a live row whose turn waits on a command Ctrl+B moves,
	// and compacting one whose turn is compacting.
	live, movable, compacting bool
	// ended is when a work row's turn last did something, unix ms.
	ended int64
	// turn, tools and took are a work row's: its tool calls and how long they
	// ran; a live row has the turn and how long it has run, and a done row the
	// turn and how long its work took.
	turn  int
	tools []backend.ChatItem
	took  time.Duration
	// since is when a row whose took still runs began, unix ms.
	since int64
	// reason is why a done row's turn stopped, and folds whether it has work
	// folded under it.
	reason string
	folds  bool
	// tucked is the fold a row is drawn in only while open, "" for none.
	tucked string
	// command marks the person's message that ran a shell command, and call is
	// the command's call, nil until the provider tells of it.
	command bool
	call    *backend.ChatToolCall
	// foot marks the answer of a finished turn, whose time, model and copy
	// stand under it.
	foot bool
	// count is how many files a files row stands for.
	count int
	// run names a work row by its first call's id, and is the key of the fold
	// a done row and a files rest row open.
	run string
	// edits are the calls a files row, or the row of a file a finished turn
	// changed, stands for.
	edits []backend.ChatItem
	// editAbove marks an edit row with another right above it, with nothing
	// between them: they read as one group.
	editAbove bool
	// cardTop and cardEnd mark the ends of the card of a turn's files.
	cardTop, cardEnd bool
}

// chatRun is one run of a turn's tool calls, from one of the agent's texts to
// the next: the calls, and when the first began and the last ended, unix ms.
type chatRun struct {
	tools      []backend.ChatItem
	start, end int64
}

type chatTurnSpan struct {
	start, end int64
	// began is the first time any item of the turn carries, 0 for none: a
	// conversation read back from the provider may leave the person's message
	// without one, and its answer still tells the day.
	began int64
}

// chatRows lays items out as the view draws them: each turn's tool calls
// folded into one work row where its first one was, and while running, a
// live row last, which a waiting permission's or question's box stands in for. A turn has run from its first item to its last, or to now
// while it is the one in flight, a tool call's end included: most histories
// carry no durations.
//
// In a chat of kind whose provider runs the person's shell command, the call
// right after their "!" message is that command's: it is drawn in the message,
// kept out of the turn's work row, whose agent answers after it.
func chatRows(items []backend.ChatItem, kind string, running bool, now time.Time) []chatRow {
	rows, _ := chatRowsAfter(time.Time{}, items, kind, running, now)
	return rows
}

// chatRowsAfter is chatRows of the turns that follow one begun on turnDay,
// zero for none, and the day the last of them began.
func chatRowsAfter(turnDay time.Time, items []backend.ChatItem, kind string, running bool, now time.Time) ([]chatRow, time.Time) {
	if slices.ContainsFunc(items, isPlan) {
		items = slices.DeleteFunc(slices.Clone(items), isPlan)
	}
	// The item being produced is the conversation's last, while it runs.
	liveID := ""
	if running && len(items) > 0 {
		liveID = items[len(items)-1].ID
	}
	waiting := permissionWaiting(items) != nil || questionWaiting(items) != nil
	items = withoutAsks(items)
	spans := map[int]*chatTurnSpan{}
	shell := map[string]bool{}
	runsShell := slices.Contains(chatRunShellKinds, kind)
	var prev backend.ChatItem
	last := 0
	// runs are the work rows by their first call's id, runOf each call's run
	// and open the run each turn's next call joins, none once the agent or
	// the person speaks.
	runs := map[string]*chatRun{}
	runOf := map[string]string{}
	open := map[int]string{}
	for _, it := range items {
		if it.Kind == api.ItemTool && prev.Turn == it.Turn && isCommand(prev, runsShell) {
			shell[it.ID] = true
		}
		prev = it
		sp := spans[it.Turn]
		if sp == nil {
			sp = &chatTurnSpan{start: it.At, end: it.At}
			spans[it.Turn] = sp
		}
		sp.start, sp.end = min(sp.start, it.At), max(sp.end, it.At)
		if it.At > 0 && (sp.began == 0 || it.At < sp.began) {
			sp.began = it.At
		}
		if it.Kind == api.ItemTool && !shell[it.ID] {
			if !isEdit(it) {
				joinRun(runs, runOf, open, it)
			}
			if it.Tool != nil {
				sp.end = max(sp.end, it.Tool.Ended)
			}
		}
		if it.Kind == api.ItemAgent || it.Kind == api.ItemUser {
			delete(open, it.Turn)
		}
		last = max(last, it.Turn)
	}
	rows := make([]chatRow, 0, len(items)+2)
	folded := map[string]bool{}
	for _, it := range items {
		if began := spans[it.Turn].began; it.Kind == api.ItemUser && began > 0 {
			day := time.UnixMilli(began).In(now.Location())
			if !turnDay.IsZero() && !sameDay(turnDay, day) {
				rows = append(rows, chatRow{kind: chatRowDay, day: began, turn: it.Turn})
			}
			turnDay = day
		}
		if it.Kind == api.ItemCompaction && !drawnCompaction(it) || asksInComposer(it) {
			continue
		}
		if it.Kind != api.ItemTool {
			r := chatRow{kind: chatRowItem, item: it, command: isCommand(it, runsShell)}
			r.live = it.ID == liveID && (it.Kind == api.ItemAgent || it.Kind == api.ItemThought || r.command)
			// Thoughts back to back read as one: the first keeps its id, so
			// its fold stays put while the rest streams into its text.
			if it.Kind == api.ItemThought && len(rows) > 0 {
				prev := &rows[len(rows)-1]
				if prev.kind == chatRowItem && prev.item.Kind == api.ItemThought && prev.item.Turn == it.Turn {
					prev.item.Text += "\n\n" + it.Text
					prev.live = r.live
					continue
				}
			}
			rows = append(rows, r)
			continue
		}
		if shell[it.ID] {
			said := &rows[len(rows)-1]
			said.call, said.live = it.Tool, running && it.Turn == last && callRunning(it)
			rows = append(rows, fileRows(it)...)
			continue
		}
		if isEdit(it) {
			rows = append(rows, chatRow{kind: chatRowEdit, item: it, turn: it.Turn, live: running && it.Turn == last && callRunning(it)})
			continue
		}
		id := runOf[it.ID]
		if folded[id] {
			rows = append(rows, fileRows(it)...)
			continue
		}
		folded[id] = true
		run := runs[id]
		live := running && it.Turn == last && toolRunning(run.tools)
		end := run.end
		if live {
			end = now.UnixMilli()
		}
		work := chatRow{kind: chatRowWork, turn: it.Turn, run: id, tools: run.tools, ended: run.end, live: live, since: run.start,
			took: time.Duration(max(end-run.start, 0)) * time.Millisecond}
		rows = append(rows, work)
		rows = append(rows, fileRows(it)...)
	}
	if running && !waiting {
		live := chatRow{kind: chatRowLive, turn: last, movable: movable(items), compacting: compactRunning(items)}
		if sp := spans[last]; sp != nil && sp.start > 0 && !now.IsZero() {
			live.since = sp.start
			live.tick(now)
		}
		rows = append(rows, live)
	}
	markAnswerRuns(rows)
	markEditRuns(rows)
	return rows, turnDay
}

// tick is r's time run at now.
func (r *chatRow) tick(now time.Time) {
	r.took = time.Duration(max(now.UnixMilli()-r.since, 0)) * time.Millisecond
}

// markEditRuns sets editAbove on each edit row that follows another.
func markEditRuns(rows []chatRow) {
	for i := 1; i < len(rows); i++ {
		rows[i].editAbove = rows[i].kind == chatRowEdit && rows[i-1].kind == chatRowEdit
	}
}

// joinRun puts call it in its turn's open run, or opens one with it.
func joinRun(runs map[string]*chatRun, runOf map[string]string, open map[int]string, it backend.ChatItem) {
	id, ok := open[it.Turn]
	if !ok {
		id = it.ID
		open[it.Turn] = id
		runs[id] = &chatRun{start: it.At, end: it.At}
	}
	run := runs[id]
	run.tools = append(run.tools, it)
	run.start, run.end = min(run.start, it.At), max(run.end, it.At)
	if it.Tool != nil {
		run.end = max(run.end, it.Tool.Ended)
	}
	runOf[it.ID] = id
}

// markAnswerRuns sets more and runText on each run of answer texts that follow
// one another in a turn.
func markAnswerRuns(rows []chatRow) {
	answer := func(r chatRow) bool { return r.kind == chatRowItem && r.item.Kind == api.ItemAgent }
	for i := 0; i < len(rows); {
		j := i
		for j+1 < len(rows) && answer(rows[j]) && answer(rows[j+1]) && rows[j+1].item.Turn == rows[j].item.Turn {
			j++
		}
		if j > i {
			texts := make([]string, 0, j-i+1)
			for k := i; k <= j; k++ {
				texts = append(texts, rows[k].item.Text)
				rows[k].more = k < j
			}
			rows[j].runText = strings.Join(texts, "\n\n")
		}
		i = j + 1
	}
}

// isEdit is whether it is a call that changed a file, whatever the provider
// names it: every provider's chat gives such a call a Diff, and only it.
func isEdit(it backend.ChatItem) bool { return it.Tool != nil && it.Tool.Diff != "" }

// fileRows are the files call it changed with no diff of its own, a shell
// command's edits among them, each an edit row of its own after the call, as
// an edit tool's are: the call's id and the path name it.
func fileRows(it backend.ChatItem) []chatRow {
	if it.Tool == nil || len(it.Tool.Files) == 0 {
		return nil
	}
	rows := make([]chatRow, 0, len(it.Tool.Files))
	for _, f := range it.Tool.Files {
		file := backend.ChatItem{ID: it.ID + "#" + f.Path, Kind: api.ItemTool, Turn: it.Turn, At: it.At,
			Tool: &backend.ChatToolCall{Name: it.Tool.Name, Title: f.Path, State: api.ToolDone, Diff: f.Diff}}
		rows = append(rows, chatRow{kind: chatRowEdit, item: file, turn: it.Turn})
	}
	return rows
}

// isPlan is whether it is the agent's task list, drawn over the composer
// (chat_plan.go) and not in the conversation.
func isPlan(it backend.ChatItem) bool { return it.Kind == api.ItemPlan }

// toolRunning is whether any of calls has not ended.
func toolRunning(calls []backend.ChatItem) bool { return slices.ContainsFunc(calls, callRunning) }

// movable is whether a running call of the last turn of items waits on a
// command Ctrl+B moves to the background: one an ended turn left unended is
// not alive.
func movable(items []backend.ChatItem) bool {
	if len(items) == 0 {
		return false
	}
	last := items[len(items)-1].Turn
	return slices.ContainsFunc(items, func(it backend.ChatItem) bool { return it.Turn == last && callRunning(it) && it.Tool.Movable })
}

// callRunning is whether the tool call it has not ended.
func callRunning(it backend.ChatItem) bool {
	return it.Tool != nil && (it.Tool.State == api.ToolPending || it.Tool.State == api.ToolRunning)
}

// chatLiveKey is the live line's key: there is one at most.
const chatLiveKey = "live"

// chatRowKey names a row for its entry: an item by its id, the others by the
// turn they belong to.
func chatRowKey(r chatRow) string {
	switch r.kind {
	case chatRowWork:
		return "work:" + r.run
	case chatRowDay:
		return "day:" + strconv.Itoa(r.turn)
	case chatRowDone:
		return r.run
	case chatRowFiles:
		return "files:" + strconv.Itoa(r.turn)
	case chatRowFilesRest:
		return r.run
	case chatRowLive:
		return chatLiveKey
	}
	return r.item.ID
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// permissionWaiting is the first permission item still unanswered, nil for
// none: one that comes while another waits never takes its place under the
// pointer. One the provider withdrew, or a stop dismissed, waits no more.
func permissionWaiting(items []backend.ChatItem) *backend.ChatItem {
	for i := range items {
		if it := &items[i]; it.Kind == api.ItemPermission && permitWaits(it.Permission) {
			return it
		}
	}
	return nil
}

func permitWaits(p *backend.ChatPermission) bool {
	return p != nil && p.Chosen == "" && p.Tool.State != api.ToolFailed
}

// permitDenied is whether the person answered p with a reject, once or always.
func permitDenied(p *backend.ChatPermission) bool {
	return p != nil && p.Chosen != "" && slices.ContainsFunc(p.Options, func(o api.ChatPermitOption) bool {
		return o.ID == p.Chosen && strings.HasPrefix(o.Kind, permitRejects)
	})
}

// permitRejects starts the kinds of option that reject: ACP has reject_once
// and reject_always.
const permitRejects = "reject_"

// withoutAsks is items as the conversation draws its permissions: only a denied
// one, in place of the call it was about, which never ran. A waiting one and
// its call are in the box over the composer, and an allowed one's call says it.
func withoutAsks(items []backend.ChatItem) []backend.ChatItem {
	hidden := map[int]bool{}
	for i, it := range items {
		if it.Kind != api.ItemPermission {
			continue
		}
		denied := permitDenied(it.Permission)
		hidden[i] = !denied
		if !denied && !permitWaits(it.Permission) {
			continue
		}
		for j := i - 1; j >= 0 && items[j].Turn == it.Turn; j-- {
			if !hidden[j] && asksAbout(it.Permission, items[j]) {
				hidden[j] = true
				break
			}
		}
	}
	if len(hidden) == 0 {
		return items
	}
	out := make([]backend.ChatItem, 0, len(items))
	for i, it := range items {
		if !hidden[i] {
			out = append(out, it)
		}
	}
	return out
}

// asksAbout is whether p asks about the call it: the ask carries the call's
// name and target, not its id, and a call that went well was another one.
func asksAbout(p *backend.ChatPermission, it backend.ChatItem) bool {
	return it.Tool != nil && it.Tool.State != api.ToolDone && it.Tool.Name == p.Tool.Name && it.Tool.Title == p.Tool.Title
}

// permitOption is p's option of the first of kinds it offers, "" for none.
func permitOption(p *backend.ChatPermission, kinds ...string) string {
	for _, k := range kinds {
		if i := slices.IndexFunc(p.Options, func(o api.ChatPermitOption) bool { return o.Kind == k }); i >= 0 {
			return p.Options[i].ID
		}
	}
	return ""
}

// chatSwitchBlock is why the GUI | TUI selector takes no click.
type chatSwitchBlock uint8

const (
	switchFree    chatSwitchBlock = iota
	switchWorking                 // the agent is in a turn
	switchPending                 // a switch is on its way
)

// chatWorking is whether session sv's agent is in a turn: a chat's turn in
// flight, or the status a terminal's hooks report.
func chatWorking(sv sessionView, running bool) bool {
	return running || spins(sv.status)
}

// chatSwitchState is whether sv gets the selector, and what keeps it from a
// click.
func chatSwitchState(offers bool, sv sessionView, running, switching bool) (shown bool, block chatSwitchBlock) {
	switch {
	case !offers:
		return false, switchFree
	case switching:
		return true, switchPending
	case chatWorking(sv, running):
		return true, switchWorking
	}
	return true, switchFree
}
