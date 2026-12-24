package bots

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/store"
	"github.com/lichdotdev/lich/internal/terminal"
)

// Session states the hooks report (docs/hooks/session-state.md).
const (
	stateBusy        = "busy"
	stateDone        = "done"
	stateWaiting     = "waiting"
	stateInterrupted = "interrupted"
)

// The files a bot keeps in its home folder.
const (
	instructionsFile = "INSTRUCTIONS.md"
	memoryFile       = "MEMORY.md"
	// noteCeiling is the bytes a memory or channel file may hold before a wake
	// asks its bot to prune it. Every wake has the bot read them, so they stay
	// under the wakeBudget of thread they frame.
	noteCeiling = 6000
)

// ToolQuiet is the MCP tool a routine's turn calls to end without news.
const ToolQuiet = "routine_quiet"

// run is a routine run in flight: delivered, its turn not over yet.
type run struct {
	id      int64
	routine store.StoredRoutine
	// bot is the bot the run is for; the runs map keys it by the session it
	// was delivered to, the bot's own or its routine's (routineChat).
	bot     string
	started time.Time
	held    heldTime
	// busy is whether the session started working after the delivery: the
	// first done before it ends the turn already running, not this one.
	busy  bool
	quiet bool
	// told is whether the person was notified that the turn waits on them,
	// which happens once a run.
	told bool
}

// heldTime is the time a turn spent stopped on the person, which maxRunLength
// does not count: since is when the stop it is in began, zero for none.
type heldTime struct {
	since time.Time
	total time.Duration
}

func (h *heldTime) waiting() bool { return !h.since.IsZero() }

func (h *heldTime) stop(now time.Time) {
	if !h.waiting() {
		h.since = now
	}
}

func (h *heldTime) resume(now time.Time) {
	if h.waiting() {
		h.total += now.Sub(h.since)
		h.since = time.Time{}
	}
}

// worked is how long a turn begun at started has run, its stops left out.
func (h *heldTime) worked(started, now time.Time) time.Duration {
	if h.waiting() {
		now = h.since
	}
	return now.Sub(started) - h.total
}

// tick looks at every routine once, after erasing the variables of the bots gone
// since the last.
func (s *Service) tick() {
	s.sweepEnv()
	routines, err := s.store.Routines()
	if err != nil {
		slog.Warn("bots: read routines", "err", err)
		return
	}
	now := s.now()
	s.resumeUnanswerable(now)
	s.endStaleRuns(now)
	s.endStaleWakes(now)
	s.stopIdleSeats(now)
	s.chaseWaits(now)
	for _, r := range routines {
		s.consider(r, now)
	}
	s.noteSpend(now)
}

// resumeUnanswerable counts time again for a turn waiting in a session with no
// process, where nobody can answer it any more.
func (s *Service) resumeUnanswerable(now time.Time) {
	s.mu.Lock()
	waiting := map[string]*heldTime{}
	for id, r := range s.runs {
		if r.held.waiting() {
			waiting[id] = &r.held
		}
	}
	for _, w := range s.wakes {
		if w.held.waiting() {
			waiting[w.seat] = &w.held
		}
	}
	s.mu.Unlock()
	for id, held := range waiting {
		if s.reachable(id) {
			continue
		}
		s.mu.Lock()
		held.resume(now)
		s.mu.Unlock()
	}
}

func (s *Service) endStaleRuns(now time.Time) {
	s.mu.Lock()
	var stale []string
	for id, r := range s.runs {
		if r.held.worked(r.started, now) > maxRunLength {
			stale = append(stale, id)
		}
	}
	ended := map[string]*run{}
	for _, id := range stale {
		ended[id] = s.runs[id]
		delete(s.runs, id)
	}
	s.mu.Unlock()
	for id, r := range ended {
		if err := s.store.EndRun(r.id, now.Unix(), api.RunFailed, "turn end never reported"); err != nil {
			slog.Warn("bots: end a stale run", "err", err)
		}
		s.emitRun(api.RoutineRun{ID: r.id, RoutineID: r.routine.ID, RoutineName: r.routine.Name, SessionID: r.bot, Chat: id,
			Started: r.started.Unix(), Ended: now.Unix(), Outcome: api.RunFailed, Summary: "turn end never reported"})
		s.countFailure(r.bot, 0)
	}
}

// stillOn is routine id as the store has it now, false once it is off or gone:
// a check or a look at the forge holds the sweep long enough for the person to
// switch it off meanwhile.
func (s *Service) stillOn(id string) (store.StoredRoutine, bool) {
	r, ok, err := s.store.Routine(id)
	if err != nil {
		slog.Warn("bots: read routine", "routine", id, "err", err)
	}
	return r, ok && err == nil && !r.Off
}

// consider runs r if an occurrence of it came due and its session can take it.
func (s *Service) consider(r store.StoredRoutine, now time.Time) {
	r, on := s.stillOn(r.ID)
	if !on {
		return
	}
	since := time.Unix(max(r.LastDue, r.Anchor), 0)
	due, ok := latest(r.Routine, time.Unix(r.Anchor, 0), since, now)
	if !ok {
		return
	}
	bot, isBot, err := s.store.Bot(r.SessionID)
	if err != nil || !isBot {
		return
	}
	if bot.PausedUntil > now.Unix() {
		// A paused bot does not catch up on what it missed when it resumes.
		s.handled(r, due)
		return
	}
	// A session with no process (its project closed, lich just started) keeps
	// the occurrence: it runs once when the session is back.
	if !s.reachable(r.SessionID) {
		return
	}
	if r.Event != "" {
		s.considerEvent(r, bot, due, now)
		return
	}
	if !s.freeFor(r) {
		s.wait(r, due, now)
		return
	}
	if s.overLimit(bot, now) {
		s.handled(r, due)
		return
	}
	s.mu.Lock()
	delete(s.pending, r.ID)
	s.mu.Unlock()
	s.handled(r, due)
	res := s.checked(r)
	if _, on := s.stillOn(r.ID); on {
		s.startChecked(r, res, due, now)
	}
}

// free is whether a session can take a routine now: no run of its own in
// flight and a prompt that takes a message.
func (s *Service) free(sessionID string) bool {
	s.mu.Lock()
	_, running := s.runs[sessionID]
	s.mu.Unlock()
	if running {
		return false
	}
	ok, err := s.relay.Deliverable(sessionID)
	return err == nil && ok
}

// freeFor is whether r can run now in the session it runs in. A routine's own
// session not running yet is free: delivering opens or restarts it.
func (s *Service) freeFor(r store.StoredRoutine) bool {
	chat := r.SessionID
	if ownChat(r.Routine) {
		chat = r.Seat
	}
	return chat == "" || (chat != r.SessionID && !s.reachable(chat)) || s.free(chat)
}

// wait holds an occurrence for a busy session. One the next occurrence
// overtook is skipped, so a session busy all afternoon does not get a backlog.
func (s *Service) wait(r store.StoredRoutine, due time.Time, now time.Time) {
	s.mu.Lock()
	held, ok := s.pending[r.ID]
	s.pending[r.ID] = due.Unix()
	s.mu.Unlock()
	if !ok || held >= due.Unix() {
		return
	}
	s.record(r, now, api.RunSkipped, "")
	s.handled(r, time.Unix(held, 0))
}

func (s *Service) handled(r store.StoredRoutine, due time.Time) {
	if err := s.store.SetRoutineDue(r.ID, due.Unix()); err != nil {
		slog.Warn("bots: record routine due", "routine", r.Name, "err", err)
	}
}

// overLimit pauses a bot that already started its daily limit of runs, or
// spent its daily limit, until the next local midnight.
func (s *Service) overLimit(bot api.Bot, now time.Time) bool {
	day := startOfDay(now)
	n, err := s.store.RunsSince(bot.SessionID, day.Unix())
	if err == nil && n >= bot.DailyLimit {
		s.pauseForToday(bot.SessionID, day, api.PausedLimit, fmt.Sprintf("daily limit of %d routine runs reached", bot.DailyLimit))
		return true
	}
	return s.pauseOverSpend(bot.SessionID, now)
}

func (s *Service) pauseForToday(bot string, day time.Time, reason, why string) {
	if err := s.store.SetBotPause(bot, day.AddDate(0, 0, 1).Unix(), reason); err != nil {
		slog.Warn("bots: pause bot", "err", err)
	}
	s.tell(bot, why)
	s.emitBots()
}

// checked is what r's check says, that it runs when it has none.
func (s *Service) checked(r store.StoredRoutine) checkResult {
	if r.Check == "" {
		return checkResult{verdict: checkWake}
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	return s.check(ctx, s.sessionDir(r.SessionID), r.Check)
}

// startChecked hands r's prompt to the session, as its check res allows.
func (s *Service) startChecked(r store.StoredRoutine, res checkResult, due, now time.Time) {
	switch res.verdict {
	case checkQuiet:
		s.record(r, now, api.RunSkipped, res.output)
		return
	case checkFailed:
		s.fail(r, now, res.output)
		return
	}
	body := []relay.Element{{Tag: "prompt", Text: r.Prompt}}
	if res.output != "" {
		body = append(body, relay.Element{Tag: "check", Text: res.output})
	}
	s.deliverRun(r, s.routineSummary(r, due, now), now, body)
}

// deliverRun hands a routine's notice to its session and starts its run; it
// reports whether the session took it.
func (s *Service) deliverRun(r store.StoredRoutine, summary string, now time.Time, body []relay.Element) bool {
	chat, err := s.routineChat(r)
	if err != nil {
		s.fail(r, now, err.Error())
		return false
	}
	text := relay.RoutineNotice(r.Name, summary, body...)
	if err := s.relay.Deliver(chat, text, nil); err != nil {
		s.fail(r, now, err.Error())
		return false
	}
	rr := api.RoutineRun{RoutineID: r.ID, RoutineName: r.Name, SessionID: r.SessionID, Chat: chat,
		Model: s.store.SessionModel(chat), Effort: s.store.SessionEffort(chat), Started: now.Unix(), Outcome: api.RunRunning}
	id, err := s.store.StartRun(rr)
	if err != nil {
		slog.Warn("bots: record routine run", "err", err)
		return true
	}
	rr.ID = id
	s.mu.Lock()
	s.runs[chat] = &run{id: id, routine: r, started: now, bot: r.SessionID}
	s.mu.Unlock()
	s.emitRun(rr)
	return true
}

func (s *Service) routineSummary(r store.StoredRoutine, due, now time.Time) string {
	bot, _, _ := s.store.Bot(r.SessionID)
	dir := s.homeOf(r.SessionID)
	lang := s.relay.Lang()
	summary := fmt.Sprintf(prompt.For(lang).RoutineNotice, r.Name, bot.Role,
		filepath.Join(dir, instructionsFile), filepath.Join(dir, memoryFile), ToolQuiet, api.QuietMarker) + " " + conductNote(lang) + " " + s.envNote(r.SessionID, lang) + skillsNote(dir, lang) +
		overCeiling(lang, filepath.Join(dir, memoryFile))
	if late := relay.LateNotice(lang, due.Unix(), now.Unix()); late != "" {
		summary += " " + late
	}
	return summary
}

// record writes a run that ended where it started: skipped, or failed before
// it reached the session.
func (s *Service) record(r store.StoredRoutine, now time.Time, outcome, summary string) {
	rr := api.RoutineRun{RoutineID: r.ID, RoutineName: r.Name, SessionID: r.SessionID,
		Started: now.Unix(), Ended: now.Unix(), Outcome: outcome, Summary: clip(summary)}
	id, err := s.store.StartRun(rr)
	if err != nil {
		slog.Warn("bots: record routine run", "err", err)
		return
	}
	rr.ID = id
	s.emitRun(rr)
}

// fail records a failed run and counts it; failureLimit in a row pause the bot.
func (s *Service) fail(r store.StoredRoutine, now time.Time, why string) {
	s.record(r, now, api.RunFailed, why)
	s.countFailure(r.SessionID, 0)
	s.tellFailed(r.SessionID, r.Name, why)
}

func (s *Service) tellFailed(bot, routine, why string) {
	text := fmt.Sprintf("routine %q failed", routine)
	if why != "" {
		text += ": " + clipTo(firstLine(why), tellLimit)
	}
	s.tell(bot, text)
}

// countFailure counts a failed run of bot sessionID, whose routines wait until
// the unix second given, 0 for no wait, or for good past failureLimit in a row.
func (s *Service) countFailure(sessionID string, until int64) {
	bot, ok, err := s.store.Bot(sessionID)
	if err != nil || !ok {
		return
	}
	if err := s.store.SetBotFailures(sessionID, bot.Failures+1); err != nil {
		slog.Warn("bots: count failure", "err", err)
	}
	if bot.Failures+1 >= failureLimit {
		until = pausedForever
	}
	if until > max(s.now().Unix(), bot.PausedUntil) {
		if err := s.store.SetBotPause(sessionID, until, api.PausedFailures); err != nil {
			slog.Warn("bots: pause bot", "err", err)
		}
	}
	s.emitBots()
}

// observeRun follows a session's run: stopped on the person, working again
// once answered, and over when its turn ends.
func (s *Service) observeRun(sessionID, state string) {
	s.mu.Lock()
	r, ok := s.runs[sessionID]
	if !ok {
		s.mu.Unlock()
		return
	}
	switch state {
	case stateBusy:
		r.busy = true
		answered := r.held.waiting()
		r.held.resume(s.now())
		s.mu.Unlock()
		if answered {
			s.emitRun(r.inFlight(sessionID, api.RunRunning))
		}
		return
	case stateWaiting:
		stopped, untold := !r.held.waiting(), !r.told
		r.held.stop(s.now())
		r.told = true
		s.mu.Unlock()
		if stopped {
			s.emitRun(r.inFlight(sessionID, api.RunWaiting))
		}
		if untold {
			s.tell(r.bot, "is waiting for you")
		}
		return
	case stateDone, stateInterrupted:
		if !r.busy && state == stateDone {
			s.mu.Unlock()
			return
		}
		delete(s.runs, sessionID)
		s.mu.Unlock()
		s.finish(sessionID, r, state)
	default:
		s.mu.Unlock()
	}
}

// inFlight is r as an event says it before its turn ends, running in chat.
func (r *run) inFlight(chat, outcome string) api.RoutineRun {
	return api.RoutineRun{ID: r.id, RoutineID: r.routine.ID, RoutineName: r.routine.Name,
		SessionID: r.bot, Chat: chat, Started: r.started.Unix(), Outcome: outcome}
}

// finish ends r, delivered to chat, the bot's own session or its routine's,
// once how its turn ended is on record.
func (s *Service) finish(chat string, r *run, state string) {
	fault, settled := s.term.TurnFault(chat)
	if settled || state != stateDone {
		s.conclude(chat, r, state, fault)
		return
	}
	s.delivering.Go(func() {
		<-s.after(turnSettle)
		// A failure known already stands: a message queued behind the turn has
		// begun the next one, which forgets it.
		late, _ := s.term.TurnFault(chat)
		if fault.Failed {
			fault.ResetsAt = late.ResetsAt
		} else {
			fault = late
		}
		s.conclude(chat, r, state, fault)
	})
}

// conclude records how r ended. A failed turn counts toward failureLimit; one
// another try cannot fix pauses the bot at once, until the person resumes it
// for a missing login, until the reset for a usage limit.
func (s *Service) conclude(chat string, r *run, state string, fault terminal.TurnFault) {
	outcome, final := s.outcomeOf(chat, r, state, fault)
	now := s.now()
	summary := clip(final)
	if err := s.store.EndRun(r.id, now.Unix(), outcome, summary); err != nil {
		slog.Warn("bots: end routine run", "err", err)
	}
	switch {
	case outcome == api.RunFailed && fault.Login:
		s.countFailure(r.bot, pausedForever)
	case outcome == api.RunFailed:
		s.countFailure(r.bot, fault.ResetsAt)
	case !fault.Cut:
		if err := s.store.SetBotFailures(r.bot, 0); err != nil {
			slog.Warn("bots: reset failures", "err", err)
		}
	}
	if err := s.store.PruneRuns(r.bot, now.Add(-runRetention).Unix(), runKeep); err != nil {
		slog.Warn("bots: prune runs", "err", err)
	}
	if chat != r.bot {
		s.mu.Lock()
		s.idle[chat] = now
		s.mu.Unlock()
	}
	s.emitRun(api.RoutineRun{ID: r.id, RoutineID: r.routine.ID, RoutineName: r.routine.Name, SessionID: r.bot, Chat: chat,
		Model: s.store.SessionModel(chat), Effort: s.store.SessionEffort(chat),
		Started: r.started.Unix(), Ended: now.Unix(), Outcome: outcome, Summary: summary})
	switch outcome {
	case api.RunReported:
		s.tell(r.bot, clipTo(firstLine(summary), tellLimit))
	case api.RunFailed:
		s.tellFailed(r.bot, r.routine.Name, summary)
	}
}

// outcomeOf is how r's turn in chat ended, and what its run says of it.
func (s *Service) outcomeOf(chat string, r *run, state string, fault terminal.TurnFault) (outcome, said string) {
	if fault.Failed && !fault.Cut {
		return api.RunFailed, fault.Reason
	}
	final, _ := s.term.FinalMessage(chat)
	final = strings.TrimSpace(final)
	outcome = api.RunReported
	switch {
	case state == stateInterrupted || fault.Cut:
		outcome = api.RunStopped
	case r.quiet || isQuiet(final):
		outcome = api.RunQuiet
	}
	if isQuiet(final) {
		final = strings.TrimSpace(strings.TrimSuffix(final, api.QuietMarker))
	}
	return outcome, final
}

// isQuiet is whether a final message ends with the quiet marker alone on its
// last line.
func isQuiet(final string) bool {
	lines := strings.Split(strings.TrimSpace(final), "\n")
	return strings.TrimSpace(lines[len(lines)-1]) == api.QuietMarker
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func clip(s string) string { return clipTo(s, summaryLimit) }

func clipTo(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit]) + "…"
}

func (s *Service) emitRun(r api.RoutineRun) {
	events.Send(s.window.Emit, api.BotRunEvent, r)
	s.emitBots()
}

// sessionDir is the checkout a session runs in, where its check runs.
func (s *Service) sessionDir(sessionID string) string {
	projects, err := s.store.LoadState(context.Background(), api.None{})
	if err != nil {
		return ""
	}
	for _, p := range projects {
		for _, sess := range p.Sessions {
			if sess.ID == sessionID {
				if sess.Path != "" {
					return sess.Path
				}
				return p.Path
			}
		}
	}
	return ""
}
