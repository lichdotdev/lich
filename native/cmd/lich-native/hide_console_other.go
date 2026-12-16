//go:build !windows

package main

import "os/exec"

// hideConsoleWindow is a no-op off Windows, where a console child has no window to hide.
func hideConsoleWindow(cmd *exec.Cmd) {}
