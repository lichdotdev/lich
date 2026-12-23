package project

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/sandbox"
	"github.com/lichdotdev/lich/internal/scope"
)

// A confined session asking about a path outside its checkout, spelled out or
// through a link it made, gets one answer whatever is there.
func TestShowCodeTellsAConfinedSessionNothingOutsideItsCheckout(t *testing.T) {
	s, dir, emitted := showCodeRig(t)
	out := t.TempDir()
	locked := filepath.Join(out, "locked")
	for _, d := range []string{"dir", "locked"} {
		if err := os.Mkdir(filepath.Join(out, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"file", filepath.Join("locked", "in")} {
		if err := os.WriteFile(filepath.Join(out, f), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	up, err := filepath.Rel(dir, out)
	if err != nil {
		t.Fatal(err)
	}
	back, err := filepath.Rel(out, dir)
	if err != nil {
		t.Fatal(err)
	}
	targets := map[string]string{
		"file": "file", "missing": "missing", "folder": "dir", "locked folder": "locked",
		"in the locked folder": filepath.Join("locked", "in"), "under a missing folder": filepath.Join("missing", "in"),
	}
	ask := func(t *testing.T, path string) {
		t.Helper()
		_, err := s.ShowCode(scope.With(t.Context(), "s1"), api.ShowCodeOptions{ID: "s1", Path: path, Line: 99})
		if want := "outside this session's checkout: " + path; err == nil || err.Error() != want {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
	for name, target := range targets {
		t.Run(name, func(t *testing.T) {
			ask(t, filepath.Join(out, target))
			ask(t, filepath.Join(up, target))
			sep := string(filepath.Separator)
			for kind, dest := range map[string]string{
				"absolute": filepath.Join(out, target),
				"relative": filepath.Join(up, target),
				// Out and back in: resolved only where the way out exists.
				"round trip": up + sep + target + sep + ".." + sep + back + sep + "src" + sep + "a.go",
			} {
				link := "link " + name + " " + kind
				if err := os.Symlink(dest, filepath.Join(dir, link)); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
				ask(t, link)
				ask(t, filepath.Join(dir, link))
				ask(t, filepath.Join(link, "below"))
			}
		})
	}
	if len(*emitted) != 0 {
		t.Errorf("a refused request reached the window: %v", *emitted)
	}
}

func TestShowCodeStillShowsAConfinedSessionItsCheckout(t *testing.T) {
	s, dir, _ := showCodeRig(t)
	ctx := scope.With(t.Context(), "s1")
	linked := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(dir, linked); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(filepath.Join("src", "a.go"), filepath.Join(dir, "in.go")); err != nil {
		t.Fatal(err)
	}
	s.SetSessionCheckout(func(string) string { return linked })
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	for path, rel := range map[string]string{
		"src/a.go": "src/a.go", "./src/../src/a.go": "src/a.go", "in.go": "in.go",
		filepath.Join(resolved, "src", "a.go"): "src/a.go", filepath.Join(linked, "src", "a.go"): "src/a.go",
	} {
		got, err := s.ShowCode(ctx, api.ShowCodeOptions{ID: "s1", Path: path, Line: 3})
		if err != nil || got.Rel != rel {
			t.Errorf("%s: got %+v, %v, want %s", path, got, err, rel)
		}
	}
	for _, path := range []string{"src/b.go", filepath.Join(resolved, "src", "b.go"), filepath.Join(linked, "src", "b.go")} {
		if _, err := s.ShowCode(ctx, api.ShowCodeOptions{ID: "s1", Path: path}); err == nil || err.Error() != "no such file in this checkout: src/b.go" {
			t.Errorf("%s: err = %v, want it missing", path, err)
		}
	}
	if _, err := s.ShowCode(ctx, api.ShowCodeOptions{ID: "s1", Path: "src/a.go", Line: 4}); err == nil || !strings.Contains(err.Error(), "past the end") {
		t.Errorf("err = %v, want the line refused", err)
	}
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		return
	}
	if err := os.Chmod(filepath.Join(dir, "src"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "src"), 0o755) })
	if _, err := s.ShowCode(ctx, api.ShowCodeOptions{ID: "s1", Path: "src/a.go"}); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("err = %v, want its own folder's permission named", err)
	}
}

// The checkout itself swapped for a link gets one answer, wherever it goes.
func TestShowCodeRefusesAConfinedSessionASwappedCheckout(t *testing.T) {
	s, dir, emitted := showCodeRig(t)
	born, err := sandbox.Identity(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.SetConfinedView(func(dir string) (*sandbox.View, bool, error) {
		root, err := sandbox.OpenSame(dir, born)
		if err != nil {
			return nil, true, err
		}
		return sandbox.NewView(root, nil), true, nil
	})
	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "file"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, dir+"-was"); err != nil {
		t.Skipf("cannot move the checkout: %v", err)
	}
	for _, target := range []string{out, filepath.Join(out, "absent")} {
		if err := os.Symlink(target, dir); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		for _, path := range []string{"file", "absent", filepath.Join(out, "file")} {
			_, err := s.ShowCode(scope.With(t.Context(), "s1"), api.ShowCodeOptions{ID: "s1", Path: path, Line: 1})
			if want := "outside this session's checkout: " + path; err == nil || err.Error() != want {
				t.Errorf("%s with the checkout at %s: err = %v, want %q", path, target, err, want)
			}
		}
		if err := os.Remove(dir); err != nil {
			t.Fatal(err)
		}
	}
	if len(*emitted) != 0 {
		t.Errorf("a refused request reached the window: %v", *emitted)
	}
}

// Moved away between the open and the lookup, the checkout gets that answer too.
func TestShowCodeTellsAConfinedSessionNothingOfACheckoutThatWent(t *testing.T) {
	s, dir, _ := showCodeRig(t)
	s.SetConfinedView(func(string) (*sandbox.View, bool, error) {
		root, err := os.OpenRoot(t.TempDir())
		if err != nil {
			return nil, true, err
		}
		return sandbox.NewView(root, nil), true, os.RemoveAll(dir)
	})
	_, err := s.ShowCode(scope.With(t.Context(), "s1"), api.ShowCodeOptions{ID: "s1", Path: "src/a.go", Line: 1})
	if want := "outside this session's checkout: src/a.go"; err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

// A session set to run confined where the machine has no sandbox.
func TestShowCodeReadsTheCheckoutWhenNothingIsHidden(t *testing.T) {
	s, _, _ := showCodeRig(t)
	s.SetConfinedView(func(string) (*sandbox.View, bool, error) { return nil, false, nil })
	if _, err := s.ShowCode(scope.With(t.Context(), "s1"), api.ShowCodeOptions{ID: "s1", Path: "src/a.go", Line: 1}); err != nil {
		t.Error(err)
	}
}
