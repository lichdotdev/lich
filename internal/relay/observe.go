package relay

import (
	"log/slog"
	"slices"
	"sort"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
)

// Observe takes one session-state report from the hooks the provider already
// runs (docs/hooks/session-state.md). It exists for one case: a target that
// works through a relayed request and then answers somewhere lich cannot read —
// its provider's own peer channel, or simply out loud to the person watching.
// Nothing would ever close that ticket, and the sender would sit out the full
// wait learning nothing.
//
// A turn ending is only this request's turn when the target has been working
// since the request arrived. Every provider queues typed input, so a message
// handed to a busy session is answered a turn later; the ending of the turn
// already in progress is skipped rather than mistaken for an answer that never
// came. Getting that backwards would report "answered elsewhere" about a
// request the target had not read yet, which is worse than saying nothing.
func (s *Service) Observe(sessionID, state string) {
	// A compaction neither starts nor ends a turn, and a peer listing sessions
	// learns nothing from it the report after it will not say. Recorded, it would
	// overwrite the busy every errand check reads. All it leaves is the mark the
	// report closing it reads.
	if state == stateCompacting {
		s.mu.Lock()
		s.compacted[sessionID] = true
		s.mu.Unlock()
		return
	}
	// Asked outside the lock: the terminal reads it off the chat or the hook
	// report, and either may be the one reporting this state.
	background := state == stateDone && s.term.BackgroundWork(sessionID)
	var read map[string]bool
	switch state {
	case stateBusy:
		s.renewSaidBefore(sessionID)
	case stateDone:
		read = s.readQueued(sessionID)
	}
	s.mu.Lock()
	blocked := s.noteBlockLocked(sessionID, state)
	finished := s.finishedWorkerLocked(sessionID, state)
	resumed := s.takeResumeLocked(sessionID, state)
	s.recordState(sessionID, state)
	if state == stateBusy {
		s.seeNewsLocked(sessionID)
	}
	ended, notice, byTurn := s.endedErrands(sessionID, state, background, read)
	reminder := s.compactReminderLocked(sessionID)
	// A waiter still holding the line carries the news out through its own
	// select; an errand nobody is attending is stashed for the sender instead,
	// the way an answer would be. Without it the promise a pending result makes
	// — "news will arrive at your prompt" — is silently never kept.
	var quiet []endedErrand
	for _, e := range ended {
		if e.t.attended == 0 {
			s.stashLocked(e.id, e.t, StatusUnanswered, "")
			quiet = append(quiet, e)
		}
	}
	s.mu.Unlock()

	for _, e := range ended {
		s.clear(e.t)
		if s.events != nil {
			events.Send(s.events.Emit, api.RelayStalledEvent, StalledEvent{
				ID: e.t.fromID, TargetID: e.t.targetID, Target: e.t.target,
			})
		}
	}
	for _, e := range quiet {
		s.announceInbox(e.t.fromID)
	}
	// Both deliveries run off the reporter's goroutine: a chat's delivery waits
	// on its turn starting, and the reporter may be the keyboard of every card.
	if notice != "" {
		go s.deliverNotice(sessionID, notice)
	}
	if reminder != "" {
		go s.deliverNotice(sessionID, reminder)
	}
	for _, e := range blocked {
		go func() {
			request := waitingRequest(s.lang(), s.term.Status(e.t.targetID))
			s.deliverNotice(e.t.fromID, waitingEnvelope(e.t, e.id, request).String())
		}()
	}
	if byTurn != nil {
		go s.answerByTurn(sessionID, *byTurn)
	}
	if finished {
		go s.finishWorker(sessionID)
	}
	if resumed {
		go s.dropResume(sessionID)
	}
	// This session as a sender: its turn ending frees its prompt, which is what
	// a nudge held back during the turn was waiting for. A turn stopped with Esc
	// or Ctrl-C frees it just the same, and is how a wait for results is usually
	// abandoned, so it flushes too.
	if state == stateDone || state == stateInterrupted {
		s.mu.Lock()
		delete(s.turnTools, sessionID)
		s.mu.Unlock()
		go s.flushNudge(sessionID)
	}
}

// noteBlockLocked reads one report for what it says about subagent errands
// worked at sessionID: a waiting mid-turn is a block their senders hear about
// once, and a busy or done ends it. Called under s.mu, before recordState.
func (s *Service) noteBlockLocked(sessionID, state string) []endedErrand {
	switch state {
	case stateWaiting:
		return s.blockedSendersLocked(sessionID)
	case stateBusy, stateDone, stateInterrupted:
		s.unblockLocked(sessionID)
	}
	return nil
}

func (s *Service) deliverNotice(sessionID, notice string) {
	if err := s.deliver(sessionID, notice); err != nil {
		slog.Warn("relay: ticket request not delivered", "session", sessionID, "err", err)
	}
}

// endedErrand is a ticket a state report closed, with the id it was filed under.
type endedErrand struct {
	id string
	t  *ticket
}

// recordState files one report into the turn map and the roster. Called with
// s.mu held.
func (s *Service) recordState(sessionID, state string) {
	// waiting keeps the previous state on record. Mid-turn it means a permission
	// prompt — the turn is still open, and a delivery now queues behind it, so it
	// has to keep reading as busy: read as idle it would arm the receipt check
	// against a target that cannot pick anything up until a human answers, and
	// the errand would be reported unread with its message still queued. After
	// done it is the provider's "your turn" nudge, and done is what must survive.
	// idle is SessionEnd: an ended session reports nothing more, and keeping a
	// row for it would grow the map by one dead entry per session for the life
	// of the process — absent reads as "not working", which is what idle means.
	switch state {
	case stateWaiting:
	case stateIdle:
		delete(s.state, sessionID)
	default:
		s.state[sessionID] = state
	}
	// The roster publishes the report itself rather than the turn state above:
	// waiting is exactly what a caller has to see, and idle drops the row for
	// the same reason it does there — an ended session reports nothing more.
	switch {
	case state == stateIdle:
		delete(s.reported, sessionID)
	case state == stateWaiting && s.state[sessionID] != stateBusy:
		// Except when that waiting is not a block at all. One Notification
		// means both "I need a permission decision" and "I have been sitting at
		// my prompt" (docs/hooks/session-state.md, and internal/terminal's
		// turnLog, which keeps the card honest about the same pair). Only the
		// first is a session a caller must not send work into; the second is
		// the most available a session ever is, and publishing it as waiting
		// tells every peer to hold off. The turn state above is what tells them
		// apart, and it is left standing here.
	default:
		s.reported[sessionID] = state
	}

}

// SessionExited drops what the session's last process reported, once lich
// has reaped it: a process that dies mid-turn never sends the SessionEnd
// (idle) that would, so its busy outlived it, and the same id respawned read
// as busy to every delivery and in every roster until its own process ended a
// turn. The terminal calls it for a process that ended on its own
// (terminal.SetSessionExited); a close goes through SessionClosed.
func (s *Service) SessionExited(sessionID string) {
	s.mu.Lock()
	s.forgetStateLocked(sessionID)
	s.mu.Unlock()
}

// forgetStateLocked removes a session from the turn map and the roster, as an
// idle report does. Called with s.mu held.
func (s *Service) forgetStateLocked(sessionID string) {
	delete(s.state, sessionID)
	delete(s.reported, sessionID)
	delete(s.compacted, sessionID)
	delete(s.turnTools, sessionID)
	s.dropStreaksLocked(sessionID, sessionPair{})
}

// compactReminderLocked is the note typed back at a session whose compaction
// the report being read closes, listing the errands it still owes an answer.
// Each task reached it as a turn of its conversation, and the summary may have
// folded the ticket away: with two open, an answer that names none is refused
// (errandOfLocked), so a worker that lost them can answer neither. Empty when
// there was no compaction or nothing is owed. Called under s.mu, after
// endedErrands, so an errand that report ended is not listed.
//
// An errand its worker answers by finishing its turn is left out: it is
// answered by the worker's last message, never by a ticket. That is every
// errand at a chat, whose driver always reads the last message.
func (s *Service) compactReminderLocked(sessionID string) string {
	if !s.compacted[sessionID] {
		return ""
	}
	delete(s.compacted, sessionID)
	var owed []string
	for id, t := range s.tickets {
		if t.targetID == sessionID && t.submitted && !t.turnAnswers {
			owed = append(owed, id)
		}
	}
	if len(owed) == 0 {
		return ""
	}
	sort.Slice(owed, func(i, j int) bool {
		return s.tickets[owed[i]].deliverySeq < s.tickets[owed[j]].deliverySeq
	})
	return compactReminder(s.lang(), len(owed), openErrands(s.tickets, owed))
}

// endedErrands takes every ticket the report ends off the table and closes its
// stall channel, for Observe to announce outside the lock. Called with s.mu
// held.
//
// It returns two more things: the notice asking the worker to name a ticket,
// for Observe to type outside the lock, after a turn that could have been
// either of two errands or one that left an earlier errand open; and for a turn
// that was the one errand its worker answers by finishing its turn, that errand,
// left open for answerByTurn to read the answer of. background is whether the
// turn ended with work of its own still running in the background, read what
// readQueued found (turnCandidates).
func (s *Service) endedErrands(sessionID, state string, background bool, read map[string]bool) ([]endedErrand, string, *endedErrand) {
	var ended []endedErrand
	var byTurn *endedErrand
	notice := ""
	switch state {
	case stateBusy:
		for _, t := range s.tickets {
			// A ticket whose message is still held back by the target's setup
			// has nothing in that PTY yet; whatever runs there is not about it.
			if t.targetID == sessionID && !t.delivered.IsZero() {
				t.sawBusy = true
			}
		}
	case stateIdle:
		// SessionEnd needs no turn to have run: the CLI has left the PTY and
		// nothing there can answer anymore. A ticket still queued is left for
		// awaitReady, which sees the session die and reports it undelivered —
		// a different thing to be told, and its own message to be told it in.
		for id, t := range s.tickets {
			if t.targetID == sessionID && !t.delivered.IsZero() {
				delete(s.tickets, id)
				close(t.stalled)
				ended = append(ended, endedErrand{id, t})
			}
		}
	case stateDone:
		candidates, left := s.turnCandidates(sessionID, background, read)
		// Worded before the tickets go, because it is read off them — and only
		// where the turn could have been either: with one candidate there is
		// nothing to pick between.
		if len(candidates) > 1 {
			notice = pickTicketNudge(s.lang(), len(candidates), namedErrands(s.tickets, candidates))
		}
		if reminder := s.leftOpenLocked(left); reminder != "" {
			notice = strings.TrimSpace(notice + "\n\n" + reminder)
		}
		if len(candidates) == 1 && s.tickets[candidates[0]].turnAnswers {
			byTurn = &endedErrand{candidates[0], s.tickets[candidates[0]]}
			candidates = nil
		}
		// What the ending says is the same thing about every errand it could
		// have been — the target finished a turn and did not answer this one —
		// and that is true of each of them whichever one it worked on. So they
		// all take the path a single one takes: no sender hears anything the
		// others could not also have been told. Naming which one that turn *was*
		// is the part nothing here can do, and the notice above is what asks the
		// worker for it.
		for _, id := range candidates {
			t := s.tickets[id]
			delete(s.tickets, id)
			close(t.stalled)
			s.lapseLocked(id, t, StatusUnanswered)
			ended = append(ended, endedErrand{id, t})
		}
	}
	return ended, notice, byTurn
}

// readQueued is what lich can tell of the messages still queued at a session in
// its terminal: whether the agent has read each errand's, by ticket, with an
// errand it cannot tell about left out. A chat says so itself (ticket.began).
// Called outside s.mu: it reads the provider's record of the conversation.
func (s *Service) readQueued(sessionID string) map[string]bool {
	s.mu.Lock()
	var queued []string
	for id, t := range s.tickets {
		if t.targetID == sessionID && t.queued && !t.begun && t.began == nil {
			queued = append(queued, id)
		}
	}
	s.mu.Unlock()
	read := make(map[string]bool, len(queued))
	for _, id := range queued {
		if took, known := s.term.Took(sessionID, ticketMark(id)); known {
			read[id] = took
		}
	}
	return read
}

// renewSaidBefore takes a session's final message again, as a turn starts, for
// the errands queued at its terminal: the turn before them wrote one after they
// were handed over, and read back at their own turn's end, before the transcript
// holds the new words, it would pass for their answer.
func (s *Service) renewSaidBefore(sessionID string) {
	waiting := func(t *ticket) bool {
		return t.targetID == sessionID && t.queued && t.turnAnswers && !t.begun && t.began == nil
	}
	s.mu.Lock()
	renew := false
	for _, t := range s.tickets {
		renew = renew || waiting(t) && s.state[sessionID] != stateBusy
	}
	s.mu.Unlock()
	if !renew {
		return
	}
	said, _ := s.term.FinalMessage(sessionID)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.tickets {
		if waiting(t) {
			t.saidBefore = said
		}
	}
}

// leftOpenLocked asks the worker, once per errand, for the ones a turn of
// another errand's left open. Their turn ended earlier on work or an outcome it
// waited for, which may have come back inside the turn that just ended, so no
// turn of their own may ever follow: the one this notice starts is it. Called
// under s.mu.
func (s *Service) leftOpenLocked(left []string) string {
	left = slices.DeleteFunc(left, func(id string) bool { return s.tickets[id].askedFor })
	if len(left) == 0 {
		return ""
	}
	for _, id := range left {
		s.tickets[id].askedFor = true
	}
	return leftOpenNudge(s.lang(), openErrands(s.tickets, left))
}

// turnCandidates is every errand of a target's the turn that just ended could
// have been, oldest delivery first, and the errands of earlier turns it left
// open. A turn answers for at most one errand: two messages delivered to one
// session mostly run as two turns, and a single done closing both would report
// "answered elsewhere" about a request the target had not read yet.
//
// Which errand a turn read is known where the chat says its turn started or
// the provider's conversation holds the message (begins). That holds whether
// the provider runs its queue one message a turn or joins it into the turn
// running, and whatever the person typed there runs in between. An errand first
// read in this turn is this turn's, over one an earlier turn left waiting.
//
// One candidate is that turn's errand and nothing else's. Two are a turn
// nothing here can attribute — the target's screen is the only place that says
// which task it worked on, and reading it is the one thing this feature does
// not do — so the caller closes neither and asks the worker to name the ticket
// instead. Picking the oldest, which this used to do, closed a stranger's
// errand on a guess and told its sender the work was over.
//
// A message delivered mid-turn is not a candidate for that turn's end: the turn
// was already running, so its ending says nothing about the task pasted into
// it. That is what skipTurns counts where nothing says what the agent has read,
// and it is why the case a second task arrives inside the first's turn is
// attributable rather than ambiguous.
//
// A turn the target ended awaiting an outcome of its own (awaitsOutcomeLocked)
// has no candidate either, nor one it ended with background work still running:
// a command or a subagent of the provider's own. Its words are the interim
// ones ("the gate is running"), and the turn its work's end starts is the one
// that answers (docs/hooks/notification.md, Which errands use it).
//
// Called under s.mu. It consumes the skip counts and clears the busy marks, so
// one turn ending is read exactly once and the next starts clean.
func (s *Service) turnCandidates(sessionID string, background bool, read map[string]bool) (candidates, left []string) {
	for id, t := range s.tickets {
		if t.targetID != sessionID || t.delivered.IsZero() {
			continue
		}
		took, known := read[id]
		switch {
		case t.begun && t.sawBusy:
			left = append(left, id)
		case !t.begun && t.begins(took, known):
			t.begun = true
			candidates = append(candidates, id)
		}
		t.sawBusy = false
	}
	// A target awaiting an outcome of its own ended this turn to wait for it, a
	// subagent of its own in the background: the outcome reaching its prompt
	// resumes it, and that turn is the one that answers.
	if background || s.awaitsOutcomeLocked(sessionID) {
		return nil, nil
	}
	if len(candidates) == 0 {
		candidates, left = left, nil
	}
	for _, ids := range [][]string{candidates, left} {
		sort.Slice(ids, func(i, j int) bool {
			return s.tickets[ids[i]].deliverySeq < s.tickets[ids[j]].deliverySeq
		})
	}
	return candidates, left
}

// begins is whether the turn that just ended is the first to have read this
// errand's message. took and known are readQueued's answer for it. Called under
// s.mu, once per turn's end: it spends the skip count.
func (t *ticket) begins(took, known bool) bool {
	skipped := t.skipTurns > 0
	if skipped {
		t.skipTurns--
	}
	if t.began != nil {
		select {
		case <-t.began:
			return true
		default:
			return false
		}
	}
	if known {
		return took
	}
	return !skipped && t.sawBusy
}

// announce raises or clears one session's mark. Called outside s.mu on every
// path: Emit blocks on a stalled /events client, and holding the relay's lock
// across it would stall every other errand behind one unread window.
func (s *Service) announce(sessionID, peer, direction, ticketID string) {
	if s.events == nil || sessionID == "" {
		return
	}
	events.Send(s.events.Emit, api.SessionRelayEvent, RelayEvent{
		ID: sessionID, Peer: peer, Direction: direction, Ticket: ticketID,
	})
}

// clear takes down both ends' marks for a ticket that is over.
func (s *Service) clear(t *ticket) {
	s.announce(t.targetID, "", "", "")
	s.announce(t.fromID, "", "", "")
}

func (s *Service) clearAll(tickets []*ticket) {
	for _, t := range tickets {
		s.clear(t)
	}
}
