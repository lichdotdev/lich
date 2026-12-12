package main

import (
	"strings"
	"testing"
	"time"

	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

func TestWorktreeLeftByOnlyTheLastSessionOfAWorktree(t *testing.T) {
	m := newModel(nil, func() {})
	m.projects = []backend.Project{{ID: "p", Path: "/repo", Sessions: []backend.Session{
		{ID: "root"}, {ID: "a", Path: "/wt/a"}, {ID: "b1", Path: "/wt/b"}, {ID: "b2", Path: "/wt/b"},
	}}}
	for id, want := range map[string]string{"root": "", "a": "/wt/a", "b1": "", "gone": ""} {
		if p, got := m.worktreeLeftBy(id); got != want || (want != "" && p.ID != "p") {
			t.Errorf("worktreeLeftBy(%q) = %q in %q, want %q", id, got, p.ID, want)
		}
	}
}

func TestCloseWorktreeConfirmNamesWhatTheRemovalTakes(t *testing.T) {
	c := closeWorktreeConfirm{path: "/wt/a", adopted: true}
	if title, desc, action := c.copy(); title != "Close worktree session" || action != "Remove worktree" || !strings.Contains(desc, "did not create") {
		t.Fatalf("adopted: %q / %q / %q", title, desc, action)
	}
	c.dirty = true
	title, desc, action := c.copy()
	if title != "Worktree has uncommitted changes" || action != "Discard changes and remove" ||
		!strings.HasPrefix(desc, "lich did not create") || !strings.Contains(desc, "uncommitted changes") {
		t.Fatalf("adopted and dirty: %q / %q / %q", title, desc, action)
	}
	c.adopted = false
	if _, desc, _ := c.copy(); !strings.HasPrefix(desc, "The worktree at /wt/a") {
		t.Fatalf("dirty: %q", desc)
	}
}

// A worktree lich did not create is asked about one by one, so a question can
// come up under a click meant for the one before.
func TestAClickAnswersOnlyTheQuestionItBeganOn(t *testing.T) {
	const doubleClick = 150 * time.Millisecond
	first, second := "/wt/first", "/wt/second"
	setup := func(t *testing.T) (*window, *frameRig, *worktreesBackend, func(path string)) {
		b := &worktreesBackend{}
		u, r := worktreesWindow(t, b)
		ask := func(path string) { u.closeWorktree.ask(backend.Project{ID: "pg", Path: "/repo"}, path, true, false) }
		ask(first)
		r.settle(t)
		return u, r, b, ask
	}
	kept := func(t *testing.T, b *worktreesBackend, want ...string) {
		t.Helper()
		waitFor(t, "the removals", func() bool { return len(b.gone()) >= len(want) })
		time.Sleep(20 * time.Millisecond)
		if got := b.gone(); strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("removed %v, want %v", got, want)
		}
	}
	// The next question comes up once the one before is off the screen, and
	// takes an answer of its own.
	thenSecond := func(t *testing.T, u *window, r *frameRig, b *worktreesBackend) {
		t.Helper()
		kept(t, b, first)
		r.settle(t)
		if _, desc, _ := u.closeWorktree.copy(); !strings.Contains(desc, second) || !r.shows(desc) {
			t.Fatalf("the question about %s was lost; asked: %q", second, desc)
		}
		r.clickLabel(t, "Remove worktree")
		kept(t, b, first, second)
	}
	t.Run("held while the next comes up", func(t *testing.T) {
		u, r, b, ask := setup(t)
		at := r.at(t, "Remove worktree")
		r.hover(at)
		r.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at})
		r.frame()
		ask(second)
		r.frames(2)
		r.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at})
		r.frame()
		thenSecond(t, u, r, b)
	})
	t.Run("queued before the next is drawn", func(t *testing.T) {
		u, r, b, ask := setup(t)
		r.queueClick(r.at(t, "Remove worktree"))
		ask(second)
		r.frame()
		thenSecond(t, u, r, b)
	})
	t.Run("the second half of a double click", func(t *testing.T) {
		u, r, b, ask := setup(t)
		at := r.at(t, "Remove worktree")
		ask(second)
		r.click(t, at)
		// The first question fades out and the next one comes up meanwhile.
		for range 3 {
			r.now = r.now.Add(doubleClick / 3)
			r.frame()
		}
		r.click(t, at)
		thenSecond(t, u, r, b)
	})
	t.Run("a double click on Cancel", func(t *testing.T) {
		u, r, b, ask := setup(t)
		at := r.at(t, "Cancel")
		ask(second)
		r.click(t, at)
		for range 3 {
			r.now = r.now.Add(doubleClick / 3)
			r.frame()
		}
		r.click(t, at)
		r.settle(t)
		if _, desc, _ := u.closeWorktree.copy(); !strings.Contains(desc, second) || !r.shows(desc) {
			t.Errorf("the question about %s was lost; asked: %q", second, desc)
		}
		kept(t, b)
	})
	t.Run("a question set aside brings up the next", func(t *testing.T) {
		u, r, b, ask := setup(t)
		u.closeWorktree.askPicked([]worktreeRemoval{{project: settingsProject{id: "pg", path: "/repo"}, facts: api.WorktreeFacts{Path: "/wt/picked", Branch: "picked"}}})
		ask(second)
		r.clickLabel(t, "Cancel")
		r.settle(t)
		if title, _, _ := u.closeWorktree.copy(); title != "Remove 1 worktree?" || !r.shows(title) {
			t.Fatalf("after the first, asked %q", title)
		}
		r.clickLabel(t, "Remove 1")
		kept(t, b, "/wt/picked")
		r.settle(t)
		r.clickLabel(t, "Remove worktree")
		kept(t, b, "/wt/picked", second)
	})
}
