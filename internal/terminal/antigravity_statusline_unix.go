//go:build !windows

package terminal

import "strings"

func antigravityStatusLineCommand(lichBin string) string {
	return "'" + strings.ReplaceAll(lichBin, "'", `'\''`) + "' antigravity-statusline"
}
