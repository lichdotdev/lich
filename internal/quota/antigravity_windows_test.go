//go:build windows

package quota

import (
	"context"
	"testing"

	"golang.org/x/sys/windows"
)

func TestAgyCommandHidesConsoleWindow(t *testing.T) {
	cmd := agyCommand(context.Background(), `C:\Users\me\bin\agy.exe`, "--version")
	if cmd.SysProcAttr == nil {
		t.Fatal("agyCommand left SysProcAttr nil on Windows")
	}
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("CREATE_NO_WINDOW not set: flags=%#x", cmd.SysProcAttr.CreationFlags)
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("HideWindow not set")
	}
}
