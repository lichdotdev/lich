//go:build windows

package system

import (
	"context"
	"testing"

	"golang.org/x/sys/windows"
)

func TestSSHAgentListCommandHidesConsoleWindow(t *testing.T) {
	cmd := sshAgentListCommand(context.Background())
	if cmd.SysProcAttr == nil {
		t.Fatal("sshAgentListCommand left SysProcAttr nil on Windows")
	}
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("CREATE_NO_WINDOW not set: flags=%#x", cmd.SysProcAttr.CreationFlags)
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("HideWindow not set")
	}
}
