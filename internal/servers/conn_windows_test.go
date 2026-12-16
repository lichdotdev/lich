//go:build windows

package servers

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestSSHCommandHidesConsoleWindow(t *testing.T) {
	s := &Service{ssh: "ssh.exe"}
	cmd := s.sshCommand("-V")
	if cmd.SysProcAttr == nil {
		t.Fatal("sshCommand left SysProcAttr nil on Windows")
	}
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("CREATE_NO_WINDOW not set: flags=%#x", cmd.SysProcAttr.CreationFlags)
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("HideWindow not set")
	}
}
