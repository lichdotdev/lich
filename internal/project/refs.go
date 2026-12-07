package project

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/lichdotdev/lich/api"
)

// refListLimit is how many of the latest issues and pull requests the
// composer's # list holds: one page of the forge's API, its maximum.
const refListLimit = 100

// Reference reads the issue or pull request #opts.Number of the checkout's repository.
func (s *Service) Reference(_ context.Context, opts api.NumberOptions) (api.Ref, error) {
	if opts.Number <= 0 {
		return api.Ref{}, fmt.Errorf("%d is not an issue number.", opts.Number)
	}
	return s.forgeOf(opts.Path).ref(opts.Path, opts.Number)
}

// References lists the issues and pull requests of the checkout's repository touched
// last, the newest first.
func (s *Service) References(_ context.Context, opts api.PathOptions) ([]api.Ref, error) {
	return s.forgeOf(opts.Path).refs(opts.Path)
}

// ghRef is GitHub's issues endpoint item, which answers for pull requests too:
// pull_request is set on one, and its merged_at tells merged from closed.
type ghRef struct {
	Number      int    `json:"number"`
	Title       string `json:"title"`
	State       string `json:"state"`
	StateReason string `json:"state_reason"`
	Draft       bool   `json:"draft"`
	URL         string `json:"html_url"`
	UpdatedAt   string `json:"updated_at"`
	User        struct {
		Login string `json:"login"`
	} `json:"user"`
	PullRequest *struct {
		MergedAt *string `json:"merged_at"`
	} `json:"pull_request"`
}

func (r ghRef) ref() api.Ref {
	out := api.Ref{Number: r.Number, Pull: r.PullRequest != nil, Title: r.Title, URL: r.URL,
		Author: r.User.Login, UpdatedAt: r.UpdatedAt, State: api.RefOpen}
	switch {
	case r.State == "open" && out.Pull && r.Draft:
		out.State = api.RefDraft
	case r.State == "open":
	case out.Pull && r.PullRequest.MergedAt != nil:
		out.State = api.RefMerged
	case out.Pull:
		out.State = api.RefClosed
	case r.StateReason == "not_planned":
		out.State = api.RefNotPlanned
	default:
		out.State = api.RefDone
	}
	return out
}

// ref and refs ask the REST issues endpoint rather than gh issue and gh pr:
// it is the one call that answers a number without knowing which of the two
// it is. gh fills {owner}/{repo} from the checkout's remote.
func (g githubForge) ref(path string, number int) (api.Ref, error) {
	out, err := g.s.gh(issueReadTimeout, path, "api", "repos/{owner}/{repo}/issues/"+strconv.Itoa(number))
	if err != nil {
		return api.Ref{}, err
	}
	var r ghRef
	if err := json.Unmarshal(out, &r); err != nil {
		return api.Ref{}, errUnreadableAnswer(err)
	}
	return r.ref(), nil
}

func (g githubForge) refs(path string) ([]api.Ref, error) {
	out, err := g.s.gh(issueReadTimeout, path, "api",
		"repos/{owner}/{repo}/issues?state=all&sort=updated&per_page="+strconv.Itoa(refListLimit))
	if err != nil {
		return nil, err
	}
	var items []ghRef
	if err := json.Unmarshal(out, &items); err != nil {
		return nil, errUnreadableAnswer(err)
	}
	refs := make([]api.Ref, 0, len(items))
	for _, it := range items {
		refs = append(refs, it.ref())
	}
	return refs, nil
}

// glabIssue is the little of a GitLab issue a Ref needs. A merge request is
// !number on GitLab, so #number only ever names an issue there.
type glabIssue struct {
	IID       int    `json:"iid"`
	Title     string `json:"title"`
	State     string `json:"state"`
	URL       string `json:"web_url"`
	UpdatedAt string `json:"updated_at"`
	Author    struct {
		Username string `json:"username"`
	} `json:"author"`
}

func (i glabIssue) ref() api.Ref {
	state := api.RefOpen
	if i.State == "closed" {
		// GitLab keeps no reason an issue was closed for
		state = api.RefDone
	}
	return api.Ref{Number: i.IID, State: state, Title: i.Title, URL: i.URL, Author: i.Author.Username, UpdatedAt: i.UpdatedAt}
}

func (g gitlabForge) ref(path string, number int) (api.Ref, error) {
	out, err := g.run(issueReadTimeout, path, "issue", "view", strconv.Itoa(number), "-F", "json")
	if err != nil {
		return api.Ref{}, err
	}
	var i glabIssue
	if err := json.Unmarshal(out, &i); err != nil {
		return api.Ref{}, errUnreadableGitLab(err)
	}
	return i.ref(), nil
}

func (g gitlabForge) refs(path string) ([]api.Ref, error) {
	out, err := g.run(issueReadTimeout, path, "issue", "list", "--all", "--order", "updated_at", "--per-page", strconv.Itoa(refListLimit), "-F", "json")
	if err != nil {
		return nil, err
	}
	var items []glabIssue
	if err := json.Unmarshal(out, &items); err != nil {
		return nil, errUnreadableGitLab(err)
	}
	refs := make([]api.Ref, 0, len(items))
	for _, it := range items {
		refs = append(refs, it.ref())
	}
	return refs, nil
}
