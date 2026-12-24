package bots

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/spawn"
)

// A member talks in each channel from a seat: a session of its own for that
// channel, opened on the first wake there as the member's handoff successor
// (same checkout, provider, model, effort and profile) and sharing its files.
// The member's session stays the person's conversation with it alone, as
// OpenBot keeps one thread per agent and channel.

// Spawner opens, restarts and closes seats (internal/spawn).
type Spawner interface {
	OpenSeat(ctx context.Context, member, label string) (api.OpenedSession, error)
	OpenSeatOn(ctx context.Context, o spawn.SeatOptions) (api.OpenedSession, error)
	OpenLeanSeat(ctx context.Context, o spawn.SeatOptions) (api.OpenedSession, error)
	OpenBot(ctx context.Context, o spawn.SeatOptions) (api.OpenedSession, error)
	Restart(ctx context.Context, id string) error
	// Retune sets a session's model and effort in the conversation its chat has.
	Retune(ctx context.Context, id, model, effort string) error
	Close(ctx context.Context, opts api.CloseSessionOptions) (api.ClosedSession, error)
}

// Drops keeps a channel's attachments, in the channel's own folder of the
// dropped files' directory (internal/drop).
type Drops interface {
	ChannelFile(id, path string) bool
	CopyToChannel(id, path string) (string, error)
	ConfigRoot() string
	CopyTo(sessionID, path string) (api.DropAttachment, error)
	PurgeChannel(id string)
}

// SetDrops wires where a channel's attachments are kept; without it a message
// with files is refused.
func (s *Service) SetDrops(d Drops) {
	s.drops = d
}

// seatIdle is how long a seat's process outlives its last turn. The next wake
// then starts a new conversation: resuming would have every wake re-read the
// whole history, and the bot keeps what matters in its notes.
const seatIdle = 30 * time.Minute

// seatContextLimit is the context past which a seat's next wake starts a new
// conversation, so a busy channel that never idles still starts its seats
// over. Measured 2026-12-10: busy seats grew to 300-455k tokens overnight and
// re-read all of it from the provider cache on every call; a seat's first
// wake reads about 60k. 120k is well under the 200k window most models start
// compacting near, and replayed on those seats' transcripts it cut the
// context each wake reads from 255k to 89k on average.
const seatContextLimit = 120_000

// SetSpawner wires where seats are opened; without one no member is woken.
func (s *Service) SetSpawner(sp Spawner) {
	s.spawner = sp
}

// seatFor is the running seat member talks in c from, opened or restarted
// for this wake.
func (s *Service) seatFor(c api.Channel, member string) (string, error) {
	if s.spawner == nil {
		return "", errors.New("no spawner to open a channel seat with")
	}
	seat := ""
	for _, m := range c.Members {
		if m.SessionID == member {
			seat = m.Seat
		}
	}
	if seat != "" && s.reachable(seat) && (!s.full(seat) || !s.stopSeat(seat, "full")) {
		return seat, nil
	}
	if seat != "" {
		// Restart may start it on a new conversation, one that holds no brief.
		s.mu.Lock()
		delete(s.briefed, seat)
		s.mu.Unlock()
		// A seat the person closed has no row left open to restart: the
		// member gets a new one.
		err := s.spawner.Restart(context.Background(), seat)
		if err == nil {
			return seat, nil
		}
		slog.Warn("bots: restart a channel seat", "seat", seat, "err", err)
	}
	return s.openSeat(c, member)
}

func (s *Service) openSeat(c api.Channel, member string) (string, error) {
	label := seatLabel(s.store.SessionLabel(member), c.Name)
	opened, err := s.spawner.OpenSeat(context.Background(), member, label)
	if opened.ID == "" {
		return "", err
	}
	if err != nil {
		slog.Warn("bots: open a channel seat", "channel", c.Name, "err", err)
	}
	if err := s.store.SetSeat(c.ID, member, opened.ID); err != nil {
		// The member left while its seat opened.
		s.closeSeat(opened.ID)
		return "", err
	}
	if err := writeIfMissing(s.channelFile(member, c.Name), "# #"+c.Name+"\n"); err != nil {
		slog.Warn("bots: write a channel memory", "err", err)
	}
	s.emitChannels()
	return opened.ID, nil
}

func seatLabel(member, channel string) string {
	return fmt.Sprintf("%s #%s", member, channel)
}

// channelFile is what member keeps about one channel, beside its
// instructions and memory.
func (s *Service) channelFile(member, channel string) string {
	dir := s.notesDir(member)
	// A channel named before names were made safe keeps the notes it has. A
	// name with a separator is never looked up: it could leave dir.
	if !strings.ContainsAny(channel, `/\`) {
		kept := filepath.Join(dir, "CHANNEL-"+channel+".md")
		if _, err := os.Stat(kept); err == nil {
			return kept
		}
	}
	return filepath.Join(dir, api.ChannelFileName(channel))
}

// channelRenamed carries a channel's new name to what was named after the old
// one: each member's notes and seat label. Every seat is briefed again on its
// next wake, which is where its notes' path is said.
func (s *Service) channelRenamed(before api.Channel, name string) {
	if before.Name == "" || before.Name == name {
		return
	}
	for _, m := range before.Members {
		s.moveChannelNotes(m.SessionID, before.Name, name)
		if m.Seat == "" {
			continue
		}
		s.mu.Lock()
		delete(s.briefed, m.Seat)
		s.mu.Unlock()
		s.renameSeat(context.Background(), m.Seat, seatLabel(s.store.SessionLabel(m.SessionID), name))
	}
}

// moveChannelNotes renames member's notes on a channel, never over notes the
// new name already has: those and the old ones both stay.
func (s *Service) moveChannelNotes(member, from, to string) {
	src, dst := s.channelFile(member, from), s.channelFile(member, to)
	had, err := os.Stat(src)
	if err != nil || !filepath.IsAbs(src) {
		return
	}
	if held, err := os.Stat(dst); err == nil && !os.SameFile(had, held) {
		slog.Warn("bots: a channel's notes stay under its old name, the new one has its own", "old", src, "new", dst)
		return
	}
	if err := os.Rename(src, dst); err != nil {
		slog.Warn("bots: move a channel's notes", "old", src, "new", dst, "err", err)
	}
}

// closeSeat parks a seat for good: its channel or its member is gone. The
// checkout is kept: it is the member's.
func (s *Service) closeSeat(seat string) {
	if seat == "" || s.spawner == nil {
		return
	}
	if _, err := s.spawner.Close(context.Background(), api.CloseSessionOptions{Target: seat, Worktree: spawn.KeepWorktree}); err != nil {
		slog.Warn("bots: close a channel seat", "seat", seat, "err", err)
	}
}

// stopIdleSeats ends the process of every seat idle past seatIdle. A channel
// seat's next wake starts a new conversation; a routine's session resumes. A
// seat awaiting an errand it sent stays up until the outcome is taken: the
// relay types it at the seat's prompt, which a stopped seat has none of.
func (s *Service) stopIdleSeats(now time.Time) {
	s.mu.Lock()
	var idle []string
	for seat, since := range s.idle {
		if now.Sub(since) >= seatIdle {
			idle = append(idle, seat)
		}
	}
	s.mu.Unlock()
	for _, seat := range idle {
		if s.relay.Awaits(seat) {
			continue
		}
		s.mu.Lock()
		delete(s.idle, seat)
		s.mu.Unlock()
		s.stopSeat(seat, "idle")
	}
}

// stopSeat ends a seat's process and its conversation with it, so its next
// wake starts a new one. false when the conversation could not be forgotten
// and the seat was left running.
func (s *Service) stopSeat(seat, why string) bool {
	if !s.forgetSeatConversation(seat) {
		return false
	}
	if err := s.term.CloseBy(seat, ""); err != nil {
		slog.Warn("bots: stop a seat", "seat", seat, "why", why, "err", err)
	}
	return true
}

// full is whether a seat's conversation passed seatContextLimit while its hooks
// report no turn running and it owes no errand, so the wake about to go starts it over. A
// provider that records no context window (docs/ceilings.md) starts over only
// after seatIdle. A seat at work is left to finish, and one owing an errand
// (a task waiting on its reply, even a lapsed one) or awaiting an errand it
// sent keeps the conversation that knows the ticket: stopping it would end the
// errand too, or hand its outcome to a conversation that never asked. A handoff or an
// @ to the member needs no such hold: it is a channel message, and the new
// conversation's first wake carries it.
func (s *Service) full(seat string) bool {
	n, ok := s.term.ContextTokens(seat)
	return ok && n >= seatContextLimit && !s.relay.Working(seat) && !s.relay.Owes(seat) && !s.relay.Awaits(seat)
}

// forgetSeatConversation has a channel seat's next start open a new
// conversation, before its process stops: a wake restarting it in between
// would resume the old one. false when it could not, and the seat stays up
// rather than resume that conversation on its next start.
func (s *Service) forgetSeatConversation(seat string) bool {
	_, _, ok, err := s.store.SeatOf(seat)
	if err != nil {
		slog.Warn("bots: read whose seat an idle session is", "seat", seat, "err", err)
		return false
	}
	if !ok {
		return true
	}
	if err := s.term.ForgetConversation(seat); err != nil {
		slog.Warn("bots: forget an idle seat's conversation", "seat", seat, "err", err)
		return false
	}
	// CloseBy reports no exit to seatExited, and the person may reopen the
	// card on the new conversation before the next wake.
	s.mu.Lock()
	delete(s.briefed, seat)
	s.mu.Unlock()
	return true
}

// speaker is the member an agent speaks for, and the one channel it may
// speak in when it is a seat ("" for a member's own session).
func (s *Service) speaker(from string) (member, channelID string, err error) {
	if from == "" {
		return "", "", errors.New("channels are used from inside a lich session (LICH_SESSION_ID names none)")
	}
	channelID, member, ok, err := s.store.SeatOf(from)
	if err != nil || !ok {
		return from, "", err
	}
	return member, channelID, nil
}

// closeSeats parks every seat member holds.
func (s *Service) closeSeats(member string) {
	seats, err := s.store.Seats(member)
	if err != nil {
		slog.Warn("bots: read a member's seats", "err", err)
	}
	for _, seat := range seats {
		s.closeSeat(seat)
		if channelID, _, ok, err := s.store.SeatOf(seat); err == nil && ok {
			if err := s.store.SetSeat(channelID, member, ""); err != nil {
				slog.Warn("bots: forget a seat", "err", err)
			}
		}
	}
	s.emitChannels()
}

// closeLeft parks the seats of members already out of their channels, and
// hands on the turn one was in: a seat closed by lich reports no exit.
func (s *Service) closeLeft(seats []string) {
	for _, seat := range seats {
		s.closeSeat(seat)
		s.seatExited(seat)
	}
}
