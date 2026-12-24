package main

import (
	"maps"
	"slices"
	"strings"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// sessionPhase names a status in the sidebar menu.
type sessionPhase string

const (
	phaseWaiting sessionPhase = "waiting"
	phaseRunning sessionPhase = "running"
	phaseUnread  sessionPhase = "unread"
	phaseIdle    sessionPhase = "idle"
)

// sessionPhases is the menu order: what blocks the user, what is
// moving, what is new, the rest.
var sessionPhases = []sessionPhase{phaseWaiting, phaseRunning, phaseUnread, phaseIdle}

// phaseNoticeLabel is a phase named inside the empty-filter sentence, lower
// case, where the menu label starts a capital.
func phaseNoticeLabel(p sessionPhase) string {
	switch p {
	case phaseWaiting:
		return i18n.T("session.filter.phase.waiting")
	case phaseRunning:
		return i18n.T("session.filter.phase.running")
	case phaseUnread:
		return i18n.T("session.filter.phase.unread")
	}
	return i18n.T("session.filter.phase.idle")
}

// phaseOf files a status under one status. A read turn is idle: its ring
// already says nothing is happening and nothing is new. A session that never
// reports (Crush, Cursor CLI, a shell) is idle for the same reason.
func phaseOf(status string, unread bool) sessionPhase {
	switch status {
	case statusWaiting:
		return phaseWaiting
	case statusBusy, statusCompacting:
		return phaseRunning
	case statusDone:
		if unread {
			return phaseUnread
		}
	}
	return phaseIdle
}

// matchesQuery reports whether every whitespace token of the query appears in
// haystack, case-insensitively.
func matchesQuery(haystack, query string) bool {
	hay := strings.ToLower(haystack)
	for token := range strings.FieldsSeq(strings.ToLower(query)) {
		if !strings.Contains(hay, token) {
			return false
		}
	}
	return true
}

// queryHit matches a session's label and checkout, which is what makes typing
// a worktree name narrow to that checkout. The branch is left out on purpose:
// the checkout path already gives most of it.
func queryHit(query, projectPath string) func(backend.Session) bool {
	return func(s backend.Session) bool {
		path := s.Path
		if path == "" {
			path = projectPath
		}
		return matchesQuery(s.Label+" "+path, query)
	}
}

// filterSessions narrows sessions to the ones the query and the picked phases
// (none picked narrows nothing) match, in stored order. The active session
// survives whatever the filter says: it is the identity of the terminal
// beside it, and the card being answered must not vanish as it turns running.
// matched says whether anything matched, which the kept active card hides.
func filterSessions(sessions []backend.Session, query, projectPath, activeID string,
	phases map[sessionPhase]bool, phaseOfSession func(id string) sessionPhase,
) (kept []backend.Session, matched bool) {
	blank := strings.TrimSpace(query) == ""
	if blank && len(phases) == 0 {
		return sessions, true
	}
	text := queryHit(query, projectPath)
	hit := func(s backend.Session) bool {
		return (blank || text(s)) && (len(phases) == 0 || phases[phaseOfSession(s.ID)])
	}
	keep := map[string]bool{}
	for _, s := range sessions {
		h := hit(s)
		matched = matched || h
		if h || s.ID == activeID {
			keep[s.ID] = true
		}
	}
	keepAncestors(sessions, keep)
	kept = []backend.Session{}
	for _, s := range sessions {
		if keep[s.ID] {
			kept = append(kept, s)
		}
	}
	return kept, matched
}

// keepAncestors adds to keep every session a kept one descends from, so a
// child that matched is drawn under its mother rather than as a root.
func keepAncestors(sessions []backend.Session, keep map[string]bool) {
	origin := make(map[string]string, len(sessions))
	for _, s := range sessions {
		origin[s.ID] = s.OriginSessionID
	}
	for id := range maps.Clone(keep) {
		for up := origin[id]; up != "" && !keep[up]; up = origin[up] {
			if _, open := origin[up]; !open {
				break
			}
			keep[up] = true
		}
	}
}

// phaseCounts is the number beside each status, counted against the query
// alone so a count says what picking that status would add.
func phaseCounts(sessions []backend.Session, query, projectPath string,
	phaseOfSession func(id string) sessionPhase,
) map[sessionPhase]int {
	counts := map[sessionPhase]int{phaseWaiting: 0, phaseRunning: 0, phaseUnread: 0, phaseIdle: 0}
	text := queryHit(query, projectPath)
	blank := strings.TrimSpace(query) == ""
	for _, s := range sessions {
		if blank || text(s) {
			counts[phaseOfSession(s.ID)]++
		}
	}
	return counts
}

// noMatchNotice is the sentence under an empty filter, naming the picked
// phases in menu order whatever order they were clicked in.
func noMatchNotice(query string, phases map[sessionPhase]bool) string {
	trimmed := strings.TrimSpace(query)
	var picked []string
	for _, p := range sessionPhases {
		if phases[p] {
			picked = append(picked, phaseNoticeLabel(p))
		}
	}
	named := strings.Join(picked, i18n.T("session.filter.phaseJoiner"))
	switch {
	case named == "" && trimmed == "":
		return i18n.T("session.filter.noMatch")
	case named == "":
		return i18n.T("session.filter.noMatchQuery", i18n.Args{"query": trimmed})
	case trimmed == "":
		return i18n.T("session.filter.noMatchPhases", i18n.Args{"phases": named})
	}
	return i18n.T("session.filter.noMatchPhasesQuery", i18n.Args{"phases": named, "query": trimmed})
}

func (f sidebarFilter) hits(counts map[sessionPhase]int) int {
	total := 0
	for phase, n := range counts {
		if len(f.phases) == 0 || f.phases[phase] {
			total += n
		}
	}
	return total
}

// The opener may be a hidden seat or already closed. Keep the listed bot
// as context even when its own label and status miss the filter.
func withBotParents(all, visible []backend.Session, owners map[string]string) []backend.Session {
	keep := map[string]bool{}
	for _, s := range visible {
		keep[s.ID], keep[owners[s.ID]] = true, true
	}
	return slices.DeleteFunc(slices.Clone(all), func(s backend.Session) bool { return !keep[s.ID] })
}
