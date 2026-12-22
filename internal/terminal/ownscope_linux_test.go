package terminal

import (
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// scopeProbe prints its cgroup and its first argument, which systemd-run
// would expand if it were let to.
var scopeProbe = []string{"-c", `cat /proc/self/cgroup; echo "arg:$1"`, "sh", "${HOME} $$ %h"}

func assertOwnScope(t *testing.T, out string) {
	t.Helper()
	own, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, strings.TrimSpace(string(own))) {
		t.Errorf("the child shares lich's cgroup: %q", out)
	}
	if !strings.Contains(out, "arg:${HOME} $$ %h") {
		t.Errorf("the child's argument changed on the way: %q", out)
	}
}

func needScopes(t *testing.T) {
	t.Helper()
	if slices.Equal(ownScope([]string{"true"}, os.Environ()), []string{"true"}) {
		t.Skip("no systemd user manager to ask for a scope here")
	}
}

func TestPTYRunsInItsOwnScope(t *testing.T) {
	needScopes(t)
	p, err := startPTY(ptySpec{bin: "/bin/sh", args: scopeProbe, env: os.Environ(), cols: 200, rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	// Linux reports the child's exit as EIO on the master.
	out, _ := io.ReadAll(p)
	assertOwnScope(t, string(out))
}

func TestChatRunsInItsOwnScope(t *testing.T) {
	needScopes(t)
	p, err := startChatProcess(ptySpec{bin: "/bin/sh", args: scopeProbe, env: os.Environ()}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	read := make(chan string, 1)
	go func() {
		out, _ := io.ReadAll(p.Stdout)
		read <- string(out)
	}()
	select {
	case out := <-read:
		assertOwnScope(t, out)
	case <-time.After(10 * time.Second):
		t.Fatal("the chat process never finished")
	}
}

func TestScopeArgvKeepsTheCommandOutOfTheJournal(t *testing.T) {
	argv := scopeArgv("/usr/bin/systemd-run", []string{"/bin/agent", "--token", "secret"})
	if !slices.Equal(argv[len(argv)-4:], []string{"--", "/bin/agent", "--token", "secret"}) {
		t.Errorf("the command is not the tail of %q", argv)
	}
	if !slices.ContainsFunc(argv, func(a string) bool { return strings.HasPrefix(a, "--description=") }) {
		t.Errorf("with no description systemd logs the whole command line: %q", argv)
	}
}

func TestScopeNeedsADesktopAndTheChildsBus(t *testing.T) {
	bus := "XDG_RUNTIME_DIR=/run/user/1000"
	for name, tc := range map[string]struct {
		lich, child []string
		want        bool
	}{
		"wayland":               {[]string{"WAYLAND_DISPLAY=wayland-0"}, []string{bus}, true},
		"x11":                   {[]string{"DISPLAY=:0"}, []string{bus}, true},
		"a server over ssh":     {nil, []string{bus}, false},
		"a child without a bus": {[]string{"DISPLAY=:0"}, []string{"A=1"}, false},
	} {
		if got := onDesktop(tc.lich) && reachesUserManager(tc.child); got != tc.want {
			t.Errorf("%s: scoped = %v, want %v", name, got, tc.want)
		}
	}
}
