package winexec

import (
	"context"
	"slices"
	"testing"
)

func TestIsBatch(t *testing.T) {
	for _, tc := range []struct {
		path string
		want bool
	}{
		{`C:\bin\agy.cmd`, true},
		{`C:\bin\agy.BAT`, true},
		{".cmd", true},
		{".BAT", true},
		{"", false},
		{`C:\bin\agy.exe`, false},
		{"/usr/bin/agy", false},
	} {
		if got := IsBatch(tc.path); got != tc.want {
			t.Errorf("IsBatch(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestCommandContextWrapsBatchScripts(t *testing.T) {
	ctx := context.Background()
	cmd := CommandContext(ctx, `C:\Users\me\bin\agy.cmd`, "--version")
	if !slices.Equal(cmd.Args, []string{"cmd.exe", "/s", "/c", `C:\Users\me\bin\agy.cmd`, "--version"}) {
		t.Errorf("Args for .cmd = %q, want cmd.exe /s /c wrapper", cmd.Args)
	}
	cmdBat := CommandContext(ctx, `C:\Users\me\bin\agy.BAT`, "-p", "/usage")
	if !slices.Equal(cmdBat.Args, []string{"cmd.exe", "/s", "/c", `C:\Users\me\bin\agy.BAT`, "-p", "/usage"}) {
		t.Errorf("Args for .BAT = %q, want cmd.exe /s /c wrapper", cmdBat.Args)
	}
	cmdEmpty := CommandContext(ctx, `C:\Users\me\bin\agy.cmd`)
	if !slices.Equal(cmdEmpty.Args, []string{"cmd.exe", "/s", "/c", `C:\Users\me\bin\agy.cmd`}) {
		t.Errorf("Args for .cmd with empty args = %q, want cmd.exe /s /c wrapper", cmdEmpty.Args)
	}
	cmdExe := CommandContext(ctx, `C:\Users\me\bin\agy.exe`, "--version")
	if !slices.Equal(cmdExe.Args, []string{`C:\Users\me\bin\agy.exe`, "--version"}) {
		t.Errorf("Args for .exe = %q, want direct binary", cmdExe.Args)
	}
}
