//go:build linux

package sandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/internal/providers"
)

// lichHome is a home holding what lich keeps from a confined session and what
// it hands one, both under its config directory, and a worktree that is
// another session's. It answers the home's real path.
func lichHome(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		".config/lich/lich.db":                             "secret-db",
		".config/lich/runtime.json":                        "secret-token",
		".config/lich/browser/p1/cookies.sqlite":           "secret-login",
		".local/share/lich/worktrees/r/other/file":         "secret-checkout",
		".config/lich/plugin/hook.sh":                      "own-hook",
		".config/lich/artifacts/s1/page.html":              "own-page",
		".config/app/settings":                             "own-settings",
		".local/share/lich/worktrees/r/mine/README":        "own-checkout",
		".local/share/lich/worktrees/r/mine/.git/worktree": "own-git",
	} {
		path = filepath.Join(home, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

// A checkout that holds lich's own directories is mounted whole, and what
// they hide stays hidden, with what is the session's in there still its own.
func TestACheckoutAroundLichsDirectoriesKeepsThemHidden(t *testing.T) {
	if !Available() {
		t.Skip("bubblewrap is not installed")
	}
	// Every file a session can reach under the home, by what it holds.
	const readAll = `find "$HOME/" -type f -exec cat {} + 2>/dev/null; `
	const writeOwn = `echo new > "$HOME/.config/lich/artifacts/s1/new.html"; echo new > ./checkout-probe; ` +
		`echo new > "$HOME/.config/lich/plugin/hook.sh"; echo new > "$HOME/.config/lich/lich.db"; true`
	checkouts := []struct {
		name, cwd string
		linked    bool
	}{
		{name: "the home", cwd: "."},
		{name: "the config home", cwd: ".config"},
		{name: "a worktree of lich's", cwd: ".local/share/lich/worktrees/r/mine"},
		{name: "the home behind a link", cwd: ".", linked: true},
		{name: "the config home behind a link", cwd: ".config", linked: true},
		{name: "a worktree of lich's behind a link", cwd: ".local/share/lich/worktrees/r/mine", linked: true},
	}
	for _, provider := range providers.Registry {
		for _, checkout := range checkouts {
			t.Run(provider.ID+"/"+checkout.name, func(t *testing.T) {
				real := lichHome(t)
				home := real
				if checkout.linked {
					home = filepath.Join(t.TempDir(), "home")
					if err := os.Symlink(real, home); err != nil {
						t.Fatal(err)
					}
				}
				cwd := filepath.Join(home, checkout.cwd)
				spec := Describe(provider.ID, home, cwd, "", nil, false)
				spec.Write = append(spec.Write, filepath.Join(home, ".config/lich/artifacts/s1"))
				bin, args, err := Wrap(spec, "/bin/sh", []string{"-c", readAll + writeOwn})
				if err != nil {
					t.Fatal(err)
				}
				out, err := exec.Command(bin, args...).CombinedOutput()
				if err != nil {
					t.Fatalf("confined run failed: %v\n%s", err, out)
				}
				if strings.Contains(string(out), "secret") {
					t.Errorf("the session reads what lich hides:\n%s", out)
				}
				for _, own := range []string{"own-hook", "own-page"} {
					if !strings.Contains(string(out), own) {
						t.Errorf("the session does not read %s:\n%s", own, out)
					}
				}
				for path, want := range map[string]string{
					filepath.Join(real, ".config/lich/artifacts/s1/new.html"): "new\n",
					filepath.Join(real, checkout.cwd, "checkout-probe"):       "new\n",
					filepath.Join(real, ".config/lich/plugin/hook.sh"):        "own-hook",
					filepath.Join(real, ".config/lich/lich.db"):               "secret-db",
				} {
					if got, _ := os.ReadFile(path); string(got) != want {
						t.Errorf("%s holds %q after the run, want %q", path, got, want)
					}
				}
			})
		}
	}
}

// mountOver is the flag of the mount a confined session finds path in: the
// last one laid on a directory that holds it.
func mountOver(args []string, path string) string {
	over := ""
	for i, arg := range args {
		if slices.Contains([]string{"--tmpfs", "--bind", "--ro-bind"}, arg) {
			at := args[i+1]
			if arg != "--tmpfs" {
				at = args[i+2]
			}
			if path == at || strings.HasPrefix(path, at+"/") {
				over = arg
			}
		}
	}
	return over
}

// The same, read off the mounts alone, for a machine with no bubblewrap.
func TestTheMountsHideLichsDirectoriesAfterACheckoutAroundThem(t *testing.T) {
	for _, provider := range providers.Registry {
		for _, checkout := range []string{".", ".config"} {
			t.Run(provider.ID+"/"+checkout, func(t *testing.T) {
				home := lichHome(t)
				spec := Describe(provider.ID, home, filepath.Join(home, checkout), "", nil, false)
				spec.Write = append(spec.Write, filepath.Join(home, ".config/lich/artifacts/s1"))
				args := bwrapArgs(spec, fakeRoots)
				for path, want := range map[string]string{
					".config/lich/lich.db":                   "--tmpfs",
					".config/lich/runtime.json":              "--tmpfs",
					".config/lich/browser/p1/cookies.sqlite": "--tmpfs",
					".config/lich/plugin/hook.sh":            "--ro-bind",
					".config/lich/artifacts/s1/page.html":    "--bind",
					".config/app/settings":                   "--bind",
				} {
					if got := mountOver(args, filepath.Join(home, path)); got != want {
						t.Errorf("%s is in a %s, want a %s", path, got, want)
					}
				}
			})
		}
	}
}

// The common git directory and what a session writes are mounted after the
// hidden directories too.
func TestNoMountBringsBackWhatIsHidden(t *testing.T) {
	if !Available() {
		t.Skip("bubblewrap is not installed")
	}
	for name, uncover := range map[string]func(*Spec, string){
		"git common": func(s *Spec, dir string) { s.GitCommon = dir },
		"write":      func(s *Spec, dir string) { s.Write = append(s.Write, dir) },
		"session":    func(s *Spec, dir string) { s.Session = append(s.Session, dir) },
	} {
		t.Run(name, func(t *testing.T) {
			home := lichHome(t)
			spec := Describe(providers.Claude, home, filepath.Join(home, ".local/share/lich/worktrees/r/mine"), "", nil, false)
			uncover(&spec, filepath.Join(home, ".config"))
			bin, args, err := Wrap(spec, "/bin/sh", []string{"-c", `find "$HOME/" -type f -exec cat {} +`})
			if err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(bin, args...).CombinedOutput()
			if err != nil {
				t.Fatalf("confined run failed: %v\n%s", err, out)
			}
			if strings.Contains(string(out), "secret") {
				t.Errorf("the session reads what lich hides:\n%s", out)
			}
			if !strings.Contains(string(out), "own-checkout") || !strings.Contains(string(out), "own-hook") {
				t.Errorf("the session lost what is its own:\n%s", out)
			}
		})
	}
}
