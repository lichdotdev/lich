package project

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/relpath"
)

// GitChanges reads every uncommitted file of the repository opts.Path is in,
// with how much of it the index holds and its lines against HEAD.
func (s *Service) GitChanges(ctx context.Context, opts api.PathOptions) (api.GitChanges, error) {
	top, err := repoTop(opts.Path)
	if err != nil {
		return api.GitChanges{}, err
	}
	out, err := readGit(top, "status", "--porcelain=v2", "--branch", "--untracked-files=all", "-z")
	if err != nil {
		return api.GitChanges{}, err
	}
	base := parseWorkTree(out).base
	stat, err := readGit(top, "diff", "--numstat", "-z", "-M", "--no-ext-diff", base, "--")
	if err != nil {
		return api.GitChanges{}, err
	}
	counts := map[string]FileLines{}
	parseNumstat(stat, counts)
	files := []api.GitChange{}
	for _, c := range parseChanges(out) {
		if n, ok := counts[c.Path]; ok {
			c.Added, c.Deleted, c.Binary = n.Added, n.Removed, n.Binary
		} else if c.State == api.FileUntracked {
			c.Added, c.Binary = untrackedLines(filepath.Join(top, filepath.FromSlash(c.Path)))
		}
		files = append(files, c)
	}
	slices.SortFunc(files, func(a, b api.GitChange) int { return strings.Compare(a.Path, b.Path) })
	return api.GitChanges{Files: files}, nil
}

// repoTop is the top of the work tree dir is in: GitChange paths and the
// pathspecs a stage takes are relative to it, wherever in the tree the
// window asked from.
func repoTop(dir string) (string, error) {
	out, err := runGit(dir, "rev-parse", "--show-toplevel")
	return strings.TrimSpace(out), err
}

// parseChanges reads porcelain v2's records into changes without counts, in
// git's order. The record shapes are the ones parseWorkTree reads; this one
// keeps what that one drops: deletions, the XY and a rename's old path.
func parseChanges(out string) []api.GitChange {
	var changes []api.GitChange
	records := strings.Split(out, "\x00")
	for i := 0; i < len(records); i++ {
		record := records[i]
		if record == "" {
			continue
		}
		switch record[0] {
		case '1':
			if f := strings.SplitN(record, " ", 9); len(f) == 9 {
				changes = append(changes, api.GitChange{Path: f[8], State: stateOf(f[1]), Staged: stagedOf(f[1])})
			}
		case '2':
			// The original path is the next record of its own.
			if f := strings.SplitN(record, " ", 10); len(f) == 10 && i+1 < len(records) {
				i++
				changes = append(changes, api.GitChange{Path: f[9], OldPath: records[i], State: api.FileRenamed, Staged: stagedOf(f[1])})
			}
		case 'u':
			if f := strings.SplitN(record, " ", 11); len(f) == 11 {
				changes = append(changes, api.GitChange{Path: f[10], State: api.FileConflict})
			}
		case '?':
			if _, path, ok := strings.Cut(record, " "); ok {
				changes = append(changes, api.GitChange{Path: path, State: api.FileUntracked})
			}
		}
	}
	return changes
}

// stateOf is an ordinary entry's state from its XY: a deletion on either side
// reads as deleted, staged as new as added, anything else as modified.
func stateOf(xy string) string {
	switch {
	case strings.Contains(xy, "D"):
		return api.FileDeleted
	case strings.HasPrefix(xy, "A"):
		return api.FileAdded
	}
	return api.FileModified
}

// stagedOf reads XY's halves: X is the index against HEAD, Y the work tree
// against the index, '.' for no change.
func stagedOf(xy string) string {
	if len(xy) != 2 || xy[0] == '.' {
		return api.GitStagedNone
	}
	if xy[1] == '.' {
		return api.GitStagedAll
	}
	return api.GitStagedPart
}

// untrackedLines is an untracked file's every line, added, and whether it is
// binary, which has no lines to count.
func untrackedLines(name string) (int, bool) {
	f, err := os.Open(name)
	if err != nil {
		return 0, false
	}
	head := make([]byte, 8000)
	n, _ := f.Read(head)
	_ = f.Close()
	if isBinary(head[:n]) {
		return 0, true
	}
	return countFileLines(name), false
}

var errNoFiles = errors.New("No files were named.")

// stagePaths checks opts' files and answers the repository top they are
// relative to.
func stagePaths(opts api.GitFilesOptions) (string, error) {
	if len(opts.Files) == 0 {
		// An empty pathspec list means the whole tree to add and restore.
		return "", errNoFiles
	}
	for _, rel := range opts.Files {
		if err := relpath.Validate(rel); err != nil {
			return "", err
		}
	}
	return repoTop(opts.Path)
}

// GitStage puts files into the index whole, a deletion included.
func (s *Service) GitStage(_ context.Context, opts api.GitFilesOptions) (api.None, error) {
	top, err := stagePaths(opts)
	if err != nil {
		return api.None{}, err
	}
	_, err = runGit(top, slices.Concat([]string{"--literal-pathspecs", "add", "-A", "--"}, opts.Files)...)
	return api.None{}, err
}

// GitUnstage takes files out of the index back to HEAD, or out of it
// altogether in a repository with no commit, leaving the work tree alone.
func (s *Service) GitUnstage(_ context.Context, opts api.GitFilesOptions) (api.None, error) {
	top, err := stagePaths(opts)
	if err != nil {
		return api.None{}, err
	}
	args := []string{"--literal-pathspecs", "restore", "--staged", "--"}
	if _, born := gitQuiet(top, "rev-parse", "--verify", "--quiet", "HEAD"); !born {
		args = []string{"--literal-pathspecs", "rm", "--cached", "-r", "--quiet", "--ignore-unmatch", "--"}
	}
	_, err = runGit(top, slices.Concat(args, opts.Files)...)
	return api.None{}, err
}

// GitCreateCommit commits the index with opts.Message, hooks and all, and
// answers the new HEAD.
func (s *Service) GitCreateCommit(ctx context.Context, opts api.GitCreateCommitOptions) (string, error) {
	cmd := commandContext(ctx, "git", "-C", opts.Path, "commit", "-F", "-")
	cmd.Stdin = strings.NewReader(opts.Message)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", commitFailure(stdout.String(), stderr.String(), err)
	}
	out, err := runGit(opts.Path, "rev-parse", "HEAD")
	return strings.TrimSpace(out), err
}

// commitFailure is git's own word for a refused commit, unlike gitFailure: a
// hook's output is the one thing that says what to fix, and the person wrote
// the hook. git says "nothing to commit" on stdout, the rest on stderr.
func commitFailure(stdout, stderr string, runErr error) error {
	logToolFailure("git", []string{"commit"}, stderr+stdout, runErr)
	return gitOwnFailure(stdout, stderr, runErr)
}

// gitOwnFailure is git's own words for a failure, out of stderr, else stdout.
func gitOwnFailure(stdout, stderr string, runErr error) error {
	// Not the gitFailures table: a hook's words can match one of its entries
	// and be replaced by a cause that is not theirs.
	if missingTool(stderr, runErr) {
		return errors.New(gitMessage(stderr, runErr))
	}
	if text := cleanGitOutput(stderr); text != "" {
		return errors.New(text)
	}
	if text := cleanGitOutput(stdout); text != "" {
		return errors.New(text)
	}
	return errors.New(gitMessage("", runErr))
}

// cleanGitOutput is text without git's hint lines and fatal:/error: prefixes.
func cleanGitOutput(text string) string {
	var lines []string
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(line, "hint:") {
			continue
		}
		for _, prefix := range []string{"fatal: ", "error: "} {
			line = strings.TrimPrefix(line, prefix)
		}
		lines = append(lines, line)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// StagedDiff is what the index at path holds against HEAD as a patch, and
// the subjects of up to n recent commits, newest first: what an agent reads to
// write a commit message for it.
func StagedDiff(path string, n int) (diff string, subjects []string, err error) {
	diff, err = readGit(path, "diff", "--cached", "--no-color", "--no-ext-diff")
	if err != nil {
		return "", nil, err
	}
	// A repository with no commit has no log: no subjects, not a failure.
	log, _ := gitQuiet(path, "log", "-n", strconv.Itoa(n), "--format=%s")
	return diff, splitLines(log), nil
}
