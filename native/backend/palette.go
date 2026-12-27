package backend

import (
	"context"

	"github.com/lichdotdev/lich/api"
)

type ClosedSession = api.ParkedSession

type ClosedHistory = api.ClosedHistory

type ExternalSession = api.ExternalSession

type TranscriptMatch = api.TranscriptMatch

// RecentProjectsMatching is RecentProjects narrowed to the closed projects
// whose name or path hold every word of term.
// Every backend of c's window answers, the local one's first.
func (c *Client) RecentProjectsMatching(ctx context.Context, term string) ([]RecentProject, error) {
	return gather(ctx, c, func(b *Client) ([]RecentProject, error) {
		return callMethod(ctx, b, api.StoreRecentProjects, api.SearchTermOptions{Term: term})
	})
}

// RecentProjectsAsAnswered is RecentProjectsMatching that hands own this
// computer's page before the servers are asked, so one that does not answer
// holds nothing up. own is not called for a window with no server.
func (c *Client) RecentProjectsAsAnswered(ctx context.Context, term string, own func([]RecentProject)) ([]RecentProject, error) {
	servers := len(c.backends()) > 1
	return gather(ctx, c, func(b *Client) ([]RecentProject, error) {
		rows, err := callMethod(ctx, b, api.StoreRecentProjects, api.SearchTermOptions{Term: term})
		if err == nil && servers && b.server == "" {
			own(rows)
		}
		return rows, err
	})
}

// ClosedProjectCountMatching counts every closed project matching term, past
// the page RecentProjectsMatching answers with, on every backend.
func (c *Client) ClosedProjectCountMatching(ctx context.Context, term string) (int, error) {
	counts, err := gather(ctx, c, func(b *Client) ([]int, error) {
		n, err := callMethod(ctx, b, api.StoreClosedProjectCount, api.SearchTermOptions{Term: term})
		return []int{n}, err
	})
	total := 0
	for _, n := range counts {
		total += n
	}
	return total, err
}

// ClosedSessions searches the parked sessions by name, project, path, branch
// and conversation; an empty term is the plain history, newest close first.
// A non-empty term also starts indexing any conversation not indexed yet, and
// a projectID other than "" keeps that project's alone. With none, every
// backend of c's window answers, the local one's first.
func (c *Client) ClosedSessions(ctx context.Context, term, projectID string) (ClosedHistory, error) {
	if projectID != "" {
		return callMethod(ctx, c.For(projectID), api.StoreClosedSessions, api.ClosedSessionsOptions{Term: term, ProjectID: projectID})
	}
	all, err := gather(ctx, c, func(b *Client) ([]ClosedHistory, error) {
		h, err := callMethod(ctx, b, api.StoreClosedSessions, api.ClosedSessionsOptions{Term: term})
		return []ClosedHistory{h}, err
	})
	var joined ClosedHistory
	for _, h := range all {
		joined.Sessions = append(joined.Sessions, h.Sessions...)
		joined.Total += h.Total
		joined.Indexing += h.Indexing
	}
	return joined, err
}

// ClosedSessionsAt is how many conversations of the history ran at path in
// project projectID.
func (c *Client) ClosedSessionsAt(ctx context.Context, projectID, path string) (int, error) {
	h, err := callMethod(ctx, c.For(projectID), api.StoreClosedSessions, api.ClosedSessionsOptions{ProjectID: projectID, Path: path})
	return h.Total, err
}

// ExternalSessions lists the conversations started outside lich in a known
// project's checkouts that no session row holds, newest first, of every
// backend of c's window.
func (c *Client) ExternalSessions(ctx context.Context) ([]ExternalSession, error) {
	return gather(ctx, c, func(b *Client) ([]ExternalSession, error) {
		return callMethod(ctx, b, api.StoreExternalSessions, api.None{})
	})
}

// AdoptExternalSession files an external conversation as a parked session of
// projectID under sessionID, which ReopenSession then brings back. It fails
// when a session already holds the conversation.
func (c *Client) AdoptExternalSession(ctx context.Context, projectID, sessionID, kind, path, providerSessionID, label string) error {
	_, err := callMethod(ctx, c, api.StoreAdoptExternalSession, api.AdoptExternalSessionOptions{ProjectID: projectID, SessionID: sessionID, Kind: kind, Path: path, ProviderSessionID: providerSessionID, Label: label})
	return err
}

// ForgetSession deletes one parked session for good. It fails on a session
// that is open.
func (c *Client) ForgetSession(ctx context.Context, sessionID string) error {
	_, err := callMethod(ctx, c, api.StoreForgetSession, api.SessionIDOptions{ID: sessionID})
	return err
}

// SearchTranscripts finds which of the sessions ids have talked about query
// and what they said, in the order the sessions were given. A query under
// three characters is refused and answers none.
func (c *Client) SearchTranscripts(ctx context.Context, ids []string, query string) ([]TranscriptMatch, error) {
	var all []TranscriptMatch
	for _, p := range c.split(ids) {
		got, err := callMethod(ctx, p.client, api.TerminalSearchTranscripts, api.SearchTranscriptsOptions{IDs: p.keys, Query: query})
		if err != nil {
			return nil, err
		}
		all = append(all, got...)
	}
	return all, nil
}

// BranchesOf names the branch each checkout path is on now, each asked of its
// own backend; a path that is no repository is absent from the answer.
func (c *Client) BranchesOf(ctx context.Context, paths []string) (map[string]string, error) {
	var all map[string]string
	for _, p := range c.split(paths) {
		got, err := callMethod(ctx, p.client, api.ProjectBranchesOf, api.PathsOptions{Paths: p.keys})
		if err != nil {
			return nil, err
		}
		if all == nil {
			all = make(map[string]string, len(got))
		}
		for path, branch := range got {
			all[p.client.key(path)] = branch
		}
	}
	return all, nil
}
