package project

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// HeadCommit is the commit checked out at path, "" when git answers none.
func (s *Service) HeadCommit(path string) string {
	out, _ := gitQuiet(path, "rev-parse", "--verify", "--quiet", "HEAD")
	return strings.TrimSpace(out)
}

// MergeCollisions is the files in which checkout's work, uncommitted work
// included, conflicts with base now that the branch at commit merged into it.
// Only files that branch changed count: a conflict with older work on base is
// not this merge's news. Nil when there is none, when checkout is another
// repository, or when it is already merging.
//
// It reaches the network, since the merge happened on the forge. The conflicts
// are read against base rather than against commit: a squashed branch stays a
// stranger to a checkout that already pulled it.
func (s *Service) MergeCollisions(checkout, commit, base string) []string {
	if _, known := gitQuiet(checkout, "cat-file", "-e", commit+"^{commit}"); !known {
		return nil
	}
	if mergingFrom(checkout) != "" {
		return nil
	}
	if err := fetchBase(checkout, "origin", base); err != nil {
		slog.Debug("project: fetch a merged base", "checkout", checkout, "base", base, "err", err)
	}
	ref := "refs/remotes/origin/" + base
	theirs := branchFiles(checkout, commit, ref)
	if len(theirs) == 0 {
		return nil
	}
	conflicts, ok := mergeConflicts(checkout, ref, workSnapshot(checkout))
	if !ok {
		return nil
	}
	files := append(conflicts, untrackedOn(checkout, ref)...)
	files = slices.DeleteFunc(files, func(f string) bool { return !slices.Contains(theirs, f) })
	slices.Sort(files)
	return slices.Compact(files)
}

// branchFiles is the files the branch at commit changed since it left base. A
// merge that was not squashed put commit itself on base, so nothing is left to
// compare there, and the files are the ones changed since it left checkout.
func branchFiles(checkout, commit, base string) []string {
	fork, ok := gitQuiet(checkout, "merge-base", commit, base)
	if ok && strings.TrimSpace(fork) == commit {
		fork, ok = gitQuiet(checkout, "merge-base", commit, "HEAD")
	}
	if !ok {
		return nil
	}
	out, _ := gitQuiet(checkout, "diff", "--name-only", "--no-relative", "--no-renames", "-z", strings.TrimSpace(fork), commit)
	return nulPaths(out)
}

// untrackedOn is the files untracked in checkout that ref has: a merge would
// refuse to write over them, and merge-tree, which reads commits, misses them.
func untrackedOn(checkout, ref string) []string {
	out, _ := gitQuiet(checkout, "ls-files", "--others", "--exclude-standard", "--full-name", "-z", "--", ":/")
	untracked := nulPaths(out)
	if len(untracked) == 0 {
		return nil
	}
	out, _ = gitQuiet(checkout, "ls-tree", "-r", "--full-tree", "--name-only", "-z", ref)
	onRef := map[string]bool{}
	for _, path := range nulPaths(out) {
		onRef[path] = true
	}
	return slices.DeleteFunc(untracked, func(f string) bool { return !onRef[f] })
}

// workSnapshot is a commit of checkout's tracked files as they are on disk,
// HEAD when nothing is uncommitted or git cannot write one. It is made from a
// copy of the index: stash create refreshes the index it reads under
// index.lock, which an agent's own commit at that moment would fail on.
func workSnapshot(checkout string) string {
	const clean = "HEAD"
	index, ok := gitQuiet(checkout, "rev-parse", "--path-format=absolute", "--git-path", "index")
	if !ok {
		return clean
	}
	dir, err := os.MkdirTemp("", "lich-index-")
	if err != nil {
		slog.Warn("project: snapshot a checkout", "checkout", checkout, "err", err)
		return clean
	}
	defer func() { _ = os.RemoveAll(dir) }()
	raw, err := os.ReadFile(strings.TrimRight(index, "\r\n"))
	if err != nil {
		return clean
	}
	private := filepath.Join(dir, "index")
	if err := os.WriteFile(private, raw, 0o600); err != nil {
		slog.Warn("project: snapshot a checkout", "checkout", checkout, "err", err)
		return clean
	}
	cmd := command("git", "-C", checkout, "stash", "create")
	cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+private)
	out, err := cmd.Output()
	if snapshot := strings.TrimSpace(string(out)); err == nil && snapshot != "" {
		return snapshot
	}
	return clean
}

func nulPaths(out string) []string {
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 })
}
