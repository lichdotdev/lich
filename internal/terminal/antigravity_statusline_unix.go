//go:build !windows

package terminal

func antigravityStatusLineCommand() string {
	return `"$LICH_BIN" antigravity-statusline`
}
