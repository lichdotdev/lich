//go:build windows

package bots

import (
	"context"
	"os/exec"

	"github.com/lichdotdev/lich/internal/winexec"
)

func shellCommand(ctx context.Context, command string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd.exe", "/C", command)
	winexec.Hide(cmd)
	return cmd
}
