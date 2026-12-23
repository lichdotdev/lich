package browser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/sandbox"
	"github.com/lichdotdev/lich/internal/scope"
)

// shotRig is session s with a page open, its checkout, its artifact folder
// and a folder that is neither.
func shotRig(t *testing.T) (s *Service, checkout, artifacts, out string) {
	t.Helper()
	s = testService(t, &fakeLauncher{})
	if _, err := s.Open("s", ""); err != nil {
		t.Fatal(err)
	}
	checkout, artifacts, out = t.TempDir(), t.TempDir(), t.TempDir()
	born, err := sandbox.Identity(checkout)
	if err != nil {
		t.Fatal(err)
	}
	s.SetShotDirs(func(owner string) []ShotDir {
		if owner != "s" {
			return nil
		}
		return []ShotDir{shotDirAt(checkout, born), {Path: artifacts, Open: func() (*os.Root, error) { return os.OpenRoot(artifacts) }}}
	})
	return s, checkout, artifacts, out
}

// shotDirAt is the checkout at path, opened while it is still the folder born.
func shotDirAt(path string, born os.FileInfo) ShotDir {
	return ShotDir{Path: path, Open: func() (*os.Root, error) { return sandbox.OpenSame(path, born) }}
}

func confinedCapture(t *testing.T, s *Service, dest string) (string, error) {
	t.Helper()
	return s.Capture(scope.With(t.Context(), "s"), api.BrowserScreenshotOptions{ID: "s", Path: dest, Annotate: len(dest)%2 == 0})
}

func TestAConfinedScreenshotStaysInTheSessionsFolders(t *testing.T) {
	s, checkout, artifacts, out := shotRig(t)
	file := filepath.Join(out, "file")
	if err := os.WriteFile(file, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(out, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	up, err := filepath.Rel(checkout, out)
	if err != nil {
		t.Fatal(err)
	}
	refused := func(t *testing.T, dest string) {
		t.Helper()
		if _, err := confinedCapture(t, s, dest); err == nil || err.Error() != shotOutside(dest).Error() {
			t.Errorf("err = %v, want %v", err, shotOutside(dest))
		}
	}
	for name, target := range map[string]string{
		"a file": "file", "a new file": "new.png", "a folder": "dir",
		"a new file in a folder": filepath.Join("dir", "new.png"), "under a missing folder": filepath.Join("missing", "new.png"),
	} {
		t.Run(name, func(t *testing.T) {
			refused(t, filepath.Join(out, target))
			refused(t, filepath.Join(up, target))
			for _, root := range []string{checkout, artifacts} {
				for kind, to := range map[string]string{"absolute": filepath.Join(out, target), "relative": filepath.Join(up, target)} {
					link := filepath.Join(root, "link "+name+" "+kind)
					if err := os.Symlink(to, link); err != nil {
						t.Skipf("symlinks unavailable: %v", err)
					}
					refused(t, link)
					refused(t, filepath.Join(link, "x.png"))
				}
			}
		})
	}
	if got, _ := os.ReadFile(file); string(got) != "mine" {
		t.Errorf("a file outside the session's folders now holds %q", got)
	}
	if left, _ := os.ReadDir(out); len(left) != 2 {
		t.Errorf("a refused screenshot left something outside: %v", left)
	}
}

func TestAConfinedScreenshotReachesTheSessionsFolders(t *testing.T) {
	s, checkout, artifacts, _ := shotRig(t)
	if err := os.Mkdir(filepath.Join(checkout, "shots"), 0o755); err != nil {
		t.Fatal(err)
	}
	for dest, want := range map[string]string{
		"a.png":                         filepath.Join(checkout, "a.png"),
		filepath.Join("shots", "b.png"): filepath.Join(checkout, "shots", "b.png"),
		filepath.Join(checkout, "shots", "c.png"):   filepath.Join(checkout, "shots", "c.png"),
		filepath.Join(artifacts, "d.png"):           filepath.Join(artifacts, "d.png"),
		filepath.Join(checkout, "x", "..", "e.png"): filepath.Join(checkout, "e.png"),
	} {
		got, err := confinedCapture(t, s, dest)
		if err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", dest, got, err, want)
		}
		if data, _ := os.ReadFile(want); string(data) != "png" {
			t.Errorf("%s holds %q, want the image", want, data)
		}
	}
	if _, err := confinedCapture(t, s, filepath.Join("missing", "a.png")); err == nil || !strings.Contains(err.Error(), "no such folder") {
		t.Errorf("err = %v, want its own missing folder named", err)
	}
	if got, err := confinedCapture(t, s, ""); err != nil || filepath.Base(got) != "screenshot.png" {
		t.Errorf("no path: got %q, %v, want the one lich picks", got, err)
	}

	resolved, err := filepath.EvalSymlinks(checkout)
	if err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(checkout, linked); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	born, err := sandbox.Identity(linked)
	if err != nil {
		t.Fatal(err)
	}
	s.SetShotDirs(func(string) []ShotDir { return []ShotDir{shotDirAt(linked, born)} })
	for _, dir := range []string{linked, resolved} {
		if _, err := confinedCapture(t, s, filepath.Join(dir, "f.png")); err != nil {
			t.Errorf("a checkout reached through a link, asked by %s: %v", dir, err)
		}
	}
}

// The checkout's own path can come to name another folder while the session
// runs; the answer is the one any path outside gets, whatever is there.
func TestAConfinedScreenshotIsRefusedOnceItsCheckoutIsAnotherFolder(t *testing.T) {
	s, checkout, artifacts, out := shotRig(t)
	file := filepath.Join(out, "file")
	if err := os.WriteFile(file, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(checkout, checkout+".was"); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{out, filepath.Join(out, "missing")} {
		if err := os.Symlink(to, checkout); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		for _, dest := range []string{"file", "new.png", filepath.Join(checkout, "file"), filepath.Join(checkout, "new.png"), filepath.Join(to, "new.png")} {
			if _, err := confinedCapture(t, s, dest); err == nil || err.Error() != shotOutside(dest).Error() {
				t.Errorf("%s, the checkout now %s: err = %v, want %v", dest, to, err, shotOutside(dest))
			}
		}
		if err := os.Remove(checkout); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := os.ReadFile(file); string(got) != "mine" {
		t.Errorf("a file outside now holds %q", got)
	}
	for dir, want := range map[string]int{out: 1, artifacts: 0} {
		if left, _ := os.ReadDir(dir); len(left) != want {
			t.Errorf("%s holds %v", dir, left)
		}
	}
}

func TestAnUnconfinedScreenshotGoesWhereItIsAsked(t *testing.T) {
	s, _, _, out := shotRig(t)
	dest := filepath.Join(out, "a.png")
	if got, err := s.Capture(t.Context(), api.BrowserScreenshotOptions{ID: "s", Path: dest}); err != nil || got != dest {
		t.Errorf("got %q, %v, want %q", got, err, dest)
	}
}
