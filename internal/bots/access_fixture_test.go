package bots

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// accessFixture is a line of docs/hooks/fixtures/bot-access.jsonl with what
// its answer is written against: the switches of the bot s1 works for (none
// when absent) and what the checkout holds by each name.
type accessFixture struct {
	Name   string                `json:"name"`
	Body   *api.BotAccessRequest `json:"body"`
	Reject string                `json:"reject"`
	Bot    *api.BotGit           `json:"bot"`
	Refs   map[string]string     `json:"refs"`
	Answer api.BotAccessAnswer   `json:"answer"`
}

func loadAccessFixtures(t *testing.T) []accessFixture {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "docs", "hooks", "fixtures", "bot-access.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []accessFixture
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		if line := strings.TrimSpace(scan.Text()); line != "" {
			var c accessFixture
			if err := json.Unmarshal([]byte(line), &c); err != nil {
				t.Fatalf("%s: %v", line, err)
			}
			out = append(out, c)
		}
	}
	return out
}

// TestAccessFixtures pins lich's answers to the bytes the plugin's tests read.
func TestAccessFixtures(t *testing.T) {
	for _, c := range loadAccessFixtures(t) {
		if c.Reject != "" {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			r := newRig(t, "s1")
			kinds := map[string]refKind{"branch": refBranch, "tag": refTag}
			refs := fakeRefs{kinds: map[string]refKind{}}
			for name, kind := range c.Refs {
				refs.kinds[name] = kinds[kind]
			}
			r.refs = refs
			if c.Bot != nil {
				r.bot(t, "s1")
				if _, err := r.SetGit(t.Context(), api.SetBotGitOptions{SessionID: "s1", Git: *c.Bot}); err != nil {
					t.Fatal(err)
				}
			}
			req := *c.Body
			req.Tool, req.MCPTool = strings.TrimSpace(req.Tool), strings.TrimSpace(req.MCPTool)
			if got := r.Access(t.Context(), req); got != c.Answer {
				t.Errorf("answer = %+v, want %+v", got, c.Answer)
			}
		})
	}
}
