package terminal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/scope"
)

// botAccessBodyLimit holds a /bot-access body to 64 KiB, the room a long
// shell command line needs (docs/hooks/bot-access.md, Request).
const botAccessBodyLimit = 64 << 10

// botAccessRequest is the /bot-access body (docs/hooks/bot-access.md).
type botAccessRequest struct{ api.BotAccessRequest }

func (r botAccessRequest) session() string { return r.SessionID }

// parseBotAccess reads a /bot-access body: a session, a tool, and a command
// or an MCP tool to judge.
func parseBotAccess(body []byte) (botAccessRequest, error) {
	var req botAccessRequest
	if err := json.Unmarshal(body, &req.BotAccessRequest); err != nil {
		return botAccessRequest{}, fmt.Errorf("invalid bot-access body: %w", err)
	}
	req.Tool = strings.TrimSpace(req.Tool)
	req.MCPTool = strings.TrimSpace(req.MCPTool)
	switch {
	case req.SessionID == "":
		return botAccessRequest{}, errors.New("bot-access request missing session_id")
	case req.Tool == "":
		return botAccessRequest{}, errors.New("bot-access request missing tool")
	case strings.TrimSpace(req.Command) == "" && req.MCPTool == "":
		return botAccessRequest{}, errors.New("bot-access request has neither command nor mcp_tool")
	}
	return req, nil
}

// botAccessDecider answers /bot-access (internal/bots, Access).
type botAccessDecider func(context.Context, api.BotAccessRequest) api.BotAccessAnswer

// botAccessHook answers a shell command or MCP tool a session is about to run
// with lich's decision, 200 and JSON whatever it is.
func (t *transport) botAccessHook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	c, ok := t.callerOf(r)
	if !ok {
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, botAccessBodyLimit))
	if err != nil {
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}
	plugin := r.Header.Get(pluginVersionHeader)
	req, err := parseBotAccess(body)
	if err != nil {
		slog.Warn("hook: bad payload", "path", r.URL.Path, "plugin", pluginLabel(plugin), "err", err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !c.ownSession(req.SessionID) {
		http.Error(w, "the token belongs to another session", http.StatusForbidden)
		return
	}
	t.plugins.note(req.SessionID, plugin)
	t.mu.Lock()
	decide := t.decideBotAccess
	t.mu.Unlock()
	answer := api.BotAccessAnswer{Decision: api.BotAccessAllow}
	if decide != nil {
		ctx := r.Context()
		if c.scoped() {
			ctx = scope.With(ctx, c.session)
		}
		answer = decide(ctx, req.BotAccessRequest)
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(answer); err != nil {
		slog.Warn("hook: write bot-access answer", "err", err)
	}
}

// SetBotAccess wires what answers /bot-access: internal/bots' Access.
// Startup wiring, before any session runs; with none every call is allowed.
func (s *Service) SetBotAccess(fn func(context.Context, api.BotAccessRequest) api.BotAccessAnswer) {
	if s.ws == nil {
		return
	}
	s.ws.mu.Lock()
	s.ws.decideBotAccess = fn
	s.ws.mu.Unlock()
}

// PluginRelease is the lich-plugin release session id's hooks last named, ""
// when none reported.
func (s *Service) PluginRelease(id string) string {
	if s.ws == nil {
		return ""
	}
	return s.ws.plugins.of(id)
}
