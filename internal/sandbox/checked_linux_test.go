//go:build linux

package sandbox

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/testexec"
)

// ranAs is what a command wrapped for spec printed and how it ended, with
// change run between the two.
func ranAs(t *testing.T, spec Spec, change func(), bin string, args ...string) (string, int) {
	t.Helper()
	path, argv, err := Wrap(spec, bin, args)
	if err != nil {
		t.Fatal(err)
	}
	change()
	cmd := exec.Command(path, argv...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if _, ended := errors.AsType[*exec.ExitError](err); err != nil && !ended {
		t.Fatal(err)
	}
	if text := stderr.String(); text != "" {
		t.Log(text)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

func TestTheAgentRunsOnlyInTheCheckoutThatWasChecked(t *testing.T) {
	if !Available() {
		t.Skip("bubblewrap is not installed")
	}
	// replace puts a link to to where dir was.
	replace := func(t *testing.T, dir, to string) {
		t.Helper()
		if err := os.Rename(dir, dir+".was"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, dir); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, cwd, common, from, to string
	}{
		{"the checkout", "src/repo/wt", "src/repo/.git", "src/repo/wt", ".config/lich/browser"},
		{"the checkout, for another directory", "src/repo/wt", "src/repo/.git", "src/repo/wt", "src"},
		{"the common git directory", "src/repo/wt", "src/repo/.git", "src/repo/.git", ".config/lich/browser"},
		{"a directory the session writes", "src/repo/wt", "", ".claude", ".config/lich/browser"},
		{"a directory the session writes, for one around lich's", "src/repo/wt", "", ".claude", ".config"},
		{"a directory the session reads", "src/repo/wt", "", ".nvm", ".config/lich/browser"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := lichHome(t)
			for _, dir := range []string{"src/repo/wt", "src/repo/.git", ".claude", ".nvm"} {
				if err := os.MkdirAll(filepath.Join(home, dir), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			common := ""
			if tc.common != "" {
				common = filepath.Join(home, tc.common)
			}
			spec := Describe(providers.Claude, home, filepath.Join(home, tc.cwd), common, nil, false)
			out, code := ranAs(t, spec, func() { replace(t, filepath.Join(home, tc.from), filepath.Join(home, tc.to)) }, "/bin/echo", "ran")
			if out != "" || code == 0 {
				t.Fatalf("it printed %q and exited %d, want nothing run", out, code)
			}
		})
	}
}

// What the agent is given is what bubblewrap alone would give it.
func TestTheCheckLeavesTheAgentAsItWas(t *testing.T) {
	if !Available() {
		t.Skip("bubblewrap is not installed")
	}
	home := lichHome(t)
	script := filepath.Join(home, "src", "plain")
	if err := os.MkdirAll(filepath.Dir(script), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := testexec.WriteFile(script, []byte("echo plain \"$1\"; exit 3\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	none := func() {}
	for _, cwd := range []string{"src", ".local/share/lich/worktrees/r/mine", ".", ".config"} {
		spec := Describe(providers.Claude, home, filepath.Join(home, cwd), "", nil, false)
		t.Run(cwd, func(t *testing.T) {
			for _, tc := range []struct {
				name, want string
				code       int
				argv       []string
			}{
				{"arguments and exit code", "[sh][a b][][--][$x]", 7, []string{"sh", "-c", `printf '[%s]' "$0" "$@"; exit 7`, "sh", "a b", "", "--", "$x"}},
				{"a signal", "", 128 + 15, []string{"sh", "-c", "kill -TERM $$"}},
				{"no such command", "", 1, []string{"no-such-command"}},
			} {
				if out, code := ranAs(t, spec, none, tc.argv[0], tc.argv[1:]...); out != tc.want || code != tc.code {
					t.Errorf("%s: printed %q and exited %d, want %q and %d", tc.name, out, code, tc.want, tc.code)
				}
			}
			const state = `env | sort; grep -E '^(Sig|Shd|Cap|NoNew)' /proc/self/status; ulimit -a; ls /proc/self/fd; pwd; cat /proc/$$/comm`
			path, argv, err := Wrap(spec, "sh", []string{"-c", state})
			if err != nil {
				t.Fatal(err)
			}
			checked, err := exec.Command(path, argv...).Output()
			if err != nil {
				t.Fatal(err)
			}
			at := slices.Index(argv, "--")
			direct, err := exec.Command(path, slices.Concat(argv[:at+1], argv[at+4:])...).Output()
			if err != nil {
				t.Fatal(err)
			}
			if string(checked) != string(direct) {
				t.Errorf("the agent starts with\n%s\nwant\n%s", checked, direct)
			}
		})
	}
	spec := Describe(providers.Claude, home, filepath.Join(home, "src"), "", nil, false)
	if out, code := ranAs(t, spec, none, script, "x"); out != "plain x\n" || code != 3 {
		t.Errorf("a script with no interpreter printed %q and exited %d", out, code)
	}
	// With no PATH at all the command is still found where execvp looks.
	path, argv, err := Wrap(spec, "sh", []string{"-c", "echo ${PATH-unset}"})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path, argv...)
	cmd.Env = []string{"A=1"}
	if out, err := cmd.Output(); err != nil || len(out) == 0 {
		t.Errorf("with no PATH: %q, %v", out, err)
	}
}

// The mounts as bubblewrap leaves them, read with none needed: lich's
// directory is /home/u/.config/lich on a file system mounted from /fs.
func TestAMountOfWhatIsLichsIsFound(t *testing.T) {
	dir := t.TempDir()
	id, err := identifyPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	rel := strings.TrimPrefix(dir, "/")
	c := checks{
		Lich:  &place{ID: id, Device: "0:1", Root: "/fs/lich"},
		Own:   []string{"/fs/lich/plugin"},
		Homes: []string{"/fs/lich/worktrees"},
	}
	for _, tc := range []struct {
		name string
		m    mount
		want bool
	}{
		{"another file system", mount{device: "0:2", root: "/fs/lich", point: "/"}, false},
		{"beside it", mount{device: "0:1", root: "/fs/lich-old", point: "/"}, false},
		{"the session's own", mount{device: "0:1", root: "/fs/lich/plugin", point: "/"}, false},
		{"a worktree", mount{device: "0:1", root: "/fs/lich/worktrees/p/wt", point: "/"}, false},
		{"around it, covered", mount{device: "0:1", root: "/fs", point: "/no/such"}, false},
	} {
		if got, err := c.shows(tc.m); err != nil || got != tc.want {
			t.Errorf("%s: shows = %v, %v, want %v", tc.name, got, err, tc.want)
		}
	}
	// One around it that shows it: the directory is where the mount puts it.
	around := c
	around.Lich = &place{ID: id, Device: "0:1", Root: "/fs/" + rel}
	if got, err := around.shows(mount{device: "0:1", root: "/fs", point: "/"}); err != nil || !got {
		t.Errorf("around it, uncovered: shows = %v, %v, want true", got, err)
	}
	// One of something in it, where nothing covers the mount.
	here, err := locate("/")
	if err != nil {
		t.Fatal(err)
	}
	mounts, err := readMounts()
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(mounts, func(m mount) bool { return m.point == "/" && m.root == here.Root })
	if at < 0 {
		t.Fatalf("no root in %v", mounts)
	}
	for _, root := range []string{"/", "/browser", "/worktrees"} {
		m := mounts[at]
		m.root = filepath.Join("/fs/lich", root)
		in := c
		in.Lich = &place{ID: id, Device: m.device, Root: "/fs/lich"}
		if got, err := in.shows(m); err != nil || !got {
			t.Errorf("%s in it: shows = %v, %v, want true", root, got, err)
		}
	}
}

func TestParseMountsReadsEscapedNames(t *testing.T) {
	got, err := parseMounts("36 35 98:0 /mnt\\040one /mnt/a\\134b rw,noatime master:1 - ext3 /dev/root rw\n")
	want := mount{id: "36", device: "98:0", root: "/mnt one", point: `/mnt/a\b`}
	if err != nil || len(got) != 1 || got[0] != want {
		t.Fatalf("mounts = %+v, %v, want %+v", got, err, want)
	}
	if _, err := parseMounts("36 35 98:0\n"); err == nil {
		t.Fatal("a line cut short was read as a mount")
	}
}

func TestWrapRefusesACheckoutThatIsNoLongerTheOneRead(t *testing.T) {
	if !Available() {
		t.Skip("bubblewrap is not installed")
	}
	home := lichHome(t)
	repo, other := filepath.Join(home, "src", "repo"), filepath.Join(home, "src", "other")
	for _, dir := range []string{repo, other} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	spec := Spec{Home: home, Cwd: repo, Checkout: identity(t, repo)}
	if _, _, err := Wrap(spec, "true", nil); err != nil {
		t.Fatalf("the checkout that was read: %v", err)
	}
	spec.Checkout = identity(t, other)
	if _, _, err := Wrap(spec, "true", nil); !errors.Is(err, ErrOtherDir) {
		t.Errorf("err = %v, want another directory refused", err)
	}
}
