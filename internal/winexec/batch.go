package winexec

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
)

// IsBatch reports whether path names a Windows batch script (.cmd or .bat),
// checked lexically by extension.
func IsBatch(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cmd", ".bat":
		return true
	}
	return false
}

// CommandContext returns exec.CommandContext with console suppression applied
// and .cmd/.bat targets wrapped for cmd.exe /s /c so spaced paths survive.
func CommandContext(ctx context.Context, path string, args ...string) *exec.Cmd {
	if !IsBatch(path) {
		cmd := exec.CommandContext(ctx, path, args...)
		Hide(cmd)
		return cmd
	}
	wrapped := append([]string{"/s", "/c", path}, args...)
	cmd := exec.CommandContext(ctx, "cmd.exe", wrapped...)
	setBatchCmdLine(cmd, path, args)
	Hide(cmd)
	return cmd
}
