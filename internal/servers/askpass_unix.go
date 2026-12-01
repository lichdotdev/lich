//go:build !windows

package servers

import (
	"os"
	"path/filepath"

	"github.com/lichdotdev/lich/internal/shquote"
)

// askpassProgram writes the program ssh runs for a question into dir: lich's
// hidden ssh-askpass command, since SSH_ASKPASS names a program and takes no
// arguments of its own.
func askpassProgram(dir, exe string) (string, error) {
	p := filepath.Join(dir, "askpass")
	script := "#!/bin/sh\nexec " + shquote.Quote(exe) + " ssh-askpass \"$@\"\n"
	return p, os.WriteFile(p, []byte(script), 0o700)
}
