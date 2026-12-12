package backend

import (
	"context"

	"github.com/lichdotdev/lich/api"
)

type Worktree = api.Worktree

type Branches = api.Branches

type BaseFreshness = api.BaseFreshness

type Issue = api.Issue

func (c *Client) ListBranches(ctx context.Context, path string) (Branches, error) {
	return callMethod(ctx, c, api.ProjectListBranches, api.PathOptions{Path: path})
}

// BaseFreshness fetches branch's upstream first, so it waits on the network
// for up to the backend's fetch budget.
func (c *Client) BaseFreshness(ctx context.Context, path, branch string) (BaseFreshness, error) {
	return callMethod(ctx, c, api.ProjectBaseFreshness, api.PathBranchOptions{Path: path, Branch: branch})
}

// CreateWorktree checks a new branch name out off base; a remote base is
// fetched first. seedFrom is the checkout about to be carried in, empty for
// none.
func (c *Client) CreateWorktree(ctx context.Context, projectPath, projectID, name, base string, baseIsRemote bool, seedFrom string) (*Worktree, error) {
	return callMethod(ctx, c, api.ProjectCreateWorktree, api.CreateWorktreeOptions{ProjectPath: projectPath, ProjectID: projectID, Name: name, Base: base, BaseIsRemote: baseIsRemote, SeedFrom: seedFrom})
}

// CarryUncommitted copies src's uncommitted work onto dst.
func (c *Client) CarryUncommitted(ctx context.Context, src, dst string) error {
	_, err := callMethod(ctx, c, api.ProjectCarryUncommitted, api.CarryUncommittedOptions{Src: src, Dst: dst})
	return err
}

// Issue resolves a GitHub issue through gh.
func (c *Client) Issue(ctx context.Context, path string, number int) (Issue, error) {
	return callMethod(ctx, c, api.ProjectIssue, api.NumberOptions{Path: path, Number: number})
}

// Reference reads the issue or pull request #number of path's repository.
func (c *Client) Reference(ctx context.Context, path string, number int) (api.Ref, error) {
	return callMethod(ctx, c, api.ProjectReference, api.NumberOptions{Path: path, Number: number})
}

// References lists the issues and pull requests of path's repository touched last.
func (c *Client) References(ctx context.Context, path string) ([]api.Ref, error) {
	return callMethod(ctx, c, api.ProjectReferences, api.PathOptions{Path: path})
}

// ReopenWorktreeSession brings back the session parked on path under
// newSessionID, nil when none is parked there.
func (c *Client) ReopenWorktreeSession(ctx context.Context, projectID, path, newSessionID string) (*Session, error) {
	return callMethod(ctx, c, api.StoreReopenWorktreeSession, api.ReopenWorktreeSessionOptions{ProjectID: projectID, Path: path, NewSessionID: newSessionID})
}

// AddSessionWithSandbox is AddSession with the sandbox answer the session was
// opened with: "on", "off", or "" to leave it to the provider's rung.
func (c *Client) AddSessionWithSandbox(ctx context.Context, projectID, sessionID, label, kind, path string, nextSeq int, sandbox string) error {
	_, err := callMethod(ctx, c, api.StoreAddSession, api.AddSessionOptions{ProjectID: projectID, SessionID: sessionID, Label: label, Kind: kind, Path: path, NextSeq: nextSeq, Sandbox: sandbox})
	return err
}

// Worktrees reads the linked worktrees of the project at path.
func (c *Client) Worktrees(ctx context.Context, projectID, path string) ([]api.WorktreeFacts, error) {
	return callMethod(ctx, c, api.ProjectWorktrees, api.WorktreeFactsOptions{ProjectID: projectID, Path: path})
}

// NestedWorktree is the path of another worktree inside the one at path, ""
// for none.
func (c *Client) NestedWorktree(ctx context.Context, path string) (string, error) {
	return callMethod(ctx, c, api.ProjectNestedWorktree, api.PathOptions{Path: path})
}

// CleanUpWorktree removes the worktree at path, listed at commit head, unless
// something in it would be lost.
func (c *Client) CleanUpWorktree(ctx context.Context, projectPath, path, head string) error {
	_, err := callMethod(ctx, c, api.ProjectCleanUpWorktree, api.CleanUpWorktreeOptions{ProjectPath: projectPath, WorktreePath: path, Head: head})
	return err
}

// WorktreeSize walks the worktree at path and adds up its files.
func (c *Client) WorktreeSize(ctx context.Context, path string) (int64, error) {
	return callMethod(ctx, c, api.ProjectWorktreeSize, api.PathOptions{Path: path})
}

// MergedPullRequests is the merged pull request of each commit that has one, by
// commit.
func (c *Client) MergedPullRequests(ctx context.Context, path string, commits []string) (map[string]PullRequest, error) {
	return callMethod(ctx, c, api.ProjectMergedPullRequests, api.CommitsOptions{Path: path, Commits: commits})
}

// Ready reports whether session id sits at a prompt that can take input.
func (c *Client) Ready(ctx context.Context, id string) (bool, error) {
	return callMethod(ctx, c, api.TerminalReady, api.SessionIDOptions{ID: id})
}
