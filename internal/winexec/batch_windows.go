//go:build windows

package winexec

import (
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

const cmdMetaChars = "&|><^()"

// setBatchCmdLine sets SysProcAttr.CmdLine for cmd.exe /s /c so cmd.exe strips
// only the outermost quotes and preserves quotes around path even when path
// contains spaces alongside parentheses or ampersands (e.g. Program Files (x86)).
func setBatchCmdLine(cmd *exec.Cmd, path string, args []string) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	parts := make([]string, 0, 1+len(args))
	parts = append(parts, `"`+path+`"`)
	for _, arg := range args {
		parts = append(parts, escapeBatchArg(arg))
	}
	cmd.SysProcAttr.CmdLine = `cmd.exe /s /c "` + strings.Join(parts, " ") + `"`
}

// escapeBatchArg escapes one argument with CommandLineToArgvW arg rules (never
// program-name rules) and quotes unspaced arguments holding cmd.exe metacharacters.
func escapeBatchArg(arg string) string {
	if arg != "" && !strings.ContainsAny(arg, " \t") && strings.ContainsAny(arg, cmdMetaChars) {
		// Prepending a space forces windows.EscapeArg to quote and double any
		// trailing backslashes; stripping that space keeps exact C/MSVCRT quoting.
		return `"` + windows.EscapeArg(" " + arg)[2:]
	}
	return windows.EscapeArg(arg)
}
