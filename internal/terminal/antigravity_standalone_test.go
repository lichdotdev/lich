package terminal

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/providers"
)

// Antigravity 1.6.0 shares one server between terminals when its settings say
// so; a session lich closes by killing its process must not be one of them.
func TestOnlyAntigravityIsPinnedStandalone(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, p := range providers.Registry {
		for _, lichBin := range []string{"/usr/local/bin/lich", ""} {
			args := ptyArgs(spawnArgs{kind: p.ID, lichBin: lichBin, lang: prompt.English})
			pinned := false
			for i, a := range args {
				if a == "--settings" && i+1 < len(args) && strings.Contains(args[i+1], `"sharedServer"`) {
					var doc map[string]any
					if err := json.Unmarshal([]byte(args[i+1]), &doc); err != nil {
						t.Fatalf("%s: --settings %q: %v", p.ID, args[i+1], err)
					}
					pinned = doc["sharedServer"] == "off"
				}
			}
			if want := p.ID == providers.Antigravity; pinned != want {
				t.Errorf("%s (lichBin %q): standalone pin = %v, want %v; argv %v", p.ID, lichBin, pinned, want, args)
			}
			if n := countOf(args, "--settings"); p.ID == providers.Antigravity && n != 1 {
				t.Errorf("antigravity argv carries --settings %d times, the last would replace the rest: %v", n, args)
			}
		}
	}
}

func countOf(args []string, flag string) int {
	n := 0
	for _, a := range args {
		if a == flag {
			n++
		}
	}
	return n
}
