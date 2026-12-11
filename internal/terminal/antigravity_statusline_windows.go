//go:build windows

package terminal

func antigravityStatusLineCommand(lichBin string) string {
	return `"` + lichBin + `" antigravity-statusline`
}
