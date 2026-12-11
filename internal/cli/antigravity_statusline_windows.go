//go:build windows

package cli

import (
	"context"
	"os/exec"

	"github.com/lichdotdev/lich/internal/winexec"
)

func userStatusLineShellCmd(ctx context.Context, command string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd", "/c", command)
	winexec.Hide(cmd)
	return cmd
}
