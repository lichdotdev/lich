package backend

import (
	"context"

	"github.com/lichdotdev/lich/api"
)

type (
	PullRequestForm       = api.PullRequestForm
	NewPullRequestOptions = api.NewPullRequestOptions
	NewPullRequest        = api.NewPullRequest
	GitWrittenPullRequest = api.GitWrittenPullRequest
)

func (c *Client) PullRequestForm(ctx context.Context, path, base string) (PullRequestForm, error) {
	return callMethod(ctx, c, api.ProjectPullRequestForm, api.PullRequestFormOptions{Path: path, Base: base})
}

func (c *Client) SubmitPullRequest(ctx context.Context, opts NewPullRequestOptions) (NewPullRequest, error) {
	return callMethod(ctx, c, api.ProjectSubmitPullRequest, opts)
}

func (c *Client) GitWritePullRequest(ctx context.Context, opts api.GitWritePullRequestOptions) (GitWrittenPullRequest, error) {
	return callMethod(ctx, c, api.ProjectGitWritePullRequest, opts)
}
