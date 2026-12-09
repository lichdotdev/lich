package terminal

import (
	"strings"
	"sync"
	"time"
)

type progRecord struct {
	progReport
	seq uint64
}

type programStatus struct {
	mu   sync.Mutex
	recs map[string]progRecord
	seq  uint64
	// hooked is whether an agent's hooks are reporting the session's state. A
	// hook outranks a program: while one is, the records are kept and the card
	// is the hook's — except when allowBlocked is set (for a provider whose
	// hooks never emit waiting, like Antigravity, while its CLI emits OSC 7501
	// blocked/working alongside hooks).
	hooked       bool
	allowBlocked bool
	blocked      bool
	// shown is the last event published from the records, zero before the
	// first and after a hook took the card over.
	shown statusEvent
	// order is held across deciding and publishing, by the records and by a
	// hook's report, so what the window hears is in the order it was decided.
	order sync.Mutex
	// dirty and running are the single publisher's: a change to publish, and
	// whether a goroutine is on it.
	dirty, running bool
	// unreadWindow is when the current count of unread writes began.
	unreadWindow time.Time
	unreadWrites int
	unreadKnown  bool
	unreadLast   bool
}

// kick marks the records as changed and reports whether the caller is the one
// to start the publisher.
func (p *programStatus) kick() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.dirty = true
	if p.running {
		return false
	}
	p.running = true
	return true
}

// take reports whether there is a change to publish, and retires the
// publisher when there is none.
func (p *programStatus) take() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.dirty {
		p.running = false
		return false
	}
	p.dirty = false
	return true
}

// unreadAllowed reports whether a change of the unread mark to want may be
// written now. Writing the same value twice is not a change.
func (p *programStatus) unreadAllowed(want bool, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.unreadKnown && p.unreadLast == want {
		return false
	}
	if now.Sub(p.unreadWindow) >= progUnreadWindow {
		p.unreadWindow, p.unreadWrites = now, 0
	}
	if p.unreadWrites >= progUnreadBurst {
		return false
	}
	p.unreadWrites++
	p.unreadKnown, p.unreadLast = true, want
	return true
}

// progReplies is the query answers pending for one session, one per terminator
// because answering twice says nothing more. The zero value is ready to use.
type progReplies struct {
	mu               sync.Mutex
	st, bel, running bool
}

// ask files one query and reports whether the caller is the one to start the
// writer.
func (r *progReplies) ask(bel bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if bel {
		r.bel = true
	} else {
		r.st = true
	}
	if r.running {
		return false
	}
	r.running = true
	return true
}

// next is the next answer to write, and retires the writer when there is none.
func (r *progReplies) next() (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.st:
		r.st = false
		return progQueryReply + "\x1b\\", true
	case r.bel:
		r.bel = false
		return progQueryReply + "\a", true
	}
	r.running = false
	return "", false
}

func (p *programStatus) apply(r progReport) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if r.state == progClear {
		p.dropLocked(func(rec progRecord) bool {
			return r.id == "" || rec.id == r.id || strings.HasPrefix(rec.id, r.id+"/")
		})
		return
	}
	if p.recs == nil {
		p.recs = make(map[string]progRecord)
	}
	if _, ok := p.recs[r.id]; !ok && len(p.recs) >= progMaxRecords {
		p.evictLocked()
	}
	p.seq++
	p.recs[r.id] = progRecord{progReport: r, seq: p.seq}
}

// promptStarted is the shell starting a prompt: the program that reported
// working, blocked or idle has returned to it, and so has an agent CLI whose
// hooks held the card, most of which never report the session ended. done and
// error stay for the person to read.
func (p *programStatus) promptStarted() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	released := p.hooked
	p.hooked = false
	dropped := p.dropLocked(func(rec progRecord) bool {
		return rec.state == progWorking || rec.state == progBlocked || rec.state == progIdle
	})
	return dropped || released
}

func (p *programStatus) typed() bool {
	return p.drop(func(rec progRecord) bool { return rec.state == progDone || rec.state == progError })
}

func (p *programStatus) reset() bool {
	return p.drop(func(progRecord) bool { return true })
}

func (p *programStatus) drop(match func(progRecord) bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.dropLocked(match)
}

func (p *programStatus) dropLocked(match func(progRecord) bool) bool {
	changed := false
	for k, rec := range p.recs {
		if match(rec) {
			delete(p.recs, k)
			changed = true
		}
	}
	return changed
}

func (p *programStatus) evictLocked() {
	oldest, found := progRecord{}, false
	for _, rec := range p.recs {
		if !found || rec.seq < oldest.seq {
			oldest, found = rec, true
		}
	}
	delete(p.recs, oldest.id)
}

// setAllowBlocked lets OSC 7501 blocked/working surface even while hooks hold
// the card, for providers whose hooks never emit waiting (Antigravity).
func (p *programStatus) setAllowBlocked(allow bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.allowBlocked = allow
}

// setHooked records whether a hook speaks for the session. Taking the card
// over forgets what the records last published, so they are told again once
// the hook has gone.
func (p *programStatus) setHooked(hooked bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.hooked = hooked
	if hooked {
		p.blocked = false
		p.shown = statusEvent{}
	}
}

func (p *programStatus) next(id string) (statusEvent, bool) {
	ev, ok, _ := p.nextForTurn(id, true)
	return ev, ok
}

// nextForTurn decides the next status event to publish from OSC 7501 records,
// returning hooked=true when the report supplements an active hook (allowing
// blocked/working inside an open turn without letting OSC 7501 overwrite done).
func (p *programStatus) nextForTurn(id string, turnOpen bool) (statusEvent, bool, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hooked {
		if !p.allowBlocked {
			return statusEvent{}, false, false
		}
		ev, ok := p.nextHookedBlockedLocked(id, turnOpen)
		return ev, ok, true
	}
	var ev statusEvent
	if best, ok := p.summaryLocked(); ok {
		ev = best.event(id)
	} else if p.shown.State != "" {
		ev = statusEvent{ID: id, State: statusIdle}
	}
	if ev.State == "" || ev == p.shown {
		return statusEvent{}, false, false
	}
	p.shown = ev
	return ev, true, false
}

func (p *programStatus) nextHookedBlockedLocked(id string, turnOpen bool) (statusEvent, bool) {
	best, ok := p.summaryLocked()
	if ok && best.state == progBlocked {
		if !turnOpen {
			return statusEvent{}, false
		}
		ev := best.event(id)
		if ev == p.shown {
			return statusEvent{}, false
		}
		p.blocked = true
		p.shown = ev
		return ev, true
	}
	if !p.blocked {
		return statusEvent{}, false
	}
	p.blocked = false
	p.shown = statusEvent{}
	if !turnOpen {
		return statusEvent{}, false
	}
	if ok && best.state == progWorking {
		return best.event(id), true
	}
	return statusEvent{ID: id, State: statusBusy}, true
}

// progUrgency orders states for the one record a card shows. working comes
// before done and error, which outlive a prompt: one part finished while
// another still runs is a session still running, and the card reads an error
// as a finished turn.
var progUrgency = map[string]int{progBlocked: 5, progWorking: 4, progError: 3, progDone: 2, progIdle: 1}

func (p *programStatus) summaryLocked() (progRecord, bool) {
	var best progRecord
	found := false
	for _, rec := range p.recs {
		if !found || progOutranks(rec, best) {
			best, found = rec, true
		}
	}
	for id := best.id; found && best.app == "" && id != ""; {
		id = id[:max(strings.LastIndexByte(id, '/'), 0)]
		best.app = p.recs[id].app
	}
	return best, found
}

func progOutranks(a, b progRecord) bool {
	ua, ub := progUrgency[a.state], progUrgency[b.state]
	switch {
	case ua != ub:
		return ua > ub
	case b.id == "":
		return false
	case a.id == "":
		return true
	}
	return a.seq > b.seq
}

// event is the record in the words of the session-status contract
// (docs/hooks/session-state.md), whose fields it is capped the same way as.
// The card has no error state: an error is a finished turn, which is the mark
// that asks the person to look.
func (r progReport) event(id string) statusEvent {
	label := r.app
	if label == "" {
		label = r.title
	}
	switch r.state {
	case progWorking:
		tool, detail := label, r.msg
		if tool == "" {
			tool, detail = r.msg, ""
		}
		return statusEvent{ID: id, State: statusBusy, Tool: clampRunes(tool, hookTextLimit), Detail: clampRunes(detail, hookTextLimit)}
	case progBlocked:
		reason := r.msg
		if reason == "" {
			reason = r.title
		}
		return statusEvent{ID: id, State: statusWaiting, Reason: clampRunes(reason, hookTextLimit)}
	case progDone, progError:
		return statusEvent{ID: id, State: statusDone}
	}
	return statusEvent{ID: id, State: statusIdle}
}
