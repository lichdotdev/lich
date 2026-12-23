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

// OwnCommonDir is GitCommonDir for a directory whose repository also answers
// for it, and an error when it does not: what a checkout's .git says is a
// confined agent's to write, and must not reach another repository. It is ""
// outside a repository.
func OwnCommonDir(dir string) (string, error) {
	path := GitCommonDir(dir)
	if path == "" {
		return "", nil
	}
	common, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("read the repository of %s: %w", dir, err)
	}
	for top := canonicalPath(dir); ; top = filepath.Dir(top) {
		if link, err := os.Lstat(filepath.Join(top, ".git")); err == nil {
			if ownedBy(top, link, common) {
				return path, nil
			}
			break
		}
		// A bare repository is its own common directory.
		if isDir(top, common) {
			return path, nil
		}
		if filepath.Dir(top) == top {
			break
		}
	}
	return "", fmt.Errorf("%s uses the git repository at %s, which does not name it as a checkout, so lich will not use it. If you moved this checkout yourself, run git worktree repair in it.", dir, path)
}

// ownedBy reports whether the repository at common has top, whose .git is link,
// for a checkout.
func ownedBy(top string, link, common os.FileInfo) bool {
	gitDir, err := gitDirOf(top)
	if err != nil {
		return false
	}
	if link.IsDir() {
		return isDir(gitDir, common)
	}
	if isDir(gitDir, common) {
		// A separate git directory or a submodule's names no checkout. One
		// that is the .git of a directory is that directory's.
		other, err := os.Lstat(filepath.Join(filepath.Dir(gitDir), ".git"))
		return errors.Is(err, fs.ErrNotExist) || err == nil && !os.SameFile(other, common)
	}
	if !linkedTo(gitDir, common) {
		return false
	}
	back, err := os.ReadFile(filepath.Join(gitDir, "gitdir"))
	if err != nil {
		return false
	}
	own, err := os.Stat(top)
	return err == nil && isDir(filepath.Dir(pathIn(gitDir, string(back))), own)
}

// isDir reports whether path is the directory info describes.
func isDir(path string, info os.FileInfo) bool {
	got, err := os.Stat(path)
	return err == nil && os.SameFile(got, info)
}

// linkedTo reports whether gitDir is a linked worktree's entry in the
// repository at common.
func linkedTo(gitDir string, common os.FileInfo) bool {
	entries := filepath.Dir(gitDir)
	return filepath.Base(entries) == "worktrees" && isDir(filepath.Dir(entries), common)
}

// pathIn is the path a git link file in dir holds, relative to dir or not.
func pathIn(dir, content string) string {
	path := strings.TrimRight(content, "\r\n")
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	return path
}

// ownCheckouts keeps the listed entries that are checkouts of the repository at
// projectPath. git lists whatever directory an entry under .git/worktrees
// names, and a confined agent writes there, so the directory has to say it too.
func ownCheckouts(projectPath string, listed []Worktree) ([]Worktree, error) {
	path, err := OwnCommonDir(projectPath)
	if err != nil {
		return nil, err
	}
	common, err := os.Stat(path)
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
	return err == nil && (isDir(gitDir, common) || linkedTo(gitDir, common))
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
	dir, ok := strings.CutPrefix(string(content), "gitdir: ")
	if !ok {
		return "", fmt.Errorf("%s names no git directory", link)
	}
	return canonicalPath(pathIn(path, dir)), nil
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
