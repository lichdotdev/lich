//go:build linux

package terminal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/botenv"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/sandbox"
)

// A confined bot reads its own value from its environment and never the file
// that holds every bot's, a checkout that contains it included.
func TestTheSandboxHidesTheFileOfTheBotsVariables(t *testing.T) {
	if !sandbox.Available() {
		t.Skip("no sandbox backend on this machine")
	}
	home := checkoutHome(t)
	vars := botenv.New(filepath.Join(home, ".config", "lich"))
	if err := os.MkdirAll(filepath.Join(home, ".config", "lich"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := vars.Set("a", "API_TOKEN", "", fakeBotValue); err != nil {
		t.Fatal(err)
	}
	if err := vars.Set("b", "API_TOKEN", "", "fake-of-another-bot"); err != nil {
		t.Fatal(err)
	}
	bin := reportBin(t, `echo "own: $API_TOKEN"; cat "$HOME"/.config/lich/bot-env.json; ls -A "$HOME/.config/lich"`)
	for _, checkout := range []string{"src/wt", "", ".config"} {
		for _, mode := range []string{api.ViewTerminal, api.ViewChat} {
			t.Run(checkout+"/"+mode, func(t *testing.T) {
				cwd := filepath.Join(home, checkout)
				t.Cleanup(func() { _ = os.Remove(filepath.Join(cwd, "seen")) })
				svc := New(stubBins{bin: bin, sandboxOn: true}, nil, events.New())
				svc.SetBotEnv(func(string) []string {
					env, err := vars.Environ("a")
					if err != nil {
						t.Error(err)
					}
					return env
				})
				got := seenBy(t, svc, "s1", providers.Claude, mode, cwd)
				if !strings.Contains(got, "own: "+fakeBotValue+"\n") {
					t.Errorf("the confined agent lacks its own variable:\n%s", got)
				}
				if strings.Contains(got, "fake-of-another-bot") || strings.Contains(got, "bot-env.json\n") {
					t.Errorf("the confined agent reached the file:\n%s", got)
				}
			})
		}
	}
}
