//go:build windows

package bots

import (
	"context"
	"testing"

	"github.com/lichdotdev/lich/internal/winexec/winexectest"
)

func TestShellCommandHidesConsoleWindow(t *testing.T) {
	winexectest.AssertHidden(t, shellCommand(context.Background(), "echo ok"))
}
