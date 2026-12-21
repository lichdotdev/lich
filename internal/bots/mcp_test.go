package bots

import (
	"slices"
	"sync"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/library"
	"github.com/lichdotdev/lich/internal/providers"
)

// fakeLibrary holds gockup and postgres, postgres handed to every session.
type fakeLibrary struct {
	mu    sync.Mutex
	asked []string
}

func (l *fakeLibrary) BotServers(provider, profile string) []api.BotMCPServer {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = append(l.asked, provider+"/"+profile)
	return []api.BotMCPServer{{Name: "gockup", Command: "gockup mcp"}, {Name: "postgres", Command: "npx pg", Everywhere: true}}
}

// The servers a bot switches on reach the sessions it works for, its seats
// included, and no other.
func TestSpawnOfMCPReachesTheSeat(t *testing.T) {
	r := newRig(t, "ada", "other")
	r.bot(t, "ada")
	r.SetLibrary(&fakeLibrary{})
	opened, err := r.sp.OpenSeat(t.Context(), "ada", "ada #launch")
	if err != nil {
		t.Fatal(err)
	}
	seat := opened.ID
	if _, err := r.SetMCP(t.Context(), api.SetBotMCPOptions{SessionID: "ada", Name: "gockup", On: true}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		session string
		want    []string
	}{{"ada", []string{"gockup"}}, {seat, []string{"gockup"}}, {"other", nil}} {
		if _, got := r.SpawnOf(tc.session); !slices.Equal(got, tc.want) {
			t.Errorf("SpawnOf(%s) servers = %v, want %v", tc.session, got, tc.want)
		}
	}
	if _, err := r.SetMCP(t.Context(), api.SetBotMCPOptions{SessionID: "ada", Name: "gockup"}); err != nil {
		t.Fatal(err)
	}
	if _, got := r.SpawnOf(seat); len(got) != 0 {
		t.Errorf("SpawnOf servers after switching off = %v", got)
	}
	if _, err := r.SetMCP(t.Context(), api.SetBotMCPOptions{SessionID: "other", Name: "gockup", On: true}); err == nil {
		t.Error("a session that is no bot took a server")
	}
	for _, name := range []string{"", "nowhere"} {
		if _, err := r.SetMCP(t.Context(), api.SetBotMCPOptions{SessionID: "ada", Name: name, On: true}); err == nil {
			t.Errorf("SetMCP took %q, which the library does not hold", name)
		}
	}
}

// The servers reach the bot and what works for it, never a chat it left: the
// left chat keeps the files key the bot moved with, after one runtime change
// as after two.
func TestSpawnOfMCPLeavesTheFormerChats(t *testing.T) {
	r := newRig(t, "ada")
	r.bot(t, "ada")
	r.SetLibrary(&fakeLibrary{})
	if _, err := r.SetMCP(t.Context(), api.SetBotMCPOptions{SessionID: "ada", Name: "gockup", On: true}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"codex", "opencode"} {
		if _, err := r.SetRuntime(t.Context(), api.SetBotRuntimeOptions{SessionID: onlyBot(t, r), Kind: kind}); err != nil {
			t.Fatal(err)
		}
	}
	bot := onlyBot(t, r)
	seat, err := r.sp.OpenSeat(t.Context(), bot, "ada #launch")
	if err != nil {
		t.Fatal(err)
	}
	former, _, _ := r.db.Bot(bot)
	gockup := []string{"gockup"}
	for _, tc := range []struct {
		name, session string
		want          []string
	}{
		{"the bot", bot, gockup},
		{"its seat, not recorded yet", seat.ID, gockup},
		{"the chat it left last", former.Former, nil},
		{"the chat it left first", "ada", nil},
	} {
		home, got := r.SpawnOf(tc.session)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s (%s): servers %v, want %v", tc.name, tc.session, got, tc.want)
		}
		if home == "" {
			t.Errorf("%s (%s): no home; every session sharing the bot's files writes it", tc.name, tc.session)
		}
	}
}

// onlyBot is the session the rig's one bot runs in now.
func onlyBot(t *testing.T, r *rig) string {
	t.Helper()
	bots, err := r.db.Bots()
	if err != nil || len(bots) != 1 {
		t.Fatalf("bots = %+v, %v; want one", bots, err)
	}
	return bots[0].SessionID
}

// Switches flipped at once each keep their change: the list is read and
// written under one lock.
func TestSetMCPConcurrentSwitchesKeepEveryChange(t *testing.T) {
	r := newRig(t, "ada")
	r.bot(t, "ada")
	r.SetLibrary(&fakeLibrary{})
	var wg sync.WaitGroup
	for _, name := range []string{"gockup", "postgres"} {
		wg.Go(func() {
			if _, err := r.SetMCP(t.Context(), api.SetBotMCPOptions{SessionID: "ada", Name: name, On: true}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if _, got := r.SpawnOf("ada"); !slices.Equal(got, []string{"gockup", "postgres"}) {
		t.Errorf("servers after two switches at once = %v, want both", got)
	}
}

// The Bot tab's settings list the library's servers as the bot has them, and says
// whether its provider takes them only in a chat.
func TestFilesListsTheBotsServers(t *testing.T) {
	for _, p := range providers.Registry {
		t.Run(p.ID, func(t *testing.T) {
			r := newRigOf(t, p.ID, "ada")
			r.bot(t, "ada")
			lib := &fakeLibrary{}
			r.SetLibrary(lib)
			if _, err := r.SetMCP(t.Context(), api.SetBotMCPOptions{SessionID: "ada", Name: "gockup", On: true}); err != nil {
				t.Fatal(err)
			}
			files, err := r.Files(t.Context(), api.SessionIDOptions{ID: "ada"})
			if err != nil {
				t.Fatal(err)
			}
			want := []api.BotMCPServer{{Name: "gockup", Command: "gockup mcp", On: true}, {Name: "postgres", Command: "npx pg", On: true, Everywhere: true}}
			if !slices.Equal(files.MCP, want) {
				t.Errorf("MCP = %+v, want %+v", files.MCP, want)
			}
			chatOnly := p.ID == providers.Antigravity || p.ID == providers.OMP || p.ID == providers.Cursor
			if files.MCPChatOnly != chatOnly {
				t.Errorf("MCPChatOnly = %v, want %v", files.MCPChatOnly, chatOnly)
			}
			if files.MCPNone != library.NoBotMCP(p.ID) {
				t.Errorf("MCPNone = %v, want %v", files.MCPNone, library.NoBotMCP(p.ID))
			}
			// SetMCP asks the library too, to check the name, so every ask counts.
			if len(lib.asked) == 0 || slices.ContainsFunc(lib.asked, func(a string) bool { return a != p.ID+"/" }) {
				t.Errorf("library asked for %v, want the bot's provider in Personal", lib.asked)
			}
		})
	}
}
