//go:build windows

package main

import (
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

func assertConsoleHidden(t *testing.T, name string, cmd *exec.Cmd) {
	t.Helper()
	if cmd.SysProcAttr == nil {
		t.Fatalf("%s left SysProcAttr nil on Windows", name)
	}
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("%s did not set CREATE_NO_WINDOW: flags=%#x", name, cmd.SysProcAttr.CreationFlags)
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatalf("%s did not set HideWindow", name)
	}
}

func TestHideConsoleWindowOnChildCommands(t *testing.T) {
	cmd := exec.Command("cmd.exe", "/c", "echo", "hi")
	hideConsoleWindow(cmd)
	assertConsoleHidden(t, "hideConsoleWindow", cmd)

	assertConsoleHidden(t, "vimHeadlessCommand", vimHeadlessCommand("echo 1"))
	assertConsoleHidden(t, "vimInstallCommand", vimInstallCommand(".", []string{"git", "status"}))
	assertConsoleHidden(t, "lspInstallCommand", lspInstallCommand(".", []string{"go", "version"}))
}
