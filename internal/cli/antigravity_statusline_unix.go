//go:build !windows

package cli

import (
	"context"
	"os/exec"
)

func userStatusLineShellCmd(ctx context.Context, command string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", command)
}
