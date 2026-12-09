package bots

import (
	"slices"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// fakeLibrary holds gockup and postgres, postgres handed to every session.
type fakeLibrary struct{ asked []string }

func (l *fakeLibrary) BotServers(provider, profile string) []api.BotMCPServer {
	l.asked = append(l.asked, provider+"/"+profile)
	return []api.BotMCPServer{{Name: "gockup", Command: "gockup mcp"}, {Name: "postgres", Command: "npx pg", Everywhere: true}}
}

// The servers a bot switches on reach the sessions it works for, its seats
// included, and no other.
func TestMCPOfReachesTheSeat(t *testing.T) {
	r := newRig(t, "ada", "seat", "other")
	r.bot(t, "ada")
	if err := r.db.SetSessionFilesKey("seat", "ada"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetMCP(t.Context(), api.SetBotMCPOptions{SessionID: "ada", Name: "gockup", On: true}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		session string
		want    []string
	}{{"ada", []string{"gockup"}}, {"seat", []string{"gockup"}}, {"other", nil}} {
		if got := r.MCPOf(tc.session); !slices.Equal(got, tc.want) {
			t.Errorf("MCPOf(%s) = %v, want %v", tc.session, got, tc.want)
		}
	}
	if _, err := r.SetMCP(t.Context(), api.SetBotMCPOptions{SessionID: "ada", Name: "gockup"}); err != nil {
		t.Fatal(err)
	}
	if got := r.MCPOf("seat"); len(got) != 0 {
		t.Errorf("MCPOf after switching off = %v", got)
	}
	if _, err := r.SetMCP(t.Context(), api.SetBotMCPOptions{SessionID: "other", Name: "gockup", On: true}); err == nil {
		t.Error("a session that is no bot took a server")
	}
}

// The Files sub-tab lists the library's servers as the bot has them, and says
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
			if !slices.Equal(lib.asked, []string{p.ID + "/"}) {
				t.Errorf("library asked for %v, want the bot's provider in Personal", lib.asked)
			}
		})
	}
}
