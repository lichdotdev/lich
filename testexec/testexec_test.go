package testexec

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAWrittenScriptRunsWhileOtherScriptsFork(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runs a shebang script")
	}
	for range 64 {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "fake")
			if err := WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command(path).CombinedOutput(); err != nil {
				t.Fatalf("run: %v %s", err, out)
			}
		})
	}
}
