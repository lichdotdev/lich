//go:build !windows

package library

import (
	"path/filepath"
	"testing"

	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/testexec"
)

// The folder is read from a real process, since the stream `crush dirs`
// answers on is what changed: stderr on 0.100.0, stdout on 1.2.1.
func TestDeliverCrushConfigFromEitherStream(t *testing.T) {
	const warning = "WARN a newer version is available"
	for _, tc := range []struct {
		name, script string
		composed     bool
	}{
		{"stderr", `echo "$DIRS" >&2`, true},
		{"stdout", `echo "$DIRS"`, true},
		{"stdout beside a warning", `echo "` + warning + `" >&2; echo "$DIRS"`, true},
		{"stderr after a warning", `echo "` + warning + `" >&2; echo "$DIRS" >&2`, true},
		{"a warning alone", `echo "` + warning + `" >&2`, false},
		{"a failure", `echo "$DIRS" >&2; exit 1`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := botRig(t, providers.Crush)
			writeCrushFixture(t, r)
			r.cli = r.runCLI
			bin := t.TempDir()
			if err := testexec.WriteFile(filepath.Join(bin, "crush"), []byte("#!/bin/sh\n"+tc.script+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			t.Setenv("DIRS", r.answers["crush dirs"])

			d := r.Deliver(providers.Crush, "", "", []string{"gockup", "postgres"})

			if tc.composed {
				assertCrushConfig(t, d.CrushConfig)
			} else if d.CrushConfig != "" {
				t.Errorf("Crush folder %q composed when `crush dirs` named none", d.CrushConfig)
			}
		})
	}
}
