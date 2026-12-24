package relay

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/scope"
	"github.com/lichdotdev/lich/internal/store"
)

// The roster: which sessions a caller may address, and how a name it typed
// becomes one of them. A session has two names and both reach it, so resolving
// one is a decision with an order to it — the relay never searches on its own,
// it asks here and gets a single session or an error saying why not.

// candidate is a resolved peer together with the session id behind it, which
// callers never see: they address a session by the label on its card.
type candidate struct {
	ID   string
	Peer Peer
	// Confined is whether the session runs in the sandbox, read off its row:
	// what a confined caller is held to before text goes to its prompt
	// (scope.Target).
	Confined bool
	// ProjectID is the project the session is in, and OriginID the session that
	// opened it, "" for none.
	ProjectID, OriginID string
}

// roster returns every live session except the caller's own.
func (s *Service) roster(fromID string) ([]candidate, error) {
	projects, err := s.sessions.LoadState(context.Background(), api.None{})
	if err != nil {
		return nil, fmt.Errorf("read sessions: %w", err)
	}
	var found []candidate
	for _, p := range projects {
		for _, sess := range p.Sessions {
			if sess.ID == fromID {
				continue
			}
			live, err := s.term.Reachable(context.Background(), api.SessionIDOptions{ID: sess.ID})
			if err != nil {
				return nil, err
			}
			if !live {
				continue
			}
			found = append(found, candidate{
				ID: sess.ID, Peer: s.peerOf(p, sess), Confined: sess.Sandbox == store.SessionConfined,
				ProjectID: p.ID, OriginID: sess.OriginSessionID,
			})
		}
	}
	return found, nil
}

type SelfOptions = api.SelfOptions

// Self is the caller's own entry, in the shape Peers lists everybody else's: the
// one session the roster never shows it. It does not ask whether a process is
// running there, since the caller asking is that process.
func (s *Service) Self(ctx context.Context, opts SelfOptions) (Peer, error) {
	id := opts.From
	if id == "" {
		return Peer{}, errors.New("not running in a lich session (LICH_SESSION_ID is unset)")
	}
	projects, err := s.sessions.LoadState(ctx, api.None{})
	if err != nil {
		return Peer{}, fmt.Errorf("read sessions: %w", err)
	}
	for _, p := range projects {
		for _, sess := range p.Sessions {
			if sess.ID == id {
				self := s.peerOf(p, sess)
				if self.UnderBot, err = s.sessions.BotSession(id); err != nil {
					return Peer{}, err
				}
				return self, nil
			}
		}
	}
	return Peer{}, fmt.Errorf("lich has no session with id %q (LICH_SESSION_ID)", id)
}

func (s *Service) peerOf(p store.Project, sess store.Session) Peer {
	cwd := sess.Path
	if cwd == "" {
		cwd = p.Path
	}
	peer := Peer{
		Label:   sess.Label,
		Name:    RosterNameOf(sess.Kind, s.term.AgentName(sess.ID), cwd, sess.ID),
		Project: p.Name,
		Kind:    sess.Kind,
		State:   s.reportedState(sess.ID),
		ID:      sess.ID,

		Path:        cwd,
		ProjectPath: p.Path,
		Focused:     sess.ID == s.shownID(),
		Subagent:    s.sessions.SessionSubagentDepth(sess.ID),
	}
	if s.role != nil {
		peer.Role = s.role(sess.ID)
	}
	// Only while both reads agree on the state: they come from the same hook
	// report but are taken apart, and a tool beside a state it was not
	// reported in would describe a turn that is not the one listed.
	st := s.term.Status(sess.ID)
	switch {
	case st.State != peer.State:
	case st.State == stateBusy:
		peer.Tool, peer.Detail = st.Tool, st.Detail
	case st.State == stateWaiting:
		peer.Reason = st.Reason
	}
	return peer
}

// reportedState is what a session last told lich it was doing, empty when it
// has told lich nothing. Taken under the lock because reports arrive on the
// hook handler's own goroutines while a roster is being built.
func (s *Service) reportedState(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reported[id]
}

// resolve finds the single live session named by target, optionally narrowed to
// one project. An ambiguous label is an error naming every match, because
// guessing which session a prompt lands in is the one mistake this feature must
// not make.
func (s *Service) resolve(ctx context.Context, fromID, target, project string) (candidate, error) {
	found, err := s.roster(fromID)
	if err != nil {
		return candidate{}, err
	}
	return pick(ctx, found, target, project)
}

// pick is resolve among the sessions in found.
func pick(ctx context.Context, found []candidate, target, project string) (candidate, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return candidate{}, fmt.Errorf("no target session given")
	}

	// The id first: it names one session and no name can be spelled like it.
	// Then the label, then the roster name. Both names address this session, and
	// an agent may have been handed either — a mention writes the roster name at
	// the prompt, list_sessions prints both. The label wins a tie because it is
	// the name the user chose and the one every message and error quotes.
	matches := matching(ctx, found, target, project, func(c candidate) string { return c.ID })
	if len(matches) == 0 {
		matches = matching(ctx, found, target, project, func(c candidate) string { return c.Peer.Label })
	}
	if len(matches) == 0 {
		matches = matching(ctx, found, target, project, func(c candidate) string { return c.Peer.Name })
	}

	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return candidate{}, fmt.Errorf(
			"no live session named %q%s. %s",
			target, inProject(project), knownLabels(found),
		)
	default:
		return candidate{}, fmt.Errorf(
			"%q names %d live sessions (%s) — narrow it with the project",
			target, len(matches), projectsOf(matches),
		)
	}
}

// rawTargets is the sessions of found a call may put raw text at: a confined
// caller's own project alone, and every one for anybody else. Raw text has
// nothing of lich's around it, so a slash command in it runs as one.
func (s *Service) rawTargets(ctx context.Context, found []candidate) []candidate {
	caller := scope.Session(ctx)
	if caller == "" {
		return found
	}
	own := s.projectOf(caller)
	return slices.DeleteFunc(found, func(c candidate) bool { return c.ProjectID != own })
}

// projectOf is the id of the project session id is in, "" when lich has no
// record of it.
func (s *Service) projectOf(id string) string {
	projects, err := s.sessions.LoadState(context.Background(), api.None{})
	if err != nil {
		return ""
	}
	for _, p := range projects {
		if slices.ContainsFunc(p.Sessions, func(sess store.Session) bool { return sess.ID == id }) {
			return p.ID
		}
	}
	return ""
}

// sessionOf finds one session in the workspace by id. The three ways there is
// no answer — no id at all, an unreadable store, an id lich has no record of —
// are one false here, because every caller treats them the same.
func (s *Service) sessionOf(id string) (store.Session, bool) {
	if id == "" {
		return store.Session{}, false
	}
	projects, err := s.sessions.LoadState(context.Background(), api.None{})
	if err != nil {
		return store.Session{}, false
	}
	return findSession(projects, id)
}

// labelOf names the sending session for the message it is about to deliver.
// An empty id is a caller with no session at all — the CLI run from a plain
// shell or a script — and stays empty, which compose words differently. A
// caller lich has no record of still gets to send: the receiving agent is told
// the sender is unknown rather than told nothing at all.
func (s *Service) labelOf(id string) string {
	if id == "" {
		return ""
	}
	if sess, ok := s.sessionOf(id); ok {
		return sess.Label
	}
	return "unknown"
}

// matching returns the candidates whose name — read out by naming — is target,
// narrowed to one project when one was given.
func matching(ctx context.Context, found []candidate, target, project string, naming func(candidate) string) []candidate {
	var matches []candidate
	for _, c := range found {
		if !strings.EqualFold(naming(c), target) {
			continue
		}
		if !inProjectNamed(ctx, c.Peer, project) {
			continue
		}
		matches = append(matches, c)
	}
	return matches
}

// knownLabels names what is actually reachable, under both names, so a wrong
// name is one step from a right one rather than a guess.
func knownLabels(found []candidate) string {
	if len(found) == 0 {
		return "No other session is live."
	}
	names := make([]string, 0, len(found))
	for _, c := range found {
		if c.Peer.Name == "" {
			names = append(names, strconv.Quote(c.Peer.Label))
			continue
		}
		names = append(names, fmt.Sprintf("%s (%s)", strconv.Quote(c.Peer.Label), c.Peer.Name))
	}
	return "Live sessions: " + strings.Join(names, ", ") + "."
}

func inProject(project string) string {
	if project == "" {
		return ""
	}
	return fmt.Sprintf(" in project %q", project)
}

func projectsOf(matches []candidate) string {
	names := make([]string, 0, len(matches))
	for _, c := range matches {
		names = append(names, c.Peer.Project)
	}
	return strings.Join(names, ", ")
}
