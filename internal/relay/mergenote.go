package relay

import (
	"fmt"
	"strings"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/store"
)

// A merge is told to the agents of the repository's other checkouts whose work
// it conflicts with. Nothing is typed, since a message would start a turn in
// an idle session: the note rides the answer to a touch, as an edit-overlap one
// does. The conflicts are read when the session next writes, not at the
// merge, so a session that went on meanwhile hears of its work as it is; and
// behind the touch, since they fetch and the hook gives up after a second, so
// the note is the answer to a later one.

// landing is a merge one session has yet to be checked against.
type landing struct {
	api.AnnounceMergeOptions
	// commit is the merged branch's, checkout the one the session runs in.
	commit, checkout string
}

// mergeNotes is in memory only: a restart forgets every landing and note.
type mergeNotes struct {
	mu     sync.Mutex
	landed map[string][]landing
	ready  map[string][]string
}

// SetMergeCollisions wires what reads a merge against the other checkouts
// (internal/project): head is the commit checked out at a path, and collisions
// the files checkout's work conflicts with base in, now that commit merged
// there. Startup wiring; without it only the merged checkout hears of a merge.
func (s *Service) SetMergeCollisions(head func(path string) string, collisions func(checkout, commit, base string) []string) {
	s.headCommit, s.mergeCollisions = head, collisions
}

// recordLanding leaves the merge for every live agent outside its checkout.
func (s *Service) recordLanding(projects []store.Project, opts api.AnnounceMergeOptions) {
	if s.mergeCollisions == nil {
		return
	}
	commit := s.headCommit(opts.Checkout)
	if commit == "" {
		return
	}
	for _, p := range projects {
		for _, sess := range p.Sessions {
			checkout := sessionCwd(sess.Path, p.Path)
			if checkout == opts.Checkout || !s.runsAgent(sess.ID, sess.Kind) {
				continue
			}
			s.merges.mu.Lock()
			s.merges.landed[sess.ID] = append(s.merges.landed[sess.ID], landing{opts, commit, checkout})
			s.merges.mu.Unlock()
		}
	}
}

// checkLandings reads, behind the call, the merges session was left against its
// work, each once.
func (s *Service) checkLandings(session string) {
	s.merges.mu.Lock()
	landed := s.merges.landed[session]
	delete(s.merges.landed, session)
	s.merges.mu.Unlock()
	if len(landed) == 0 {
		return
	}
	go func() {
		for _, l := range landed {
			files := s.mergeCollisions(l.checkout, l.commit, l.Base)
			if len(files) == 0 {
				continue
			}
			note := mergeConflictEnvelope(s.lang(), l.AnnounceMergeOptions, files).String()
			s.merges.mu.Lock()
			s.merges.ready[session] = append(s.merges.ready[session], note)
			s.merges.mu.Unlock()
		}
	}()
}

func (s *Service) takeMergeNotes(session string) []string {
	s.merges.mu.Lock()
	defer s.merges.mu.Unlock()
	notes := s.merges.ready[session]
	delete(s.merges.ready, session)
	return notes
}

func mergeConflictEnvelope(lang prompt.Lang, opts api.AnnounceMergeOptions, files []string) Envelope {
	text := prompt.For(lang)
	merged := fmt.Sprintf(forgeText(opts.Forge, text.MergeNotice, text.MergeNoticeGitLab), opts.Number, sanitize(opts.Title), opts.Base)
	conflict := fmt.Sprintf(text.MergeConflict, sanitize(strings.Join(files, ", ")), opts.Base)
	env := noticeEnvelope(TopicMergeConflict, merged+"\n"+conflict, "")
	env.PR, env.Branch = opts.Number, opts.Branch
	return env
}
