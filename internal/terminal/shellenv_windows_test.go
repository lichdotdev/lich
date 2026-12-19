//go:build windows

package terminal

import (
	"context"
	"slices"
	"testing"

	"github.com/lichdotdev/lich/internal/winexec/winexectest"
)

func TestShellDumpCommandHidesConsoleWindow(t *testing.T) {
	env := []string{"FOO=bar"}
	cmd := shellDumpCommand(context.Background(), "bash.exe", "env -0", env)
	if !slices.Equal(cmd.Env, env) {
		t.Errorf("Env = %v, want %v", cmd.Env, env)
	}
	winexectest.AssertHidden(t, cmd)
}
