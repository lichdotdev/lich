package main

import (
	"context"
	"slices"

	"github.com/lichdotdev/lich/native/backend"
)

// setSessionPRs keeps the backend's word on each session's pull requests
// (api.SessionPullRequestsEvent), by session, newest first as it comes; every
// badge reads it through viewOf, and only the event and the first load write it.
// It takes server's whole list ("" for the window's own backend), in place of
// the one it sent before.
func (m *model) setSessionPRs(server string, list []backend.SessionPullRequest) {
	m.mu.Lock()
	if m.prLinks == nil {
		m.prLinks = map[string][]backend.SessionPullRequest{}
	}
	forgetServer(m.prLinks, server)
	for _, l := range list {
		m.prLinks[l.Session] = append(m.prLinks[l.Session], l)
	}
	m.mu.Unlock()
	m.invalidate()
}

func (m *model) loadSessionPRs(ctx context.Context, client *backend.Client) error {
	list, err := client.SessionPullRequests(ctx)
	if err == nil {
		list, err = keyed(client.Server(), list, keyNames{"session"})
	}
	if err != nil {
		return err
	}
	m.setSessionPRs(client.Server(), list)
	return nil
}

// pickSessionPR is the pull request a session's badges show and what else it
// has. The newest hand link wins over the branch's, which is never shown once
// unlinked; others are the rest of the links and the branch's, for a tooltip.
func pickSessionPR(branch *backend.PullRequest, links []backend.SessionPullRequest) (shown *backend.PullRequest, link *backend.SessionPullRequest, others []*backend.PullRequest) {
	hidden := false
	for i := range links {
		l := &links[i]
		switch {
		case !l.Linked:
			hidden = hidden || (branch != nil && l.URL == branch.URL)
		case l.PR == nil:
		case link == nil:
			shown, link = l.PR, l
		default:
			others = append(others, l.PR)
		}
	}
	linked := func(l backend.SessionPullRequest) bool { return l.Linked && l.URL == branch.URL }
	switch {
	case branch == nil || hidden:
	case link == nil:
		shown = branch
	case !slices.ContainsFunc(links, linked):
		others = append(others, branch)
	}
	return shown, link, others
}
