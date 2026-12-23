package relay

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/internal/scope"
	"github.com/lichdotdev/lich/internal/store"
)

// narrowingCalls is every call that finds a session by the project's path. The
// target is not confined, so the errands stop at scope.Target once it is found.
func narrowingCalls(svc *Service, ctx context.Context) map[string]func(project string) error {
	send := func(call func(context.Context, SendOptions) (Result, error)) func(string) error {
		return func(project string) error {
			_, err := call(ctx, SendOptions{From: "s1", Target: "host", Project: project, Prompt: "x", WaitSeconds: 1})
			return err
		}
	}
	return map[string]func(string) error{
		"send":          send(svc.Send),
		"send private":  send(svc.SendPrivate),
		"send subagent": send(svc.SendSubagent),
		"insert": func(project string) error {
			_, err := svc.Insert(ctx, InsertOptions{From: "s1", Target: "host", Project: project, Text: "x"})
			return err
		},
		"insert by directory": func(project string) error {
			_, err := svc.Insert(ctx, InsertOptions{From: "s1", Project: project, Text: "x"})
			return err
		},
		"focus": func(project string) error {
			_, err := svc.Focus(ctx, FocusOptions{From: "s1", Target: "host", Project: project})
			return err
		},
	}
}

// A confined session names a project by path through a link that leaves it and
// comes back: finding the session only when the way out exists would tell it
// which folders do.
func TestAConfinedSenderLearnsNoFolderByProjectPath(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	up, err := filepath.Rel(root, out)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(out, "there"), 0o755); err != nil {
		t.Fatal(err)
	}
	sep := string(filepath.Separator)
	links := map[string]string{}
	for _, name := range []string{"there", "missing"} {
		links[name] = filepath.Join(root, name)
		back := sep + ".." + sep + ".." + sep + filepath.Base(root)
		if err := os.Symlink(up+sep+name+back, links[name]); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
	projects := []store.Project{{ID: "p1", Name: "lich", Path: root, Sessions: []store.Session{
		{ID: "s1", Label: "sender", Kind: "claude", Sandbox: store.SessionConfined},
		{ID: "s3", Label: "host", Kind: "claude"},
	}}}
	svc := newRelay(fakeSessions{projects: projects}, newFakeTerminal("s1", "s3"), nil)

	found := func(err error) bool {
		return err == nil || strings.Contains(err.Error(), `"host" does not run in the sandbox`)
	}
	for name, call := range narrowingCalls(svc, scope.With(t.Context(), "s1")) {
		for folder, link := range links {
			if err := call(link); found(err) || !strings.Contains(err.Error(), "no live session") {
				t.Errorf("%s through a %s folder: err = %v, want no session found", name, folder, err)
			}
		}
		for _, path := range []string{root, root + sep, filepath.Join(root, "x") + sep + ".."} {
			if err := call(path); !found(err) {
				t.Errorf("%s in %q: err = %v, want the session found", name, path, err)
			}
		}
	}
	// Outside the sandbox a project reached through a link is still found.
	if _, err := svc.Focus(t.Context(), FocusOptions{Target: "host", Project: links["there"]}); err != nil {
		t.Errorf("an unconfined caller through a link: %v", err)
	}
}
