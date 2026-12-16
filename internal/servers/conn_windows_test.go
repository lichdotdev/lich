//go:build windows

package servers

import (
	"testing"

	"github.com/lichdotdev/lich/internal/winexec/winexectest"
)

func TestSSHCommandHidesConsoleWindow(t *testing.T) {
	s := &Service{ssh: "ssh.exe"}
	winexectest.AssertHidden(t, s.sshCommand("-V"))
}
