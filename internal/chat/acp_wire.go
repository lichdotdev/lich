package chat

import (
	"encoding/json"
	"log/slog"

	"github.com/lichdotdev/lich/internal/terminal"
)

// Every struct here lists its fields in alphabetical JSON key order: the test
// rigs match what the agent read byte for byte.

const (
	jsonRPCVersion     = "2.0"
	acpProtocolVersion = 1
	// jsonRPCMethodNotFound is JSON-RPC 2.0's code for a method the peer does
	// not serve.
	jsonRPCMethodNotFound = -32601
)

// acpRequest is a request lich sends; with no ID it is a notification. Ids
// start at 1, so omitting the zero value never drops a real one.
type acpRequest struct {
	ID      int64  `json:"id,omitempty"`
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

type acpResponse struct {
	Error   *acpError       `json:"error,omitempty"`
	ID      json.RawMessage `json:"id"`
	JSONRPC string          `json:"jsonrpc"`
	Result  any             `json:"result,omitempty"`
}

type acpInitialize struct {
	ClientCapabilities acpClientCaps `json:"clientCapabilities"`
	ClientInfo         acpClientInfo `json:"clientInfo"`
	ProtocolVersion    int           `json:"protocolVersion"`
}

type acpClientCaps struct {
	Elicitation acpElicitationCaps `json:"elicitation"`
	FS          acpFSCaps          `json:"fs"`
	Session     acpSessionCaps     `json:"session"`
	Terminal    bool               `json:"terminal"`
}

type acpFSCaps struct {
	ReadTextFile  bool `json:"readTextFile"`
	WriteTextFile bool `json:"writeTextFile"`
}

// acpCapability is a capability ACP declares by the object's presence; nil
// leaves it undeclared.
type acpCapability struct{}

type acpElicitationCaps struct {
	Form *acpCapability `json:"form,omitempty"`
}

type acpSessionCaps struct {
	Compaction        *acpCapability `json:"compaction,omitempty"`
	PromptSuggestions *acpCapability `json:"promptSuggestions,omitempty"`
}

type acpClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// acpOpenSession is session/new and, with a SessionID, session/load.
// MCPServers is required by the schema: send an empty list, never null.
type acpOpenSession struct {
	Cwd        string               `json:"cwd"`
	MCPServers []terminal.ACPServer `json:"mcpServers"`
	SessionID  string               `json:"sessionId,omitempty"`
}

type acpSessionRef struct {
	SessionID string `json:"sessionId"`
}

type acpPrompt struct {
	Prompt    []map[string]string `json:"prompt"`
	SessionID string              `json:"sessionId"`
}

type acpSetConfigOption struct {
	ConfigID  string `json:"configId"`
	SessionID string `json:"sessionId"`
	Value     string `json:"value"`
}

type acpSetMode struct {
	ModeID    string `json:"modeId"`
	SessionID string `json:"sessionId"`
}

type acpSetModel struct {
	ModelID   string `json:"modelId"`
	SessionID string `json:"sessionId"`
}

type acpPermissionResult struct {
	Outcome acpPermissionOutcome `json:"outcome"`
}

type acpPermissionOutcome struct {
	OptionID string `json:"optionId,omitempty"`
	Outcome  string `json:"outcome"`
}

type acpElicitResult struct {
	Action string `json:"action"`
	// Content is any so that an empty accepted form still goes out as {}.
	Content any `json:"content,omitempty"`
}

func (d *acpDriver) decode(what string, raw json.RawMessage, v any) bool {
	if err := json.Unmarshal(raw, v); err != nil {
		slog.Warn("chat: decode an ACP message", "session", d.c.id, "what", what, "err", err)
		return false
	}
	return true
}
