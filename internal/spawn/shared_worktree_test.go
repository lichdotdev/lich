package spawn

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/internal/scope"
	"github.com/lichdotdev/lich/internal/store"
)

func TestCloseKeepsAWorktreeAnotherProjectUses(t *testing.T) {
	base := t.TempDir()
	wt := filepath.Join(base, "alone")
	link := filepath.Join(base, "link")
	if err := os.MkdirAll(filepath.Join(wt, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(wt, link); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	inIt := func(path string) store.Project {
		return store.Project{ID: "p2", Name: "neighbor", Path: "/src/neighbor", Sessions: []store.Session{{ID: "o1", Label: "theirs", Kind: "claude", Path: path}}}
	}
	for name, tc := range map[string]struct {
		other store.Project
		kept  bool
	}{
		"a session in it":             {inIt(wt), true},
		"a session under it":          {inIt(filepath.Join(wt, "sub")), true},
		"a session in it by a link":   {inIt(link), true},
		"the project itself is in it": {store.Project{ID: "p2", Name: "neighbor", Path: wt}, true},
		"a session beside it":         {inIt(wt + "-2"), false},
	} {
		for _, confined := range []bool{true, false} {
			svc, sessions, worktrees, term, events := closer(t)
			sessions.projects[0].Sessions[3].Path = wt
			sessions.projects = append(sessions.projects, tc.other)
			ctx := t.Context()
			if confined {
				ctx = scope.With(ctx, "s1")
			}
			_, err := svc.Close(ctx, CloseOptions{From: "s1", Target: "alone", Worktree: RemoveWorktree, Force: !confined})
			if !tc.kept {
				if err != nil || len(worktrees.removed) != 1 {
					t.Errorf("%s, confined %v: err = %v, removed %+v, want it removed", name, confined, err, worktrees.removed)
				}
				continue
			}
			if err == nil || !strings.Contains(err.Error(), "another open project") ||
				strings.Contains(err.Error(), "neighbor") || strings.Contains(err.Error(), "theirs") {
				t.Errorf("%s, confined %v: err = %v, want a refusal that does not say which project", name, confined, err)
			}
			if len(worktrees.removed)+len(sessions.deleted)+len(sessions.parked)+len(term.closed)+len(events.events) != 0 {
				t.Errorf("%s, confined %v: the refusal left removed %+v, closed %v", name, confined, worktrees.removed, term.closed)
			}
			if _, err := svc.Close(ctx, CloseOptions{From: "s1", Target: "alone", Worktree: KeepWorktree}); err != nil {
				t.Errorf("%s, confined %v: keep: %v", name, confined, err)
			}
		}
	}
}
