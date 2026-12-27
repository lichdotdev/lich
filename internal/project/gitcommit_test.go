package project

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/testexec"
)

func writeTree(t *testing.T, dir, rel, content string) {
	t.Helper()
	name := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := testexec.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func changesOf(t *testing.T, path string) map[string]api.GitChange {
	t.Helper()
	got, err := new(Service).GitChanges(context.Background(), api.PathOptions{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]api.GitChange{}
	for i, c := range got.Files {
		if i > 0 && got.Files[i-1].Path > c.Path {
			t.Errorf("files out of path order: %q before %q", got.Files[i-1].Path, c.Path)
		}
		byPath[c.Path] = c
	}
	return byPath
}

func TestGitChanges(t *testing.T) {
	repo, git := initRepo(t)
	writeTree(t, repo, "b.txt", "x\ny\n")
	writeTree(t, repo, "c.txt", "keep\n")
	git("add", "b.txt", "c.txt")
	git("commit", "-m", "two")
	writeTree(t, repo, "a.txt", "one\ntwo\n") // staged whole
	git("add", "a.txt")
	writeTree(t, repo, "b.txt", "x\ny\nz\n") // staged, then edited again
	git("add", "b.txt")
	writeTree(t, repo, "b.txt", "x\nz\n")
	git("rm", "-q", "c.txt")
	git("mv", "a.txt", "moved.txt") // a rename of a staged file
	writeTree(t, repo, "sub/new.txt", "1\n2\n3\n")
	writeTree(t, repo, "bin.dat", "\x00\x01\x02")

	got := changesOf(t, filepath.Join(repo, "sub")) // read from a subdirectory
	for _, tc := range []struct {
		path, state, staged string
		added, deleted      int
		binary              bool
	}{
		{"b.txt", api.FileModified, api.GitStagedPart, 1, 1, false},
		{"bin.dat", api.FileUntracked, api.GitStagedNone, 0, 0, true},
		{"c.txt", api.FileDeleted, api.GitStagedAll, 0, 1, false},
		{"moved.txt", api.FileRenamed, api.GitStagedAll, 1, 0, false},
		{"sub/new.txt", api.FileUntracked, api.GitStagedNone, 3, 0, false},
	} {
		c, ok := got[tc.path]
		if !ok {
			t.Errorf("%s missing from %v", tc.path, got)
			continue
		}
		if c.State != tc.state || c.Staged != tc.staged || c.Added != tc.added || c.Deleted != tc.deleted || c.Binary != tc.binary {
			t.Errorf("%s = %+v, want %+v", tc.path, c, tc)
		}
	}
	if got["moved.txt"].OldPath != "a.txt" {
		t.Errorf("rename's old path = %q", got["moved.txt"].OldPath)
	}
	if len(got) != 5 {
		t.Errorf("got %d files, want 5: %v", len(got), got)
	}
}

func TestGitChangesWithNoCommit(t *testing.T) {
	repo := t.TempDir()
	git := gitIn(t, repo)
	git("init", "-q", "-b", "main")
	writeTree(t, repo, "a.txt", "1\n2\n")
	git("add", "a.txt")
	got := changesOf(t, repo)["a.txt"]
	if got.State != api.FileAdded || got.Staged != api.GitStagedAll || got.Added != 2 {
		t.Errorf("a.txt = %+v", got)
	}
}

func TestGitStageAndUnstage(t *testing.T) {
	for _, born := range []bool{true, false} {
		t.Run(map[bool]string{true: "with HEAD", false: "no commit"}[born], func(t *testing.T) {
			repo := t.TempDir()
			git := gitIn(t, repo)
			if born {
				repo, git = initRepo(t)
				git("rm", "-q", "--cached", "a.txt") // gone from the index, still on disk
				git("commit", "-q", "-m", "drop a")
				if err := os.Remove(filepath.Join(repo, "a.txt")); err != nil {
					t.Fatal(err)
				}
			} else {
				git("init", "-q", "-b", "main")
			}
			writeTree(t, repo, "new file.txt", "n\n")
			writeTree(t, repo, "[x].txt", "literal\n")
			s, ctx := new(Service), context.Background()
			files := []string{"new file.txt", "[x].txt"}
			if _, err := s.GitStage(ctx, api.GitFilesOptions{Path: repo, Files: files}); err != nil {
				t.Fatal(err)
			}
			for _, f := range files {
				if c := changesOf(t, repo)[f]; c.Staged != api.GitStagedAll {
					t.Errorf("%s after stage = %+v", f, c)
				}
			}
			if _, err := s.GitUnstage(ctx, api.GitFilesOptions{Path: repo, Files: files}); err != nil {
				t.Fatal(err)
			}
			for _, f := range files {
				if c := changesOf(t, repo)[f]; c.State != api.FileUntracked {
					t.Errorf("%s after unstage = %+v", f, c)
				}
			}
		})
	}
}

func TestGitStageTakesADeletion(t *testing.T) {
	repo, _ := initRepo(t)
	if err := os.Remove(filepath.Join(repo, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := new(Service).GitStage(context.Background(), api.GitFilesOptions{Path: repo, Files: []string{"a.txt"}}); err != nil {
		t.Fatal(err)
	}
	if c := changesOf(t, repo)["a.txt"]; c.State != api.FileDeleted || c.Staged != api.GitStagedAll {
		t.Errorf("a.txt = %+v", c)
	}
}

func TestGitStageRefusals(t *testing.T) {
	repo, _ := initRepo(t)
	writeTree(t, repo, "a.txt", "changed\n")
	s, ctx := new(Service), context.Background()
	for _, files := range [][]string{nil, {"../outside"}, {"/abs"}} {
		if _, err := s.GitStage(ctx, api.GitFilesOptions{Path: repo, Files: files}); err == nil {
			t.Errorf("stage %q: no error", files)
		}
		if _, err := s.GitUnstage(ctx, api.GitFilesOptions{Path: repo, Files: files}); err == nil {
			t.Errorf("unstage %q: no error", files)
		}
	}
	if c := changesOf(t, repo)["a.txt"]; c.Staged != api.GitStagedNone {
		t.Errorf("a refused stage staged a.txt: %+v", c)
	}
}

func TestGitCreateCommit(t *testing.T) {
	setIdentity(t)
	repo, git := initRepo(t)
	writeTree(t, repo, "a.txt", "two\n")
	git("add", "a.txt")
	message := "feat: change a\n\n# not a comment, kept\n"
	hash, err := new(Service).GitCreateCommit(context.Background(), api.GitCreateCommitOptions{Path: repo, Message: message})
	if err != nil {
		t.Fatal(err)
	}
	if hash != git("rev-parse", "HEAD") {
		t.Errorf("hash = %q, HEAD = %q", hash, git("rev-parse", "HEAD"))
	}
	if got := git("log", "-1", "--format=%B"); got != strings.TrimSpace(message) {
		t.Errorf("message = %q", got)
	}
}

func TestGitCreateCommitFailures(t *testing.T) {
	setIdentity(t)
	for _, tc := range []struct {
		name, message, want string
		setup               func(t *testing.T, repo string, git func(...string) string)
	}{
		{"nothing staged", "msg", "nothing to commit", nil},
		{"empty message", "  \n", "empty commit message", func(t *testing.T, repo string, git func(...string) string) {
			writeTree(t, repo, "a.txt", "two\n")
			git("add", "a.txt")
		}},
		{"index locked", "msg", "index.lock", func(t *testing.T, repo string, git func(...string) string) {
			writeTree(t, repo, "a.txt", "two\n")
			git("add", "a.txt")
			writeTree(t, repo, ".git/index.lock", "")
		}},
		{"hook refuses", "msg", "lint says no", func(t *testing.T, repo string, git func(...string) string) {
			writeTree(t, repo, "a.txt", "two\n")
			git("add", "a.txt")
			writeTree(t, repo, "hooks/pre-commit", "#!/bin/sh\necho 'lint says no' >&2\nexit 1\n")
			if err := os.Chmod(filepath.Join(repo, "hooks/pre-commit"), 0o755); err != nil {
				t.Fatal(err)
			}
			git("config", "core.hooksPath", filepath.Join(repo, "hooks"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, git := initRepo(t)
			if tc.setup != nil {
				tc.setup(t, repo, git)
			}
			head := git("rev-parse", "HEAD")
			_, err := new(Service).GitCreateCommit(context.Background(), api.GitCreateCommitOptions{Path: repo, Message: tc.message})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to say %q", err, tc.want)
			}
			if strings.HasPrefix(err.Error(), "fatal:") || strings.HasPrefix(err.Error(), "error:") {
				t.Errorf("err keeps git's prefix: %q", err)
			}
			if git("rev-parse", "HEAD") != head {
				t.Error("a failed commit moved HEAD")
			}
		})
	}
}

func TestStagedDiff(t *testing.T) {
	repo, git := initRepo(t)
	writeTree(t, repo, "a.txt", "two\n")
	git("add", "a.txt")
	writeTree(t, repo, "unstaged.txt", "no\n")
	diff, subjects, err := StagedDiff(repo, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(diff, "+two") || strings.Contains(diff, "unstaged") {
		t.Errorf("diff = %q", diff)
	}
	if len(subjects) != 1 || subjects[0] != "init" {
		t.Errorf("subjects = %q", subjects)
	}
}

func TestStagedDiffWithNoCommit(t *testing.T) {
	repo := t.TempDir()
	git := gitIn(t, repo)
	git("init", "-q", "-b", "main")
	writeTree(t, repo, "a.txt", "one\n")
	git("add", "a.txt")
	diff, subjects, err := StagedDiff(repo, 10)
	if err != nil || !strings.Contains(diff, "+one") || len(subjects) != 0 {
		t.Errorf("diff = %q, subjects = %q, err = %v", diff, subjects, err)
	}
}
