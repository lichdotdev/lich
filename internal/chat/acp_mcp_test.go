//go:build !windows

package chat

import (
	"slices"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/library"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/terminal"
)

// botLibrary hands a bot's session gockup the way internal/library does for
// a provider whose chat takes it over ACP.
type botLibrary struct{}

func (botLibrary) Deliver(_, _, _ string, bot []string) library.Delivery {
	if !slices.Contains(bot, "gockup") {
		return library.Delivery{}
	}
	return library.Delivery{BotMCP: map[string]library.Server{"gockup": {Command: "gockup", Args: []string{"mcp"}}}}
}

// A bot's chat hands its own servers to session/new and, on a resume, to
// session/load, on every provider whose chat speaks ACP.
func TestACPChatHandsTheBotsServers(t *testing.T) {
	const want = `"mcpServers":[{"args":["mcp"],"command":"gockup","env":[],"name":"gockup"}]`
	for _, kind := range []string{providers.Antigravity, providers.OMP, providers.Cursor, providers.Kiro} {
		t.Run(kind, func(t *testing.T) {
			r := newRig(t, kind)
			r.term.SetLibrary(botLibrary{})
			r.term.SetBot(func(id string) (string, []string) {
				if id == "s1" {
					return "", []string{"gockup"}
				}
				return "", nil
			})
			if err := r.setView(api.ViewChat); err != nil {
				t.Fatalf("SetView: %v", err)
			}
			log := r.fakeLog()
			for line := range strings.SplitSeq(log, "\n") {
				if strings.Contains(line, `"session/new"`) && !strings.Contains(line, want) {
					t.Errorf("session/new = %s, want the bot's server", line)
				}
			}
			if !strings.Contains(log, `"session/new"`) {
				t.Errorf("no session/new in %q", log)
			}
		})
	}
}

// Crush reads a bot's servers from its composed config in the chat too, and
// would run a second copy of each handed over ACP.
func TestCrushChatHandsNoServersOverACP(t *testing.T) {
	r := newRig(t, providers.Crush)
	r.term.SetLibrary(botLibrary{})
	r.term.SetBot(func(string) (string, []string) { return "", []string{"gockup"} })
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	if log := r.fakeLog(); !strings.Contains(log, `"mcpServers":[]`) {
		t.Errorf("fake log = %q, want a session/new with no servers", log)
	}
}

// A resumed bot chat hands them to session/load too.
func TestACPChatHandsTheBotsServersOnLoad(t *testing.T) {
	r := newRig(t, providers.OMP)
	r.term.SetLibrary(botLibrary{})
	r.term.SetBot(func(string) (string, []string) { return "", []string{"gockup"} })
	_ = r.db.SetProviderSession("s1", "omp-conv")
	r.writeOMPSession("omp-conv")
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	for line := range strings.SplitSeq(r.fakeLog(), "\n") {
		if strings.Contains(line, `"session/load"`) && !strings.Contains(line, `"name":"gockup"`) {
			t.Errorf("session/load = %s, want the bot's server", line)
		}
	}
	if !strings.Contains(r.fakeLog(), `"session/load"`) {
		t.Error("the chat did not load its conversation")
	}
}

// A remote server reaches only an agent whose mcpCapabilities name its
// transport: ACP refuses a whole session/new over one it does not take.
func TestACPTakesRemoteServersByCapability(t *testing.T) {
	servers := []terminal.ACPServer{{Name: "local", Command: "x"}, {Name: "web", Type: "http", URL: "u"}, {Name: "stream", Type: "sse", URL: "u"}}
	var names []string
	for _, sv := range acpTakes(servers, map[string]bool{"http": true, "sse": false}) {
		names = append(names, sv.Name)
	}
	if !slices.Equal(names, []string{"local", "web"}) {
		t.Errorf("taken %v, want the stdio one and the http one", names)
	}
	if got := acpTakes(nil, nil); got == nil || len(got) != 0 {
		t.Errorf("no servers = %#v, want an empty list, never null", got)
	}
}
