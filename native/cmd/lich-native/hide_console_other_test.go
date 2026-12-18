//go:build !windows

package main

import (
	"os/exec"
	"testing"
)

func TestHideConsoleWindowIsNoOpOffWindows(t *testing.T) {
	cmd := exec.Command("echo", "hi")
	hideConsoleWindow(cmd)
	if cmd.SysProcAttr != nil {
		t.Fatalf("hideConsoleWindow set SysProcAttr off Windows: %#v", cmd.SysProcAttr)
	}
}
