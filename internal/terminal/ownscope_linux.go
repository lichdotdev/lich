package terminal

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

// scopeProbeTimeout bounds the one call that asks whether scopes work here.
const scopeProbeTimeout = 3 * time.Second

// ownScope is argv run in a systemd scope of its own. systemd-oomd kills a
// whole cgroup, and a child left in lich's takes the window and every other
// session down with it. systemd-run execs argv in place, so the pid, the
// terminal and the pipes are the child's own.
func ownScope(argv, env []string) []string {
	runner := scopeRunner()
	if runner == "" || !reachesUserManager(env) {
		return argv
	}
	return scopeArgv(runner, argv)
}

func scopeArgv(runner string, argv []string) []string {
	return append([]string{
		runner, "--user", "--scope", "--quiet", "--collect",
		// Without it systemd-run rewrites every $ in a prompt or a flag.
		"--expand-environment=no",
		// The kernel killing one test worker must not end the agent with it.
		"--property=OOMPolicy=continue",
		// The default is the command line, which would put a session's prompt
		// and tokens in the journal.
		"--description=lich session",
		"--",
	}, argv...)
}

// scopeRunner is the systemd-run that can make scopes here, "" when none can:
// no systemd, no user manager, or a systemd older than 254, which has no
// --expand-environment.
var scopeRunner = sync.OnceValue(func() string {
	if !onDesktop(os.Environ()) {
		return ""
	}
	runner, err := exec.LookPath("systemd-run")
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), scopeProbeTimeout)
	defer cancel()
	argv := scopeArgv(runner, []string{"true"})
	if out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).CombinedOutput(); err != nil {
		slog.Warn("terminal: sessions share lich's cgroup", "err", err, "output", string(out))
		return ""
	}
	return runner
})

// onDesktop keeps scopes off a server reached over ssh: the user manager owns
// them and stops at logout, which the sessions there have to outlive.
func onDesktop(env []string) bool {
	return hasEnv(env, "WAYLAND_DISPLAY") || hasEnv(env, "DISPLAY")
}

func reachesUserManager(env []string) bool {
	return hasEnv(env, "XDG_RUNTIME_DIR") || hasEnv(env, "DBUS_SESSION_BUS_ADDRESS")
}

func hasEnv(env []string, name string) bool {
	return slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, name+"=") })
}
