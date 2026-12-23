package sandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lichdotdev/lich/internal/providers"
)

// lich's directory is os.UserConfigDir's on macOS, wherever XDG_CONFIG_HOME
// points, and a session whose checkout holds it reads the shared parts alone.
func TestTheSandboxHidesTheDirectoryLichUses(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", "")
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	lich := filepath.Join(base, "lich")
	private := filepath.Join(lich, "note.txt")
	shared := []string{filepath.Join(lich, "plugin", "a.sh"), filepath.Join(lich, "library", "b.md")}
	for _, path := range append([]string{private}, shared...) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("invented"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !HoldsHidden(home, identity(t, home)) {
		t.Error("the home does not hold lich's directory")
	}
	inView, err := HiddenIn(home)
	if err != nil || !slices.ContainsFunc(inView, func(dir os.FileInfo) bool { return os.SameFile(dir, identity(t, lich)) }) {
		t.Errorf("HiddenIn = %v, %v, want lich's directory in it", inView, err)
	}
	if !Available() {
		t.Skip("sandbox-exec is not installed")
	}
	read := func(path string) error {
		t.Helper()
		bin, args, err := Wrap(Describe(providers.Claude, home, home, "", nil, false), "/bin/cat", []string{path})
		if err != nil {
			t.Fatal(err)
		}
		return exec.Command(bin, args...).Run()
	}
	if read(private) == nil {
		t.Error("a confined session read a file of lich's own")
	}
	for _, path := range shared {
		if err := read(path); err != nil {
			t.Errorf("a confined session could not read %s: %v", path, err)
		}
	}
}
