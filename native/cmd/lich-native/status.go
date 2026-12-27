package main

import (
	"errors"
	"slices"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// The states a card draws an indicator for. Every other reported state (the
// contract's "idle", lich's own "interrupted", one from a newer plugin) maps to
// statusNone, which clears the indicator rather than stranding a stale one.
const (
	statusNone       = ""
	statusBusy       = "busy"
	statusDone       = "done"
	statusWaiting    = "waiting"
	statusCompacting = "compacting"
)

// badgePriority picks a project's one badge: "waiting" blocks the user, "busy"
// and "compacting" are still running, "done" is the leftover.
var badgePriority = []string{statusWaiting, statusBusy, statusCompacting, statusDone}

type statusEvent = api.SessionStatus

// sessionTool is the tool a session's turn is running, in its harness's words.
type sessionTool struct {
	Name   string
	Detail string
}

// pendingStatus is one row of the notification queue.
type pendingStatus struct {
	ID     string
	Status string
}

// statusTurn is the change a ring plays: the status the session left,
// whether that was a finished turn still unread, and when it left it.
type statusTurn struct {
	from   string
	unread bool
	at     time.Time
}

// progress is how far the ring has redrawn at now, 1 at rest. A clock that
// jumped backwards reads as at rest, or the ring would wait on it.
func (t statusTurn) progress(now time.Time) float32 {
	elapsed := now.Sub(t.at)
	if t.at.IsZero() || elapsed < 0 {
		return 1
	}
	return treeEase(float32(elapsed) / float32(statusTurnDuration))
}

// statusTurnDuration is how long a ring takes to redraw in its new status.
const statusTurnDuration = 400 * time.Millisecond

type statusEntry struct {
	status string
	// turn is the last change a live report made, for the ring to play.
	turn statusTurn
	// reason leaves with "waiting": no other state carries one.
	reason string
	// since is stamped on the state's transition alone: the hook repeats a
	// state while a turn runs, and a session has been waiting since it started.
	since time.Time
	// seen only matters to "done", the one state that persists with nothing
	// running; busy and waiting stay live whether or not anyone looked.
	seen bool
	// dismissed is apart from seen because a dismissed "waiting" still blocks:
	// it leaves the queue but keeps drawing its card.
	dismissed bool
	// reported never goes back to false: idle and interrupted map to no status
	// yet still prove the provider reports at all.
	reported bool
	// heard is that /events delivered a report for the session: from then on the
	// stream is the truth, and a snapshot taken before it is older.
	heard bool
	tool  *sessionTool
	// words is nil until a screen or a notification needs the finished turn's.
	words *turnWords
	// program is that the last report came from the session's own program.
	program bool
	// acted is that the turn ran a step that is not reading (reads), from
	// that step until the turn ends: a channel's thread shows a seat's turn
	// only once it acted.
	acted bool
}

// statusStore keeps the last reported status of every session. It is not safe
// for concurrent use: the model guards it with its own mutex.
type statusStore struct {
	entries map[string]*statusEntry
	// order keeps the queue in first-seen order.
	order []string
}

func newStatusStore() *statusStore {
	return &statusStore{entries: map[string]*statusEntry{}}
}

func (s *statusStore) entryOf(id string) *statusEntry {
	e, ok := s.entries[id]
	if !ok {
		e = &statusEntry{}
		s.entries[id] = e
		s.order = append(s.order, id)
	}
	return e
}

// apply folds one /events message into the store at now. Events other than
// session-status are ignored. changed reports whether anything a card draws
// moved; a payload that does not decode or names no session is an error.
func (s *statusStore) apply(ev backend.Event, now time.Time) (changed bool, err error) {
	if ev.Name != api.SessionStatusEvent.Name {
		return false, nil
	}
	p, err := backend.Decode(ev, api.SessionStatusEvent)
	if err != nil {
		return false, err
	}
	if p.ID == "" {
		return false, errors.New(ev.Name + ": payload has no session id")
	}
	e := s.entryOf(p.ID)
	e.heard = true
	toolChanged := e.applyTool(p)
	return e.applyState(p, now) || toolChanged, nil
}

func (e *statusEntry) applyState(p statusEvent, now time.Time) bool {
	next := renderedStatus(p.State)
	reason := ""
	if next == statusWaiting {
		reason = p.Reason
	}
	first := !e.reported
	e.reported = true
	e.program = p.Program
	if next == statusDone || next == statusNone {
		e.acted = false
	}
	// A repeat state is no news unless its question changed: a second
	// permission prompt inside one turn repeats "waiting" with a new reason.
	if e.status == next && e.reason == reason {
		return first
	}
	if e.status != next {
		e.words = nil
		e.since = now
		// Busy and compacting draw the same ring.
		if !(spins(e.status) && spins(next)) {
			e.turn = statusTurn{from: e.status, unread: e.status == statusDone && !e.seen, at: now}
		}
	}
	e.status = next
	e.reason = reason
	e.seen = false
	e.dismissed = false
	return true
}

// applyTool reads every report, repeats included, since a repeat "busy" is
// what carries a new tool. Leaving "busy" clears it, never "idle" alone: Codex
// has no SessionEnd and would hold a dead tool name. A "busy" naming no tool is
// the PostToolUse gap between two tools and changes nothing.
func (e *statusEntry) applyTool(p statusEvent) bool {
	// A program's report replaces its record whole, so it has no gap.
	if p.State != statusBusy || (p.Tool == "" && p.Program) {
		changed := e.tool != nil
		e.tool = nil
		return changed
	}
	if p.Tool == "" {
		return false
	}
	next := sessionTool{Name: p.Tool, Detail: p.Detail}
	if e.tool != nil && *e.tool == next {
		return false
	}
	e.tool = &next
	e.acted = e.acted || !reads(next)
	return true
}

func renderedStatus(state string) string {
	switch state {
	case statusBusy, statusDone, statusWaiting, statusCompacting:
		return state
	}
	return statusNone
}

// status is the session's rendered state, statusNone when it has none.
func (s *statusStore) status(id string) string {
	if e, ok := s.entries[id]; ok {
		return e.status
	}
	return statusNone
}

func (s *statusStore) acted(id string) bool {
	e, ok := s.entries[id]
	return ok && e.acted
}

// turn is the last status change a live report made to the session.
func (s *statusStore) turn(id string) statusTurn {
	if e, ok := s.entries[id]; ok {
		return e.turn
	}
	return statusTurn{}
}

func spins(status string) bool { return status == statusBusy || status == statusCompacting }

// tool is what the session's turn is running, false when nothing.
func (s *statusStore) tool(id string) (sessionTool, bool) {
	e, ok := s.entries[id]
	if !ok || e.tool == nil {
		return sessionTool{}, false
	}
	return *e.tool, true
}

// reason is what a waiting session is blocked on, "" when unsaid.
func (s *statusStore) reason(id string) string {
	if e, ok := s.entries[id]; ok {
		return e.reason
	}
	return ""
}

// reported is whether the session ever reported a state, idle included.
func (s *statusStore) reported(id string) bool {
	e, ok := s.entries[id]
	return ok && e.reported
}

// unread is a finished turn nobody has looked at since.
func (s *statusStore) unread(id string) bool {
	e, ok := s.entries[id]
	return ok && e.status == statusDone && !e.seen
}

// age is how long the session has been in a live state at now. "done" has no
// age: nothing is accruing and its number would climb for hours. A clock that
// jumped backwards reads as zero.
func (s *statusStore) age(id string, now time.Time) (time.Duration, bool) {
	e, ok := s.entries[id]
	if !ok || !isRunning(e.status) {
		return 0, false
	}
	return max(0, now.Sub(e.since)), true
}

// idle is how long a finished turn has been over at now, false when the window
// never saw it end (a done turn restored from the database has no clock).
func (s *statusStore) idle(id string, now time.Time) (time.Duration, bool) {
	e, ok := s.entries[id]
	if !ok || e.status != statusDone || e.since.IsZero() {
		return 0, false
	}
	return max(0, now.Sub(e.since)), true
}

// markSeen records that the session's status was read. It answers true when
// that read a finished turn: the caller then takes down the backend's unread
// mark, the one edge only the window can see.
func (s *statusStore) markSeen(id string) bool {
	e, ok := s.entries[id]
	if !ok || e.seen {
		return false
	}
	e.seen = true
	return e.status == statusDone
}

// unsee makes a finished turn read as unread again: one held back until its
// routine run said it was news (botsStore.holdTurn).
func (s *statusStore) unsee(id string) {
	if e, ok := s.entries[id]; ok && e.status == statusDone {
		e.seen, e.dismissed = false, false
	}
}

// dismiss takes the session out of the queue until its next report.
// Dismissing a finished turn is reading it, so it answers as markSeen does.
func (s *statusStore) dismiss(id string) bool {
	e, ok := s.entries[id]
	if !ok {
		return false
	}
	e.dismissed = true
	return s.markSeen(id)
}

// restoreUnread seeds the sessions the database says hold an unread finished
// turn (store.Session.Unread). A session a report already spoke for is left
// alone: hydration lands after /events opens, so that report is newer.
func (s *statusStore) restoreUnread(ids []string) {
	for _, id := range ids {
		e := s.entryOf(id)
		if e.status != statusNone {
			continue
		}
		e.status = statusDone
		e.reported = true
		e.seen = false
		e.dismissed = false
	}
}

// hydrate seeds the sessions a snapshot of the backend's last reports says are
// mid-turn, for the reports /events dropped while no window was attached. A
// session the stream already spoke for is left alone: that report is newer. A
// finished turn is not seeded: whether it was read is the database's
// (restoreUnread), which the snapshot does not know.
func (s *statusStore) hydrate(states []backend.TurnState) {
	for _, ts := range states {
		if ts.State == "" {
			continue
		}
		e := s.entryOf(ts.ID)
		if e.heard {
			continue
		}
		e.reported = true
		next := renderedStatus(ts.State)
		if !isRunning(next) {
			continue
		}
		e.status = next
		e.words = nil
		e.reason = ""
		if next == statusWaiting {
			e.reason = ts.Reason
		}
		e.since = time.UnixMilli(ts.Since)
		e.seen = false
		e.dismissed = false
		e.tool = nil
		// The steps before the snapshot are unknown: a turn shown is better
		// than one that acted and stays hidden.
		e.acted = true
		if next == statusBusy && ts.Tool != "" {
			e.tool = &sessionTool{Name: ts.Tool, Detail: ts.Detail}
		}
	}
}

// exited ends the turn a process died in: it reports no end of its own, and
// the backend publishes only the exit. A finished turn stays, for it is still
// unread output of a process that is gone.
func (s *statusStore) exited(id string) bool {
	e, ok := s.entries[id]
	if !ok || !isRunning(e.status) {
		return false
	}
	e.status = statusNone
	e.reason = ""
	e.tool = nil
	e.acted = false
	return true
}

// forget drops every session of server ("" for the window's own backend).
func (s *statusStore) forget(server string) {
	forgetServer(s.entries, server)
	s.order = slices.DeleteFunc(s.order, func(id string) bool { return backend.ServerOf(id) == server })
}

// pending is the notification queue: sessions blocked waiting, or holding an
// unread finished turn, minus dismissed ones, in first-seen order.
func (s *statusStore) pending() []pendingStatus {
	var out []pendingStatus
	for _, id := range s.order {
		e := s.entries[id]
		if e.status != statusWaiting && e.status != statusDone {
			continue
		}
		if e.dismissed || (e.status == statusDone && e.seen) {
			continue
		}
		out = append(out, pendingStatus{ID: id, Status: e.status})
	}
	return out
}

// projectStatus reduces a project's sessions to the one status its tab badges,
// statusNone when there is nothing to say. A read "done" says nothing.
func (s *statusStore) projectStatus(ids []string) string {
	live := map[string]bool{}
	for _, id := range ids {
		e, ok := s.entries[id]
		if !ok || e.status == statusNone || (e.status == statusDone && e.seen) {
			continue
		}
		live[e.status] = true
	}
	for _, status := range badgePriority {
		if live[status] {
			return status
		}
	}
	return statusNone
}

// running returns the sessions among ids that still hold a turn, read or not.
func (s *statusStore) running(ids []string) []string {
	var out []string
	for _, id := range ids {
		if isRunning(s.status(id)) {
			out = append(out, id)
		}
	}
	return out
}

func isRunning(status string) bool {
	return status == statusBusy || status == statusWaiting || status == statusCompacting
}
