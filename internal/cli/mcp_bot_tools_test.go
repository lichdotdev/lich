package cli

import (
	"context"
	"net"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/routes"
	"github.com/lichdotdev/lich/internal/rpc"
	"github.com/lichdotdev/lich/internal/spawn"
	"github.com/lichdotdev/lich/internal/store"
)

// botCardSessions is cardSessions where "bot-" ids work for a bot, one of them
// a subagent card.
type botCardSessions struct{ cardSessions }

func (s botCardSessions) LoadState(ctx context.Context, opts api.None) ([]store.Project, error) {
	projects, err := s.cardSessions.LoadState(ctx, opts)
	for _, p := range providers.Registry {
		for _, id := range []string{"bot-" + p.ID, "card-bot-" + p.ID} {
			projects[0].Sessions = append(projects[0].Sessions, store.Session{ID: id, Label: id, Kind: p.ID})
		}
	}
	return projects, err
}

func (botCardSessions) BotSession(id string) (bool, error) {
	return strings.Contains(id, "bot-"), nil
}

func TestMCPGivesABotNoFolderTools(t *testing.T) {
	t.Parallel()
	dispatcher := rpc.New()
	routes.Relay(dispatcher, relay.New(botCardSessions{}, &wiredTerminal{}, nil))
	server := httptest.NewServer(dispatcher)
	t.Cleanup(server.Close)
	port := strconv.Itoa(server.Listener.Addr().(*net.TCPAddr).Port)

	folders := []string{"list_folders", "rename_folder", "color_folder", "file_session"}
	for _, p := range providers.Registry {
		t.Run(p.ID, func(t *testing.T) {
			t.Parallel()
			// cardSessions reads the depth off the "card-" prefix.
			for id, total := range map[string]int{
				"bot-" + p.ID:      len(mcpTools) - len(folders),
				"card-bot-" + p.ID: len(cardTools),
			} {
				tools := listTools(t, port, id)
				for _, name := range folders {
					if _, listed := tools[name]; listed {
						t.Errorf("%s got %s", id, name)
					}
				}
				open := tools["open_session"]
				if _, has := open.InputSchema.Properties["folder"]; has || !strings.Contains(open.Description, botOpenUsage) {
					t.Errorf("%s: open_session = %+v, want no folder and the bot's note", id, open)
				}
				if len(tools) != total {
					t.Errorf("%s got %d tools, want %d", id, len(tools), total)
				}
			}
			top := listTools(t, port, "top-"+p.ID)["open_session"]
			if _, has := top.InputSchema.Properties["folder"]; !has || strings.Contains(top.Description, botOpenUsage) {
				t.Errorf("a session that is no bot's lost open_session's folder: %+v", top)
			}
		})
	}
}

// An ignored folder is said, not refused.
func TestIgnoredFolderIsSaid(t *testing.T) {
	for _, lang := range prompt.Langs {
		said := strings.TrimSpace(prompt.For(lang).FolderIgnored)
		if said == "" {
			t.Fatalf("%s: no FolderIgnored", lang)
		}
		opened := openedText(lang, spawn.Session{Label: "x", Kind: "claude", FolderIgnored: true})
		filed := filedText(lang, spawn.Filed{Label: "x", FolderIgnored: true})
		if !slices.Equal([]bool{strings.Contains(opened, said), strings.Contains(filed, said)}, []bool{true, true}) {
			t.Errorf("%s: opened %q, filed %q; want both to say %q", lang, opened, filed, said)
		}
	}
}
