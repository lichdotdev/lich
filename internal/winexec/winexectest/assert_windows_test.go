//go:build windows

package winexectest

import (
	"os/exec"
	"testing"

	"github.com/lichdotdev/lich/internal/winexec"
)

func TestAssertHidden(t *testing.T) {
	cmd := exec.Command("git", "--version")
	winexec.Hide(cmd)
	AssertHidden(t, cmd)
}
