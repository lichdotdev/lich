package sandbox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func identity(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := Identity(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestHoldsHiddenTellsACheckoutThatHoldsLichsDirectories(t *testing.T) {
	home := t.TempDir()
	config, data := filepath.Join(home, ".config"), filepath.Join(home, ".local", "share")
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_DATA_HOME", data)
	repo := filepath.Join(home, "src", "repo")
	own := filepath.Join(data, "lich", "worktrees", "p1", "wt")
	for _, dir := range []string{filepath.Join(config, "lich"), own, repo} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]bool{home: true, config: true, data: true, repo: false, own: false} {
		if got := HoldsHidden(home, identity(t, path)); got != want {
			t.Errorf("HoldsHidden(%s) = %v, want %v", path, got, want)
		}
	}
	linked := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(home, linked); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if !HoldsHidden(home, identity(t, linked)) {
		t.Error("the home reached through a link was taken for an ordinary checkout")
	}
}

func TestOpenSameRefusesAPathThatNamesAnotherDirectory(t *testing.T) {
	dir, out := filepath.Join(t.TempDir(), "dir"), t.TempDir()
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(dir, linked); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	born := identity(t, dir)
	for _, path := range []string{dir, linked} {
		root, err := OpenSame(path, born)
		if err != nil {
			t.Fatalf("OpenSame(%s): %v", path, err)
		}
		_ = root.Close()
	}
	if err := os.Rename(dir, dir+".was"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, dir); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dir, linked} {
		if root, err := OpenSame(path, born); !errors.Is(err, ErrOtherDir) {
			t.Errorf("OpenSame(%s) = %v, %v, want it refused", path, root, err)
		}
	}
}
