package bots

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
)

// Before the person's message goes round a channel, a small model decides
// which of the members it does not address answer it: most of them used to
// end such a turn quiet, each after re-reading its whole conversation. The
// question is one print-mode call (internal/commitmsg, Ask), not a session:
// nothing to start, show or keep. Only Claude Code's print mode runs with no
// tool, so a channel whose addressed member runs another provider wakes
// everyone (Ask).

const (
	// triageTimeout bounds the call; past it everyone wakes, as before.
	triageTimeout = 30 * time.Second
	// triageNone is the answer that means no untagged member answers. It
	// is a token, never translated, so any locale's reply can be read.
	triageNone = "none"
)

// Asker runs a provider's CLI once in print mode on its cheapest model
// (internal/commitmsg).
type Asker interface {
	Ask(ctx context.Context, sessionID, projectID, cwd, text string) (string, error)
}

// SetAsker wires the triage; without one every member of a round wakes.
func (s *Service) SetAsker(a Asker) {
	s.asker = a
}

// triageRound starts r in channel c once the triage has taken out the
// untagged members it says stay quiet. The person's messages are triaged one
// at a time, in order, so a later round never starts before an earlier one.
func (s *Service) triageRound(c api.Channel, r round) {
	s.mu.Lock()
	queue, running := s.triages[c.ID]
	if !running && (s.asker == nil || len(untagged(r)) == 0) {
		s.mu.Unlock()
		s.startRound(c, r)
		return
	}
	s.triages[c.ID] = append(queue, r)
	s.mu.Unlock()
	if !running {
		s.delivering.Go(func() { s.runTriages(c) })
	}
}

func (s *Service) runTriages(c api.Channel) {
	for {
		s.mu.Lock()
		queue := s.triages[c.ID]
		if len(queue) == 0 {
			delete(s.triages, c.ID)
			s.mu.Unlock()
			return
		}
		r := queue[0]
		s.triages[c.ID] = queue[1:]
		s.mu.Unlock()
		s.startRound(c, s.triage(c, r))
	}
}

// untagged is the members r wakes that its message does not address.
func untagged(r round) []string {
	return slices.DeleteFunc(slices.Clone(r.left), func(m string) bool { return r.addressed[m] })
}

// triage is r without the untagged members the model says stay quiet. On
// any doubt (no asker, a provider with no print mode, a failed or late call,
// a reply naming nobody without saying none) r goes as it came: a member
// woken for nothing costs a turn, a member skipped wrongly costs an answer.
func (s *Service) triage(c api.Channel, r round) round {
	quiet := untagged(r)
	asking := slices.IndexFunc(r.left, func(m string) bool { return r.addressed[m] })
	if s.asker == nil || len(quiet) == 0 || asking < 0 {
		return r
	}
	// An empty folder: in the member's checkout the CLI would read the
	// project's instructions and memory, three times the tokens (measured
	// 30k against 10k), and could take its side.
	dir, err := os.MkdirTemp("", "lich-triage-")
	if err != nil {
		slog.Warn("bots: make a folder to triage in, waking everyone", "err", err)
		return r
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			slog.Warn("bots: remove the folder a triage ran in", "dir", dir, "err", err)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), triageTimeout)
	defer cancel()
	who := r.left[asking]
	reply, err := s.asker.Ask(ctx, who, c.ProjectID, dir, s.triagePrompt(c, r.msg, quiet))
	if err != nil {
		slog.Warn("bots: triage a channel message, waking everyone", "channel", c.Name, "err", err)
		return r
	}
	answer := mentioned(c, reply)
	if len(answer) == 0 && !strings.EqualFold(strings.Trim(strings.TrimSpace(reply), ".`\"'"), triageNone) {
		slog.Warn("bots: triage answered nothing readable, waking everyone", "channel", c.Name, "reply", reply)
		return r
	}
	r.left = slices.DeleteFunc(slices.Clone(r.left), func(m string) bool { return !r.addressed[m] && !answer[m] })
	return r
}

// triagePrompt asks which of members answer msg, with the thread before it
// under wakeBudget.
func (s *Service) triagePrompt(c api.Channel, msg api.ChannelMessage, members []string) string {
	var list strings.Builder
	for _, m := range c.Members {
		if !slices.Contains(members, m.SessionID) {
			continue
		}
		fmt.Fprintf(&list, "@%s", m.Label)
		if bot, ok, err := s.store.Bot(m.SessionID); err == nil && ok && bot.Role != "" {
			fmt.Fprintf(&list, ": %s", bot.Role)
		}
		list.WriteString("\n")
	}
	thread, err := s.store.Messages(c.ID, msg.ID+1, readLimit)
	if err != nil {
		slog.Warn("bots: read a channel's thread to triage", "err", err)
	}
	thread = slices.DeleteFunc(thread, func(m api.ChannelMessage) bool { return m.Kind == api.MessageWorked })
	lines := make([]string, 0, len(thread))
	for _, m := range newestUnder(s.inWords(thread[max(0, len(thread)-seatHistory):]), wakeBudget) {
		lines = append(lines, s.messageElement(m).Text)
	}
	return fmt.Sprintf(prompt.For(s.relay.Lang()).ChannelTriage, c.Name, strings.TrimRight(list.String(), "\n"),
		strings.Join(lines, "\n"), triageNone)
}
