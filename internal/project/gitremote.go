package project

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/gitutil"
)

// gitRemoteTimeout bounds a push or a pull: a remote that has not answered
// by then is not going to be waited for with a button spinning.
const gitRemoteTimeout = 2 * time.Minute

// publishRemote is where a branch with no upstream is published. A
// repository with several remotes still publishes to origin, the one clone
// names.
const publishRemote = "origin"

// GitPush sends the checked out branch to its upstream. A rejected push
// answers git's words; nothing is forced.
func (s *Service) GitPush(ctx context.Context, opts api.PathOptions) (api.None, error) {
	return api.None{}, gitRemote(ctx, opts.Path, "push")
}

// GitPublish pushes the checked out branch to origin and makes that its
// upstream.
func (s *Service) GitPublish(ctx context.Context, opts api.PathOptions) (api.None, error) {
	branch, err := runGit(opts.Path, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return api.None{}, errors.New("HEAD is not on a branch.")
	}
	return api.None{}, gitRemote(ctx, opts.Path, "push", "--set-upstream", publishRemote, strings.TrimSpace(branch))
}

// GitPull brings the upstream's commits in when that is a fast-forward, and
// refuses otherwise: a merge goes through the panel's own merge, where its
// conflicts can be resolved.
func (s *Service) GitPull(ctx context.Context, opts api.PathOptions) (api.None, error) {
	return api.None{}, gitRemote(ctx, opts.Path, "pull", "--ff-only", "--no-rebase")
}

// gitRemote runs a git command that talks to a remote, with no prompt for a
// credential nobody can answer, and answers git's own words when it fails.
func gitRemote(ctx context.Context, dir string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, gitRemoteTimeout)
	defer cancel()
	cmd := commandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = gitutil.NoPrompt(cmd.Env)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		logToolFailure("git", args[:1], stderr.String()+stdout.String(), err)
		if ctx.Err() != nil {
			return errors.New("The remote did not answer in time.")
		}
		return gitOwnFailure(stdout.String(), stderr.String(), err)
	}
	return nil
}
