//go:build windows

package bots

import (
	"context"
	"testing"

	"golang.org/x/sys/windows"
)

func TestShellCommandHidesConsoleWindow(t *testing.T) {
	cmd := shellCommand(context.Background(), "echo ok")
	if cmd.SysProcAttr == nil {
		t.Fatal("shellCommand left SysProcAttr nil on Windows")
	}
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("CREATE_NO_WINDOW not set: flags=%#x", cmd.SysProcAttr.CreationFlags)
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("HideWindow not set")
	}
}
