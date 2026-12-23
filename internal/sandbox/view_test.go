package sandbox

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"
)

// viewRig is a checkout holding a hidden directory, seen without it.
func viewRig(t *testing.T) (dir string, view *View) {
	t.Helper()
	dir = t.TempDir()
	for name, text := range map[string]string{
		"docs/ok.html": "ok", "conf/app/open.txt": "open", "conf/lich/note.txt": "hidden", "conf/lich/sub/deep.txt": "hidden",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	view = NewView(root, []os.FileInfo{identity(t, filepath.Join(dir, "conf", "lich"))})
	t.Cleanup(func() { _ = view.Close() })
	return dir, view
}

// settleTimes gives everything under dir one time. NTFS copies a directory's
// time to its parent's listing late, and TestFS compares the two; setting it
// writes both (golang.org/issue/42637).
func settleTimes(t *testing.T, dir string) {
	t.Helper()
	at := time.Now().Add(-time.Hour)
	if err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(path, at, at)
	}); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, at string) {
	t.Helper()
	if err := os.Symlink(target, at); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func TestViewHasNothingHiddenInIt(t *testing.T) {
	dir, view := viewRig(t)
	symlink(t, filepath.Join("conf", "lich"), filepath.Join(dir, "to-dir"))
	symlink(t, filepath.Join("conf", "lich", "sub"), filepath.Join(dir, "to-below"))
	symlink(t, filepath.Join("conf", "lich", "note.txt"), filepath.Join(dir, "to-file"))
	symlink(t, filepath.Join("docs", "..", "to-below"), filepath.Join(dir, "to-link"))
	symlink(t, "../conf/lich/..", filepath.Join(dir, "docs", "through"))
	names := []string{
		"conf/lich", "conf/lich/note.txt", "conf/lich/absent", "conf/lich/sub", "conf/lich/sub/deep.txt",
		"to-dir", "to-dir/note.txt", "to-below", "to-below/deep.txt", "to-file", "to-link/deep.txt", "docs/through/app/open.txt",
	}
	check := func(names []string) {
		t.Helper()
		for _, name := range names {
			if _, err := view.Open(name); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("Open(%q): err = %v, want it missing", name, err)
			}
			if _, err := view.Stat(name); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("Stat(%q): err = %v, want it missing", name, err)
			}
		}
	}
	check(names)

	if err := os.Rename(filepath.Join(dir, "conf"), filepath.Join(dir, "moved")); err != nil {
		t.Fatal(err)
	}
	check([]string{"moved/lich", "moved/lich/note.txt", "moved/lich/sub/deep.txt"})
	if text, err := fs.ReadFile(view, "moved/app/open.txt"); err != nil || string(text) != "open" {
		t.Errorf("beside the hidden one = %q, %v", text, err)
	}
}

func TestViewIsEmptyWhenItsRootIsHidden(t *testing.T) {
	dir, _ := viewRig(t)
	hidden := filepath.Join(dir, "conf", "lich")
	root, err := os.OpenRoot(hidden)
	if err != nil {
		t.Fatal(err)
	}
	view := NewView(root, []os.FileInfo{identity(t, hidden)})
	defer func() { _ = view.Close() }()
	for _, name := range []string{".", "note.txt"} {
		if _, err := view.Open(name); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Open(%q): err = %v, want it missing", name, err)
		}
	}
}

func TestViewReadsTheRestOfTheCheckout(t *testing.T) {
	dir, view := viewRig(t)
	if err := os.RemoveAll(filepath.Join(dir, "conf", "lich")); err != nil {
		t.Fatal(err)
	}
	settleTimes(t, dir)
	if err := fstest.TestFS(view, "docs/ok.html", "conf/app/open.txt"); err != nil {
		t.Error(err)
	}
	symlink(t, filepath.Join("..", "docs"), filepath.Join(dir, "conf", "docs"))
	if text, err := fs.ReadFile(view, "conf/docs/ok.html"); err != nil || string(text) != "ok" {
		t.Errorf("through a link = %q, %v", text, err)
	}
}

func TestViewFollowsNoLinkOut(t *testing.T) {
	dir, view := viewRig(t)
	symlink(t, t.TempDir(), filepath.Join(dir, "absolute"))
	symlink(t, "..", filepath.Join(dir, "up"))
	symlink(t, "loop", filepath.Join(dir, "loop"))
	for _, name := range []string{"absolute", "up", "up/x", "loop"} {
		if _, err := view.Open(name); err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Open(%q): err = %v, want a refusal", name, err)
		}
	}
}
