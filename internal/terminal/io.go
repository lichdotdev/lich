package terminal

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
)

// readBufSize is the chunk size read from a session's PTY per iteration.
const readBufSize = 32 * 1024

// stream copies PTY output to the window until the PTY is closed, then reaps
// the process, drops the session and emits its exit event. Output goes through
// the session's coalescer, which batches it on a short cadence while the
// terminal is visible and a long one while it is hidden, and then through its
// outbox, which delivers it off this goroutine.
func (s *Service) stream(id string, sess *session) {
	p := sess.pty
	buf := make([]byte, readBufSize)
	for {
		n, err := p.Read(buf)
		if n > 0 {
			s.readProgramStatus(id, sess, buf[:n])
			s.noteOutput(id, sess, buf[:n])
			if sess.service != nil && sess.service.Printed != nil {
				sess.service.Printed(buf[:n])
			}
			sess.feed.Lock()
			sess.replay.append(buf[:n])
			sess.out.Write(buf[:n])
			sess.feed.Unlock()
		}
		if err != nil {
			break
		}
	}
	code, _ := p.Wait()
	// Before the eviction below, so a Close racing this reap still finds the
	// session and waits for the check too.
	sess.endHookCheck()
	if sess.reaped != nil {
		close(sess.reaped)
	}
	// Release the PTY handle: on a natural child exit nobody else closes it
	// (Close only reaps sessions still in the map), and after a user-driven
	// Close this is the second one — a no-op each seam has to make safe, since
	// the handles are already gone (see windowsPTY, where they are reissued).
	_ = p.Close()
	// Flush any batched output and wait for it to be delivered before the exit
	// event, so the window always sees the final bytes ahead of the exit
	// banner. Delivery now ends at the transport's writer rather than at the
	// socket, so the wait runs one step further: the outbox for this session's
	// own frames, then the connection's queue for the wire.
	sess.out.Close()
	sess.outbox.close()
	if s.ws != nil {
		s.ws.flush()
	}

	s.mu.Lock()
	reaped := false
	exited := s.onExited
	if current, ok := s.sessions[id]; ok && current.pty == p {
		delete(s.sessions, id)
		close(current.done)
		reaped = true
	}
	// Inside the same guard the map delete is: a reap that lost the race to a
	// respawn under this id must not drop the kind the live session was
	// registered with.
	if reaped {
		s.spawns.Delete(id)
		// Under mu for the same reason: a respawn that lands after the unlock
		// forgets the turn itself before it spawns (spawnSession), and a reap
		// running behind it would otherwise delete the new session's own turn.
		// The awake release this may run waits milliseconds for a child to
		// exit, well under what the spawn itself holds mu for.
		s.forgetTurn(id)
	}
	s.mu.Unlock()

	// Only the goroutine that actually evicted its own PTY owes an exit event:
	// a reap that lost the race to a respawn under the same id would otherwise
	// tell a live session it exited, and the window writes "[process exited]"
	// into that terminal. Emitted outside s.mu for the reason Start gives —
	// Emit blocks on a stalled /events client, and holding s.mu across it would
	// freeze every session's I/O.
	if reaped && sess.service != nil {
		if sess.service.Exited != nil {
			sess.service.Exited(code, sess.replay.text())
		}
		events.Send(s.hub.Emit, api.TerminalExitEvents.Of(id), exitPayload(code))
		return
	}
	if reaped {
		s.forgetProfileOffer(id)
		// Outside mu: the relay takes its own lock, and it calls into this
		// service under it.
		if exited != nil {
			exited(id)
		}
		events.Send(s.hub.Emit, api.TerminalExitEvents.Of(id), exitPayload(code))
	}
}

// Write forwards keyboard input from the window to a session's PTY.
func (s *Service) Write(_ context.Context, opts api.WriteOptions) (api.None, error) {
	return api.None{}, s.writeBytes(opts.ID, []byte(opts.Data))
}

// errNoTerminal is a write to a session with no PTY: one never started, one
// whose process ended, or one drawn as a chat. What it carried has nowhere to
// go, and the writer is told so rather than left to think it was typed.
var errNoTerminal = errors.New("the session has no terminal to write to")

// writeBytes delivers input bytes to a session's PTY, errNoTerminal for a
// session that has none. It is the shared sink for the RPC Write and the
// WebSocket transport's input frames.
//
// It loops until every byte is written. A single call is not enough:
// ConPTY's input pipe (pty_windows.go) is a plain Windows anonymous pipe, and
// WriteFile on one can legitimately return fewer bytes than given rather than
// blocking for the rest — the caller is documented to retry. A large paste
// landing exactly on that boundary lost its tail silently, closing bracket
// and all, so bracketed paste never closed and the Enter that followed
// landed inside it instead of submitting it. Unix's *os.File already loops
// internally, so this is a no-op extra check there.
func (s *Service) writeBytes(id string, data []byte) error {
	p := s.ptyOf(id)
	if p == nil {
		return fmt.Errorf("%w: %s", errNoTerminal, id)
	}
	for len(data) > 0 {
		n, err := p.Write(data)
		if err != nil {
			return err
		}
		data = data[n:]
	}
	return nil
}

// SetVisible tells the session's output coalescer whether its terminal is on
// screen. Hidden sessions batch output (~250ms per event); flipping to visible
// flushes pending output immediately. Unknown sessions are a no-op.
func (s *Service) SetVisible(_ context.Context, opts api.SetVisibleOptions) (api.None, error) {
	s.mu.Lock()
	sess, ok := s.sessions[opts.ID]
	s.mu.Unlock()
	if !ok {
		return api.None{}, nil
	}
	sess.out.SetVisible(opts.Visible)
	return api.None{}, nil
}

// Replay queues the capped tail of a session's PTY output on /ws as a replay
// frame, so a window attaching to a running session can reseed a fresh
// terminal's scrollback: the output frames before it are in the tail, and the
// ones after it are not. It reports whether a replay frame is coming, false
// for an unknown session, which a brand-new one is: it has no history yet.
func (s *Service) Replay(_ context.Context, opts api.SessionIDOptions) (bool, error) {
	s.mu.Lock()
	sess, ok := s.sessions[opts.ID]
	s.mu.Unlock()
	if !ok {
		return false, nil
	}
	queued := false
	sess.feed.Lock()
	defer sess.feed.Unlock()
	sess.out.cut(func() {
		sess.outbox.pushReplay(sess.replay.snapshot())
		queued = true
	})
	return queued, nil
}

// Resize updates a session's PTY window size. The window only calls this for
// the visible terminal; a hidden terminal is resized on the next time it is
// shown.
func (s *Service) Resize(_ context.Context, opts api.ResizeOptions) (api.None, error) {
	// Recorded even when the session it names is gone: it is the window's own
	// terminal being measured, and the next session spawned without one starts
	// at that size (see sizeFor).
	if opts.Cols > 0 && opts.Rows > 0 {
		s.mu.Lock()
		s.lastCols, s.lastRows = opts.Cols, opts.Rows
		s.mu.Unlock()
	}
	p := s.ptyOf(opts.ID)
	if p == nil {
		return api.None{}, nil
	}
	return api.None{}, p.Resize(opts.Cols, opts.Rows)
}

// noteOutput reads one chunk of a session's output for the two things lich has
// to know about it from outside: whether the program on the other end of this
// PTY has ever stopped drawing (see Ready), and whether the agent is
// working right now (see handsOn).
func (s *Service) noteOutput(id string, sess *session, chunk []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// The quiet is recorded as it passes, never sampled when somebody finally
	// asks. A session settles seconds after it starts and is asked hours later,
	// by then mid-turn: sampling there reads a spinner redrawing every few
	// frames and calls a session that has been at its prompt all day unready.
	if !sess.lastOut.IsZero() && time.Since(sess.lastOut) >= readySettle {
		sess.ready = true
	}
	sess.lastOut = time.Now()
	// Output is the one beat source that has to be qualified, because a
	// terminal draws for reasons that are nobody's work: a `tail -f`, a dev
	// server logging requests, a TUI repainting its own spinner. An open turn
	// is what separates the agent working from a program talking to itself —
	// so nothing here counts unless the session's own last report said `busy`,
	// and even then only once every handsOnOutputBeat.
	if s.turns.busy(id) {
		s.beatHandsOn(id, handsOnOutputBeat)
	}
}

// Ready answers ready over RPC, and for a chat whether it has opened its
// conversation: a chat takes a message during a turn too, queued behind it.
// Whoever asks has a message waiting, so a chat not running is started, as
// ChatOpened does.
func (s *Service) Ready(_ context.Context, opts api.SessionIDOptions) (bool, error) {
	if s.Chat(opts.ID) {
		return s.ChatOpened(opts.ID), nil
	}
	return s.ready(opts.ID), nil
}

// ready reports whether a session can be given work — whether its provider has
// finished drawing itself, and whether the prompt is free rather than
// half-filled by the person sitting at it. False for a session that is not
// running at all.
//
// Live is not this question. A session whose provider is still drawing its
// opening screen has a PTY, appears in the roster, and accepts writes that land
// before the provider has taken the terminal. It looked delivered to everyone
// involved: the sender waited out its ticket on an agent that was never asked
// anything.
func (s *Service) ready(id string) bool {
	return s.promptState(id, true)
}

// AtPrompt is Ready without the draft check: whether the provider is the
// program reading this PTY and sitting at its prompt, whoever has typed there.
// It is the question for a write that does not send — text pasted for the
// person to finish and submit themselves — where a half-written line is the
// place the text belongs rather than a reason to hold it back.
func (s *Service) AtPrompt(id string) bool {
	return s.promptState(id, false)
}

// promptState answers Ready and AtPrompt, which differ in whether the person's
// unsent line counts against the prompt.
func (s *Service) promptState(id string, mindDraft bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		return false
	}
	// Unlike the rest of this, being ready is not a state a session reaches and
	// keeps: the user starts typing and the prompt is theirs again until they
	// send it (see draft.go).
	if mindDraft && sess.drafting(time.Now()) {
		return false
	}
	// A quiet screen is not a prompt in a fresh directory: Claude Code and
	// Cursor CLI ask first whether it is trusted, and the Enter behind a
	// delivery answers that question instead, which quits both
	// (docs/ceilings.md). Their session-start comes only from the agent's own
	// prompt, so it is what releases the session (startgate.go).
	if sess.awaitsStart && !sess.started {
		return false
	}
	if sess.ready {
		return true
	}
	// A TUI that has stopped drawing is one that has taken the terminal and is
	// waiting on input. Before that, a message is written into a program still
	// setting the tty up, which discards what it finds there — the bracketed
	// paste then lands on screen as literal text, ahead of a prompt that never
	// received it.
	//
	// Quiet right now answers it too, for the session that has not produced a
	// byte since its last one; a quiet that passed earlier was recorded when it
	// happened (see noteOutput). Either way the session stays ready from then
	// on. A busy agent draws continuously, and a target mid-turn has always
	// been written to — its provider queues the input and answers a turn later.
	if !sess.lastOut.IsZero() && time.Since(sess.lastOut) >= readySettle {
		sess.ready = true
		return true
	}
	return false
}

// QuietFor reports how long a session's PTY has produced nothing, which is the
// only way from outside to tell that the program on the other end has finished
// taking in what was typed at it. A session that has never written a byte — and
// one nobody knows — is as quiet as a session gets.
//
// Ready answers a coarser version of the same question once, and latches; this
// one is asked again in the middle of a delivery, where the quiet that matters
// is the one happening right now (internal/relay, awaitSettled).
func (s *Service) QuietFor(id string) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok || sess.lastOut.IsZero() {
		return quietForever
	}
	return time.Since(sess.lastOut)
}

// quietForever is the answer for a session with no output to time from. Large
// enough that every caller reads it as "settled", and a duration rather than a
// second return value because there is nothing here a caller would do
// differently.
const quietForever = time.Duration(math.MaxInt64)
