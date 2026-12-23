package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ownCheckouts keeps the listed entries that are checkouts of the repository at
// projectPath. git lists whatever directory an entry under .git/worktrees
// names, and a confined agent writes there, so the directory has to say it too.
func ownCheckouts(projectPath string, listed []Worktree) ([]Worktree, error) {
	common, err := os.Stat(GitCommonDir(projectPath))
	if err != nil {
		return nil, fmt.Errorf("find the repository of %s: %w", projectPath, err)
	}
	return slices.DeleteFunc(listed, func(wt Worktree) bool { return !checkoutOf(wt.Path, common) }), nil
}

// checkoutOf reports whether path's own .git leads to the repository whose
// common directory is common. It is read here and not asked of git, which
// answers for a repository around path, and by a configuration the agent writes.
func checkoutOf(path string, common os.FileInfo) bool {
	gitDir, err := gitDirOf(path)
	if err != nil {
		return false
	}
	isCommon := func(dir string) bool {
		info, err := os.Stat(dir)
		return err == nil && os.SameFile(info, common)
	}
	entries := filepath.Dir(gitDir)
	return isCommon(gitDir) || filepath.Base(entries) == "worktrees" && isCommon(filepath.Dir(entries))
}

// gitDirOf is the metadata directory path's own .git is or, in a linked
// worktree, names.
func gitDirOf(path string) (string, error) {
	link := filepath.Join(path, ".git")
	info, err := os.Stat(link)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return canonicalPath(link), nil
	}
	// Opening a pipe left there would wait forever.
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is no file", link)
	}
	content, err := os.ReadFile(link)
	if err != nil {
		return "", err
	}
	dir, ok := strings.CutPrefix(strings.TrimRight(string(content), "\r\n"), "gitdir: ")
	if !ok {
		return "", fmt.Errorf("%s names no git directory", link)
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(path, dir)
	}
	return canonicalPath(dir), nil
}

// refuseForeign is an error when a directory that is no checkout of the
// repository is registered as holding branch name: a branch created under that
// name would not be the checkout the caller asked for.
func refuseForeign(projectPath, name string) error {
	out, err := runGit(projectPath, "worktree", "list", "--porcelain")
	if err != nil {
		return err
	}
	listed := parseCheckouts(out)
	own, err := ownCheckouts(projectPath, slices.Clone(listed))
	if err != nil {
		return err
	}
	for _, wt := range listed {
		if !strings.EqualFold(wt.Name, name) || slices.Contains(own, wt) {
			continue
		}
		// One whose directory is gone is a stale entry, which a prune drops.
		if _, err := os.Stat(wt.Path); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%q is registered at %s, which is not a worktree of this repository, so lich will not open it.", wt.Name, wt.Path)
		}
	}
	return nil
}
