package project

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/relpath"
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
func (s *Service) SetClosedSessions(count func(projectID string) (map[string]int, error)) {
	s.closedSessions = count
}

// SetOpenCheckouts wires the directories open projects and sessions sit in,
// none of which CleanUpWorktree removes.
func (s *Service) SetOpenCheckouts(list func() ([]string, error)) {
	s.openCheckouts = list
}

// Worktrees reads every linked worktree of the project at opts.Path, one with
// no branch included. The main checkout and the project's own directory are not
// listed: neither is removable from the project.
func (s *Service) Worktrees(ctx context.Context, opts api.WorktreeFactsOptions) ([]api.WorktreeFacts, error) {
	facts, base, err := s.linkedWorktrees(ctx, opts.Path)
	if err != nil {
		return nil, err
	}
	if s.closedSessions != nil {
		closed, err := s.closedSessions(opts.ProjectID)
		if err != nil {
			return nil, err
		}
		for i := range facts {
			facts[i].ClosedSessions = closed[facts[i].Path]
		}
	}
	slots := make(chan struct{}, worktreeReads)
	var wg sync.WaitGroup
	for i := range facts {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			readWorktreeFacts(ctx, &facts[i], base)
		})
	}
	wg.Wait()
	return facts, ctx.Err()
}

// linkedWorktrees lists the worktrees of the project at path with what git
// keeps of them in the repository, and the commit of the base to read them
// against, "" for none.
func (s *Service) linkedWorktrees(ctx context.Context, path string) (facts []api.WorktreeFacts, base string, err error) {
	facts = []api.WorktreeFacts{}
	// A project that is no repository has none, which is no failure.
	if GitCommonDir(path) == "" {
		return facts, "", nil
	}
	out, err := runGit(path, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, "", err
	}
	// The base BaseStatus reads a checkout against.
	base, _ = gitQuietContext(ctx, path, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/HEAD")
	baseName, _ := gitQuietContext(ctx, path, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
	own, registered := canonicalPath(path), s.registeredWorktrees(out)
	for _, wt := range parseWorktreeFacts(out) {
		// git keeps listing a worktree whose directory is gone until it prunes.
		if wt.Path == own || !s.exists(wt.Path) {
			continue
		}
		wt.Adopted, wt.Base = s.worktreeAdopted(wt.Path), strings.TrimSpace(baseName)
		wt.Contains = nestedIn(wt.Path, registered)
		facts = append(facts, wt)
	}
	return facts, strings.TrimSpace(base), nil
}

// CleanUpWorktree removes a worktree picked off the list, its branch kept, once
// it read it again: what the list said may no longer hold. Anything a removal
// would lose refuses it, and nothing forces it.
func (s *Service) CleanUpWorktree(ctx context.Context, opts api.CleanUpWorktreeOptions) (api.None, error) {
	if err := s.worktreeKept(ctx, opts); err != nil {
		return api.None{}, fmt.Errorf("%s was kept: %w", filepath.Base(opts.WorktreePath), err)
	}
	return s.RemoveWorktree(ctx, api.RemoveWorktreeOptions{ProjectPath: opts.ProjectPath, WorktreePath: opts.WorktreePath})
}

// worktreeKept is why the worktree has to stay, nil when it can go.
func (s *Service) worktreeKept(ctx context.Context, opts api.CleanUpWorktreeOptions) error {
	list, base, err := s.linkedWorktrees(ctx, opts.ProjectPath)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(wt api.WorktreeFacts) bool { return wt.Path == canonicalPath(opts.WorktreePath) })
	if i < 0 {
		return errors.New("it is not one of this project's worktrees")
	}
	wt := list[i]
	open, err := s.openUnder(wt.Path)
	if err != nil {
		return err
	}
	readWorktreeFacts(ctx, &wt, base)
	switch {
	case open:
		return errors.New("a session or a project is open in it")
	case wt.Changes > 0:
		return errors.New("it has uncommitted files")
	case wt.Error != "":
		return errors.New(wt.Error)
	case wt.Head != opts.Head:
		return errors.New("its commit changed since it was listed")
	case wt.Branch == "" && wt.Ahead > 0:
		return s.looseCommitsMerged(ctx, opts.ProjectPath, wt.Head)
	}
	return nil
}

// openUnder is whether an open project or session sits in path.
func (s *Service) openUnder(path string) (bool, error) {
	if s.openCheckouts == nil {
		return false, nil
	}
	open, err := s.openCheckouts()
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(open, func(dir string) bool { return holds(path, canonicalPath(dir)) }), nil
}

// Holds is whether path is the directory at root or under it, links resolved.
func Holds(root, path string) bool { return holds(canonicalPath(root), canonicalPath(path)) }

// holds is whether path is root or under it, both canonical.
func holds(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && !relpath.Escapes(rel)
}

// registeredWorktrees reads the directories that exist off `git worktree list
// --porcelain`, the main checkout's included.
func (s *Service) registeredWorktrees(out string) []string {
	var paths []string
	for line := range strings.SplitSeq(out, "\n") {
		if path, ok := strings.CutPrefix(line, "worktree "); ok && s.exists(path) {
			paths = append(paths, canonicalPath(path))
		}
	}
	return paths
}

// nestedIn is the first of paths inside the worktree at root, "" for none.
func nestedIn(root string, paths []string) string {
	if i := slices.IndexFunc(paths, func(p string) bool { return p != root && holds(root, p) }); i >= 0 {
		return paths[i]
	}
	return ""
}

// uncommitted counts the files with uncommitted work in the checkout at path,
// new ones included whatever status.showUntrackedFiles says: git's own check
// before a removal follows that setting, and deletes what it hides.
func uncommitted(path string) (int, error) {
	out, err := readGit(path, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return 0, err
	}
	return len(splitLines(out)), nil
}

// uncommittedFiles names what uncommitted counts, a new folder's files one by
// one: a folder's name alone would hide a file that joined it later.
func uncommittedFiles(path string) ([]string, error) {
	out, err := readGit(path, "status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	files := []string{}
	entries := strings.Split(out, "\x00")
	for i := 0; i < len(entries); i++ {
		state, file, ok := cutStatus(entries[i])
		if !ok {
			continue
		}
		files = append(files, file)
		if strings.ContainsAny(state, "RC") {
			i++ // the name it had before is an entry of its own
		}
	}
	return files, nil
}

// cutStatus splits a `git status --porcelain -z` entry, "XY name".
func cutStatus(entry string) (state, file string, ok bool) {
	const nameAt = 3
	if len(entry) <= nameAt {
		return "", "", false
	}
	return entry[:nameAt-1], entry[nameAt:], true
}

// looseCommitsMerged fails unless head, which no branch holds, is in a merged
// pull request: nothing else would reach it once its worktree is gone.
func (s *Service) looseCommitsMerged(ctx context.Context, path, head string) error {
	merged, err := s.MergedPullRequests(ctx, api.CommitsOptions{Path: path, Commits: []string{head}})
	if err != nil {
		return err
	}
	if _, ok := merged[head]; !ok {
		return errors.New("its commits are on no branch and in no merged pull request")
	}
	return nil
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

// readWorktreeFacts fills what git has to walk the worktree or its history for,
// and Error when it could not.
func readWorktreeFacts(ctx context.Context, wt *api.WorktreeFacts, base string) {
	if err := ctx.Err(); err != nil {
		wt.Error = err.Error()
		return
	}
	var err error
	if wt.Changes, err = uncommitted(wt.Path); err != nil {
		wt.Error = errWorktreeUnread.Error()
		return
	}
	if base == "" {
		wt.Error = errNoWorktreeBase.Error()
		return
	}
	// The other way round: what the worktree has and the base does not.
	var ok bool
	if wt.Ahead, _, ok = commitsBehind(wt.Path, wt.Head, base); !ok {
		wt.Error = errWorktreeUnread.Error()
	}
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
