package project

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// folderHome is a home directory holding src/ with two folders, a hidden one,
// a file and a link to a folder.
func folderHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, dir := range []string{"src/api", "src/billing", "src/.cache"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "src", "notes.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "src", "api"), filepath.Join(home, "src", "link")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	return home
}

func TestFoldersListsTheFoldersOfAPathUnderHome(t *testing.T) {
	home := folderHome(t)
	want := []string{".cache", "api", "billing", "link"}
	for _, path := range []string{"~/src", "~/src/", "src", filepath.Join(home, "src")} {
		got, err := New(nil).Folders(t.Context(), api.PathOptions{Path: path})
		if err != nil {
			t.Fatalf("%q: %v", path, err)
		}
		if !slices.Equal(got.Folders, want) {
			t.Errorf("%q lists %q, want %q", path, got.Folders, want)
		}
		src := filepath.Join(home, "src")
		if got.Project.Path != src || got.Project.Name != "src" || got.Project.ID != projectID(src) {
			t.Errorf("%q opens %+v, want the project at %s", path, got.Project, src)
		}
	}
}

func TestFoldersOfNothingIsHome(t *testing.T) {
	home := folderHome(t)
	for _, path := range []string{"", "~"} {
		got, err := New(nil).Folders(t.Context(), api.PathOptions{Path: path})
		if err != nil {
			t.Fatal(err)
		}
		if got.Project.Path != home || !slices.Equal(got.Folders, []string{"src"}) {
			t.Errorf("%q answers %+v, want home and its src", path, got)
		}
	}
}

func TestFoldersOfAMissingPathFails(t *testing.T) {
	folderHome(t)
	for _, path := range []string{"~/nowhere", "~/src/notes.txt"} {
		if _, err := New(nil).Folders(t.Context(), api.PathOptions{Path: path}); err == nil {
			t.Errorf("%q listed, want an error", path)
		}
	}
}
