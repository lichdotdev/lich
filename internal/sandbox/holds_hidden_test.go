package sandbox

import (
	"os"
	"path/filepath"
	"testing"
)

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
		if got := HoldsHidden(home, path); got != want {
			t.Errorf("HoldsHidden(%s) = %v, want %v", path, got, want)
		}
	}
	linked := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(home, linked); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if !HoldsHidden(home, linked) {
		t.Error("the home reached through a link was taken for an ordinary checkout")
	}
}
