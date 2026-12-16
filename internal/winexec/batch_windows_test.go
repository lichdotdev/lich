//go:build windows

package winexec

import (
	"context"
	"os/exec"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

func assertHidden(t *testing.T, name string, cmd *exec.Cmd) {
	t.Helper()
	if cmd.SysProcAttr == nil {
		t.Fatalf("%s left SysProcAttr nil on Windows", name)
	}
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("%s did not set CREATE_NO_WINDOW: flags=%#x", name, cmd.SysProcAttr.CreationFlags)
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatalf("%s did not set HideWindow", name)
	}
}

func TestHidePreservesExistingCreationFlags(t *testing.T) {
	cmd := exec.Command("git", "--version")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	Hide(cmd)
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NEW_PROCESS_GROUP == 0 {
		t.Fatalf("existing CreationFlags lost: flags=%#x", cmd.SysProcAttr.CreationFlags)
	}
	assertHidden(t, "Hide", cmd)
}

func TestCommandContextSetsBatchCmdLine(t *testing.T) {
	batch := `C:\Program Files (x86)\Antigravity\agy.cmd`
	cases := []struct {
		name string
		path string
		args []string
		want string
	}{
		{
			name: "empty args",
			path: batch,
			want: `cmd.exe /s /c ""` + batch + `""`,
		},
		{
			name: "spaced arg",
			path: batch,
			args: []string{"--msg", "hello world"},
			want: `cmd.exe /s /c ""` + batch + `" --msg "hello world""`,
		},
		{
			name: "args[0] trailing backslash with space",
			path: `C:\bin\tool.bat`,
			args: []string{`a b\`, "next"},
			want: `cmd.exe /s /c ""C:\bin\tool.bat" "a b\\" next"`,
		},
		{
			name: "args[0] with quotes and spaces",
			path: batch,
			args: []string{`"quoted"`, `a"b`, `a b"c`},
			want: `cmd.exe /s /c ""` + batch + `" \"quoted\" a\"b "a b\"c""`,
		},
		{
			name: "cmd.exe metacharacters without spaces",
			path: batch,
			args: []string{"foo&bar", "a|b", "a>b", "a<b", "a^b", "(x)", `a&b\`},
			want: `cmd.exe /s /c ""` + batch + `" "foo&bar" "a|b" "a>b" "a<b" "a^b" "(x)" "a&b\\""`,
		},
		{
			name: "empty arg element",
			path: batch,
			args: []string{""},
			want: `cmd.exe /s /c ""` + batch + `" """`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := CommandContext(context.Background(), tc.path, tc.args...)
			assertHidden(t, tc.name, cmd)
			if cmd.SysProcAttr.CmdLine != tc.want {
				t.Fatalf("CmdLine = %q, want %q", cmd.SysProcAttr.CmdLine, tc.want)
			}
		})
	}

	exeCmd := CommandContext(context.Background(), `C:\Program Files\Antigravity\agy.exe`, "--version")
	assertHidden(t, "non-batch exe", exeCmd)
	if exeCmd.SysProcAttr.CmdLine != "" {
		t.Fatalf("non-batch CmdLine = %q, want empty", exeCmd.SysProcAttr.CmdLine)
	}
}
