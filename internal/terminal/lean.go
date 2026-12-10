package terminal

import (
	"fmt"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/library"
	"github.com/lichdotdev/lich/internal/providers"
	"github.com/lichdotdev/lich/internal/subagent"
)

// A lean session (store.SetSessionLean: a channel seat or a routine's session)
// spawns as a card that brings the library's servers and nothing of the
// person's own setup (subagent.Cards.Seat), and, where its provider takes
// more than a card's routes, these too (docs/ceilings.md names the providers
// that take none).

// SetSeatCard wires what a lean session brings (subagent.Cards.Seat). Startup
// wiring, before any spawn; without it a lean session starts as any other.
func (s *Service) SetSeatCard(fn func(provider string) subagent.Card) { s.seatCard = fn }

// seatCardFor is what lean session id brings, false for a session that is
// not lean or is a card, whose own settings it keeps.
func (s *Service) seatCardFor(id, kind string, depth int) (subagent.Card, bool) {
	if depth > 0 || s.seatCard == nil || !s.store.SessionLean(id) {
		return subagent.Card{}, false
	}
	return s.seatCard(kind), true
}

// claudeStrictMCPFlag has Claude Code load only --mcp-config's servers, which
// hold lich's, the library's and the bot's: the claude.ai connectors and a
// project's .mcp.json, which a card's deniedMcpServers cannot name, stay out
// too (measured on 2.1.337: eight servers down to lich's one).
const claudeStrictMCPFlag = "--strict-mcp-config"

// codexNoMemories turns off Codex's memories feature, off by default and
// listed by `codex features list` (0.170.0), for a person who turned it on.
const codexNoMemories = "features.memories=false"

// leanArgs are the global options a seat card's spawn of kind adds to the
// card's own routes: Codex turns each of the person's servers off by name,
// which -c merges into their entry (measured on 0.170.0), unless the library
// hands one under the same name.
func leanArgs(kind string, card subagent.Card, lib library.Delivery) []string {
	switch kind {
	case providers.Claude:
		return []string{claudeStrictMCPFlag}
	case providers.Codex:
		out := []string{codexConfigFlag, codexNoMemories}
		for _, name := range card.LeftNames(api.SubagentBringMCP) {
			if _, handed := lib.MCP[name]; !handed && codexKey.MatchString(name) {
				out = append(out, codexConfigFlag, fmt.Sprintf("mcp_servers.%s.enabled=false", name))
			}
		}
		return out
	}
	return nil
}
