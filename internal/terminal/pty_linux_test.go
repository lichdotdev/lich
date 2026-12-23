package terminal

import (
	"errors"
	"syscall"
	"testing"
)

// bubblewrap signalled while it makes its mounts leaves a child that heeds
// neither the signal nor the hang-up. The shell stands in for it, so the test
// does not have to hit those few milliseconds.
func TestCloseLeavesNothingOfASandboxStillStarting(t *testing.T) {
	t.Parallel()
	p := startArmed(t, ptySpec{
		bin:       "/bin/sh",
		args:      []string{"-c", "(trap '' TERM HUP; echo armed; while :; do sleep 0.05; done) & wait"},
		cols:      80,
		rows:      24,
		sandboxed: true,
	})
	group := -p.Pid()
	t.Cleanup(func() { _ = syscall.Kill(group, syscall.SIGKILL) })

	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := syscall.Kill(group, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("signal the group after Close: %v, want nothing left of it", err)
	}
}
