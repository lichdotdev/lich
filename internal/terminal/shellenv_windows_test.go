//go:build windows

package terminal

import (
	"context"
	"slices"
	"testing"

	"golang.org/x/sys/windows"
)

func TestShellDumpCommandHidesConsoleWindow(t *testing.T) {
	env := []string{"FOO=bar"}
	cmd := shellDumpCommand(context.Background(), "bash.exe", "env -0", env)
	if !slices.Equal(cmd.Env, env) {
		t.Errorf("Env = %v, want %v", cmd.Env, env)
	}
	if cmd.SysProcAttr == nil {
		t.Fatal("shellDumpCommand left SysProcAttr nil on Windows")
	}
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("CREATE_NO_WINDOW not set: flags=%#x", cmd.SysProcAttr.CreationFlags)
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("HideWindow not set")
	}
}
