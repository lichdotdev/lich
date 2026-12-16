//go:build windows

package winexectest

import (
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

// AssertHidden fails t when cmd is not configured to suppress its console window on Windows.
func AssertHidden(t testing.TB, cmd *exec.Cmd) {
	t.Helper()
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 || !cmd.SysProcAttr.HideWindow {
		t.Fatalf("%v does not suppress its console window: SysProcAttr=%+v", cmd.Args, cmd.SysProcAttr)
	}
}
