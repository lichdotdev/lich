//go:build windows

package system

import (
	"context"
	"testing"

	"github.com/lichdotdev/lich/internal/winexec/winexectest"
)

func TestSSHAgentListCommandHidesConsoleWindow(t *testing.T) {
	winexectest.AssertHidden(t, sshAgentListCommand(context.Background()))
}
