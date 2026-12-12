package project

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
)

// worktreeReads bounds the worktrees read at once: each costs a git status over
// its whole tree, and a project can hold dozens.
const worktreeReads = 8

var (
	errWorktreeUnread = errors.New("git could not read this worktree")
	errNoWorktreeBase = errors.New("this repository has no default branch of origin to compare with")
)

// SetClosedSessions wires a project's closed sessions by the path they ran in,
// which a removal takes out of the history.
func (s *Service) SetClosedSessions(count func(projectID string) (map[string]api.ClosedSessionsAt, error)) {
	s.closedSessions = count
}

// Worktrees reads every linked worktree of the project at opts.Path, one with
// no branch included. The main checkout and the project's own directory are not
// listed: neither is removable from the project.
func (s *Service) Worktrees(ctx context.Context, opts api.WorktreeFactsOptions) ([]api.WorktreeFacts, error) {
	// A project that is no repository has none, which is no failure.
	if GitCommonDir(opts.Path) == "" {
		return []api.WorktreeFacts{}, nil
	}
	out, err := runGit(opts.Path, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	// The base BaseStatus reads a checkout against.
	base, _ := gitQuietContext(ctx, opts.Path, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/HEAD")
	baseName, _ := gitQuietContext(ctx, opts.Path, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
	base, baseName = strings.TrimSpace(base), strings.TrimSpace(baseName)
	var closed map[string]api.ClosedSessionsAt
	if s.closedSessions != nil {
		if closed, err = s.closedSessions(opts.ProjectID); err != nil {
			return nil, err
		}
	}
	own := canonicalPath(opts.Path)
	facts := []api.WorktreeFacts{}
	for _, wt := range parseWorktreeFacts(out) {
		// git keeps listing a worktree whose directory is gone until it prunes.
		if wt.Path == own || !s.exists(wt.Path) {
			continue
		}
		wt.Adopted, wt.ClosedSessions, wt.Base = s.worktreeAdopted(wt.Path), closed[wt.Path].Count, baseName
		wt.UsedAt = closed[wt.Path].ClosedAt
		facts = append(facts, wt)
	}
	slots := make(chan struct{}, worktreeReads)
	var wg sync.WaitGroup
	for i := range facts {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if err := readWorktreeFacts(ctx, &facts[i], base); err != nil {
				facts[i].Error = err.Error()
			}
		})
	}
	wg.Wait()
	return facts, ctx.Err()
}

// parseWorktreeFacts reads the linked worktrees off `git worktree list
// --porcelain`, whose first block is the main checkout.
func parseWorktreeFacts(out string) []api.WorktreeFacts {
	var linked []api.WorktreeFacts
	for block := range strings.SplitSeq(strings.TrimSpace(out), "\n\n") {
		var wt api.WorktreeFacts
		for line := range strings.SplitSeq(block, "\n") {
			key, value, _ := strings.Cut(line, " ")
			switch key {
			case "worktree":
				wt.Path = canonicalPath(value)
			case "HEAD":
				wt.Head = value
			case "branch":
				wt.Branch = strings.TrimPrefix(value, "refs/heads/")
			}
		}
		linked = append(linked, wt)
	}
	return linked[1:]
}

// readWorktreeFacts fills what git has to walk the worktree or its history for.
func readWorktreeFacts(ctx context.Context, wt *api.WorktreeFacts, base string) error {
	wt.UsedAt = max(wt.UsedAt, worktreeMovedAt(ctx, wt.Path))
	status, ok := gitQuietContext(ctx, wt.Path, "status", "--porcelain")
	if !ok {
		return errWorktreeUnread
	}
	wt.Changes = len(splitLines(status))
	if base == "" {
		return errNoWorktreeBase
	}
	// The other way round: what the worktree has and the base does not.
	if wt.Ahead, ok = commitsBehind(wt.Path, wt.Head, base); !ok {
		return errWorktreeUnread
	}
	return nil
}

// worktreeMovedAt is when the worktree's HEAD last moved (its creation, a
// commit, a checkout), in unix seconds: the last write to its reflog, or to its
// directory when git keeps none.
func worktreeMovedAt(ctx context.Context, path string) int64 {
	reflog, _ := gitQuietContext(ctx, path, "rev-parse", "--path-format=absolute", "--git-path", "logs/HEAD")
	info, err := os.Stat(strings.TrimSpace(reflog))
	if err != nil {
		if info, err = os.Stat(path); err != nil {
			return 0
		}
	}
	return info.ModTime().Unix()
}

// WorktreeSize adds up the files under opts.Path, ignored ones included. It
// walks the whole tree and stops when ctx ends; what it cannot read counts as
// nothing.
func (s *Service) WorktreeSize(ctx context.Context, opts api.PathOptions) (int64, error) {
	var total int64
	err := filepath.WalkDir(opts.Path, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if path == opts.Path {
				return err
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("The size of %s could not be read: %w", opts.Path, err)
	}
	return total, nil
}

// MergedPullRequests finds the merged pull request each of opts.Commits belongs
// to, by commit: a branch's name is used again by later work, and a commit is
// not. One with none is absent.
func (s *Service) MergedPullRequests(ctx context.Context, opts api.CommitsOptions) (map[string]PullRequest, error) {
	for _, c := range opts.Commits {
		if !isOID(c) {
			return nil, fmt.Errorf("invalid commit %q", c)
		}
	}
	if len(opts.Commits) == 0 {
		return map[string]PullRequest{}, nil
	}
	return s.forgeOf(opts.Path).mergedPullRequests(ctx, opts.Path, opts.Commits)
}

// mergedPullRequests asks GitLab commit by commit: it has no call for several.
// Only a merge request whose head is the commit counts, which is exactly what
// was merged; whether GitLab still names one a force push took it out of is not
// known here.
func (g gitlabForge) mergedPullRequests(ctx context.Context, path string, commits []string) (map[string]PullRequest, error) {
	merged := map[string]PullRequest{}
	for _, c := range commits {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		out, err := g.run(prReadTimeout, path, "api", "projects/:id/repository/commits/"+c+"/merge_requests")
		if errors.Is(err, errCommitNotOnForge) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var mrs []glabMR
		if err := json.Unmarshal(out, &mrs); err != nil {
			return nil, errUnreadableGitLab(err)
		}
		for _, mr := range mrs {
			if pr := mr.pullRequest(); mr.SHA == c && pr.State == prMerged {
				merged[c] = *pr
				break
			}
		}
	}
	return merged, nil
}

// mergedPullRequests asks for every commit in one query. GitHub drops a commit
// from a pull request a force push took it out of, so an answer covers the
// commit's whole history.
func (g githubForge) mergedPullRequests(_ context.Context, path string, commits []string) (map[string]PullRequest, error) {
	var query strings.Builder
	query.WriteString("query($owner:String!,$repo:String!){repository(owner:$owner,name:$repo){")
	for i, c := range commits {
		fmt.Fprintf(&query, `c%d:object(oid:"%s"){...on Commit{oid associatedPullRequests(first:10){nodes{%s}}}}`,
			i, c, strings.ReplaceAll(prBadgeFields, ",", " "))
	}
	query.WriteString("}}")
	out, err := g.s.gh(prReadTimeout, path, "api", "graphql", "-F", "owner={owner}", "-F", "repo={repo}", "-f", "query="+query.String())
	if err != nil {
		return nil, err
	}
	var answer struct {
		Data struct {
			Repository map[string]*struct {
				OID   string `json:"oid"`
				Pulls struct {
					Nodes []PullRequest `json:"nodes"`
				} `json:"associatedPullRequests"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out, &answer); err != nil {
		return nil, errUnreadableAnswer(err)
	}
	merged := map[string]PullRequest{}
	for _, c := range answer.Data.Repository {
		// A commit never pushed is null.
		if c == nil {
			continue
		}
		for _, pr := range c.Pulls.Nodes {
			if pr.State == prMerged {
				merged[c.OID] = pr
				break
			}
		}
	}
	return merged, nil
}

func (s *Service) reportWorktrees(projectPath string) {
	if s.emit != nil {
		events.Send(s.emit, api.WorktreesEvent, api.PathOptions{Path: projectPath})
	}
}
