package terminal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/lichdotdev/lich/internal/providers"
)

// Antigravity 1.6.0 shares one server between terminals when the person's
// settings say so; and an agy that does not know a --settings key exits at start.
func TestAntigravityIsPinnedStandaloneOnlyWhereTheFileTurnsSharingOn(t *testing.T) {
	cases := []struct {
		name, file string
		kind       string
		lichBin    string
		wantPin    bool
		wantArgs   bool
	}{
		{"auto-start", `{"sharedServer":"auto-start"}`, providers.Antigravity, "/usr/local/bin/lich", true, true},
		{"attach", `{"sharedServer":"attach"}`, providers.Antigravity, "/usr/local/bin/lich", true, true},
		{"off", `{"sharedServer":"off"}`, providers.Antigravity, "/usr/local/bin/lich", false, true},
		{"key absent", `{"statusLine":{"type":"command","command":"x"}}`, providers.Antigravity, "/usr/local/bin/lich", false, true},
		{"no file", ``, providers.Antigravity, "/usr/local/bin/lich", false, true},
		{"no lich binary", `{"sharedServer":"auto-start"}`, providers.Antigravity, "", false, false},
		{"other provider", `{"sharedServer":"auto-start"}`, providers.Codex, "/usr/local/bin/lich", false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			if c.file != "" {
				dir := filepath.Join(home, ".gemini", "antigravity-cli")
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(c.file), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			args := antigravityStatusLineArgs(c.kind, c.lichBin, "")
			if (len(args) == 2) != c.wantArgs {
				t.Fatalf("args = %v, want present = %v", args, c.wantArgs)
			}
			if !c.wantArgs {
				return
			}
			var doc map[string]any
			if err := json.Unmarshal([]byte(args[1]), &doc); err != nil {
				t.Fatal(err)
			}
			if got := doc["sharedServer"] == "off"; got != c.wantPin {
				t.Errorf("--settings = %s, pinned = %v, want %v", args[1], got, c.wantPin)
			}
			if _, has := doc["sharedServer"]; has != c.wantPin {
				t.Errorf("--settings = %s, carries the key = %v, want %v", args[1], has, c.wantPin)
			}
		})
	}
}
