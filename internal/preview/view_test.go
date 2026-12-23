package preview

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/internal/sandbox"
)

func TestAConfinedSessionsPagesHaveNothingTheSandboxHides(t *testing.T) {
	s := newTestService(t)
	dir := checkout(t)
	hidden := filepath.Join(dir, "conf", "lich")
	if err := os.MkdirAll(hidden, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hidden, "note.html"), []byte("HIDDEN"), 0o600); err != nil {
		t.Fatal(err)
	}
	born, err := sandbox.Identity(dir)
	if err != nil {
		t.Fatal(err)
	}
	private, err := sandbox.Identity(hidden)
	if err != nil {
		t.Fatal(err)
	}
	confined := false
	s.SetView(func(dir string) (*sandbox.View, bool, error) {
		if !confined {
			return nil, false, nil
		}
		root, err := sandbox.OpenSame(dir, born)
		if err != nil {
			return nil, true, err
		}
		return sandbox.NewView(root, []os.FileInfo{private}), true, nil
	})
	open := func(name string) (int, string) {
		t.Helper()
		u, err := s.URL(dir, 24000, filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("URL(%q): %v", name, err)
		}
		return get(t, u)
	}

	// Opened by a session outside the sandbox, on the port the confined one gets.
	if code, body := open("conf/lich/note.html"); code != http.StatusOK || body != "HIDDEN" {
		t.Fatalf("outside the sandbox: %d %q", code, body)
	}
	confined = true
	_, missing := open("conf/absent.html")
	for _, name := range []string{"conf/lich", "conf/lich/", "conf/lich/note.html", "conf/lich/absent.html"} {
		if code, body := open(name); code != http.StatusNotFound || body != missing {
			t.Errorf("%s: %d %q, want the answer of a missing file, %q", name, code, body, missing)
		}
	}
	if code, body := open("site/index.html"); code != http.StatusOK || body != "<h1>hi</h1>" {
		t.Errorf("the rest of the checkout: %d %q", code, body)
	}

	// The checkout swapped for a link, to a folder and to nothing.
	page, err := s.URL(dir, 24000, filepath.Join(dir, "site", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, dir+"-was"); err != nil {
		t.Skipf("cannot move the checkout: %v", err)
	}
	for _, target := range []string{checkout(t), filepath.Join(t.TempDir(), "absent")} {
		if err := os.Symlink(target, dir); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		if code, body := get(t, page); code != http.StatusNotFound || strings.Contains(body, "hi") {
			t.Errorf("a checkout swapped for %s: %d %q", target, code, body)
		}
		for _, raw := range []string{filepath.Join(dir, "site", "index.html"), filepath.Join(dir, "x"), target} {
			if _, err := s.URL(dir, 24000, raw); !errors.Is(err, errSwapped) {
				t.Errorf("URL(%q): err = %v, want %v", raw, err, errSwapped)
			}
		}
		if err := os.Remove(dir); err != nil {
			t.Fatal(err)
		}
	}
}
