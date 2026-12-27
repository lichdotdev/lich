package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/artifact"
	"github.com/lichdotdev/lich/internal/prompt"
	"github.com/lichdotdev/lich/internal/relay"
	"github.com/lichdotdev/lich/internal/spawn"
)

// `lich mcp` is the same surface as the commands beside it, offered as MCP
// tools instead of as argv. It exists because a command line only helps an
// agent that already knows the command exists: a slash command has to be typed,
// a documented flag has to be read. An MCP tool is in the agent's own tool list
// from the first turn, so nobody has to be told anything — which is the whole
// point, since the person who would need telling is the one who does not read
// release notes.
//
// It speaks the stdio transport: one JSON-RPC 2.0 message per line on stdin and
// stdout. stdout therefore carries protocol and nothing else — anything this
// package would print for a human goes to stderr, which the host logs.
//
// Registration is stdio rather than HTTP for one reason: the config lich passes
// at spawn lands in the provider's argv, and /proc/<pid>/cmdline is readable by
// any user on the machine while /proc/<pid>/environ is not. A URL registration
// would put ?token= in argv. A stdio one carries no secret at all — the server
// inherits the coordinates from the PTY's environment, where they already were.

// mcpProtocolVersion is what initialize advertises when a client asks for
// nothing. A client that names its own version gets that version back: this
// implements the tools subset, which every legacy revision of the protocol
// carries unchanged, so agreeing with the client costs nothing and refusing it
// would only lose a working session over a date.
//
// That echo covers the initialize era only. From 2026-07-28 there is no
// handshake: each request names its version in _meta, and a version outside
// mcpModernVersions is refused, since the client retries with one listed there.
const mcpProtocolVersion = "2025-06-18"

// mcpModernVersions are the per-request protocol versions this server serves.
var mcpModernVersions = []string{"2026-07-28"}

// mcpCacheTTL is how long a client may hold server/discover and tools/list.
// Both are compiled into the binary, and lich spawns a new `lich mcp` for every
// session, so they only change across a lich upgrade. An hour bounds how long a
// client that keeps its cache past a restart can show the old list.
const mcpCacheTTL = time.Hour

// mcpMaxWait caps how long any tool here blocks, whatever the caller asks for.
//
// Claude Code moves an MCP call that runs past 120 seconds into the background
// and delivers its result later as a notification. A tool that waits longer
// therefore does not wait at all — it detaches, and the agent reports that it is
// "waiting in the background" while the answer lands somewhere it has stopped
// looking. Seen on the first real run, at the caller's own request: it asked for
// 120 seconds and then 180.
//
// The ticket is what makes the cap cheap. A wait that ends unanswered costs one
// more tool call, inside the agent's own turn, instead of a detached task.
const mcpMaxWait = 90

// jsonRPC frames one message in either direction. ID is absent on a
// notification, which is answered with nothing at all.
type jsonRPC struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// JSON-RPC error codes this server can emit.
const (
	codeMethodNotFound             = -32601
	codeInvalidParams              = -32602
	codeUnsupportedProtocolVersion = -32022
)

// mcpTool is one entry in the tool list. run returns the text the agent sees;
// an error it returns is reported as a failed tool call rather than as a
// protocol error, so the agent reads what went wrong and can act on it.
// ReadOnly marks the tools that change nothing, which a client may auto-allow.
type mcpTool struct {
	Name        string
	Description string
	Schema      map[string]any
	ReadOnly    bool
	Run         func(ctx context.Context, c *client, args mcpArgs) (string, error)
}

// privateToolUsage describes the private argument of the two tools that hand a
// session a task.
const privateToolUsage = "Set this when you are a subagent or workflow step running inside " +
	"a session rather than the session's own agent. The result is then yours alone: no " +
	"lich-notification announces it, and wait_for_answer without a ticket never returns it — " +
	"wait on this ticket to get it."

// mcpInstructions is the server's own briefing, injected into the client's
// system prompt at initialize. The tool descriptions each explain one door;
// this is the only place the whole journey — fan out, carry on, collect — is
// told as one, and the difference between an agent that orchestrates and one
// that never realizes it could.
//
// The artifact paragraph names the session's own folder, so an agent whose
// file tools take no variables can write there; a lich mcp started outside a
// lich session has none, and the paragraph is left out. cards is what it says
// of subagent cards (mcpCards).
func mcpInstructions(lang prompt.Lang, cards string) string {
	catalog := prompt.For(lang)
	text := fmt.Sprintf(catalog.MCPInstructions, relay.ToolReply, cards)
	if dir := os.Getenv(artifact.EnvVar); dir != "" {
		text += "\n\n" + fmt.Sprintf(catalog.MCPArtifacts, dir)
	}
	return text
}

// mcpCards is what the instructions say of subagent cards for this session:
// the catalog's sentences, unless lich says its provider's cards are off
// (Settings › Subagents). Outside a session, or with lich out of reach, the
// sentences stay, as they read before the setting existed.
func (c *client) mcpCards(lang prompt.Lang) string {
	text := prompt.For(lang).MCPSubagentCards
	id := c.sessionID()
	if id == "" {
		return text
	}
	state, err := callMethod(context.Background(), c, api.SubagentCardsOn, api.SessionIDOptions{ID: id}, shortCall)
	if err != nil || state.Cards {
		return text
	}
	return ""
}

// serveMCP runs the stdio server until its input ends. Messages are answered
// one at a time, in order, but input is read the whole time: a cancellation for
// the call in flight has to reach it while it is still blocked.
func (c *client) serveMCP(args []string) error {
	flags := newFlagSet("mcp")
	if err := c.parse(flags, args); err != nil {
		return err
	}
	if c.stdin == nil {
		return fmt.Errorf("no input to serve")
	}

	messages := make(chan jsonRPC)
	readErr := make(chan error, 1)
	go readMCP(c.stdin, messages, readErr)

	encoder := json.NewEncoder(c.stdout)
	var queued []jsonRPC
	for {
		var request jsonRPC
		if len(queued) > 0 {
			request, queued = queued[0], queued[1:]
		} else if next, ok := <-messages; ok {
			request = next
		} else {
			break
		}
		response, answer, arrived := c.runMCP(request, messages)
		queued = append(queued, arrived...)
		if !answer {
			continue
		}
		if err := encoder.Encode(response); err != nil {
			return fmt.Errorf("write message: %w", err)
		}
	}
	if err := <-readErr; !errors.Is(err, io.EOF) {
		return fmt.Errorf("read message: %w", err)
	}
	return nil
}

// readMCP decodes messages off the input until it ends or stops parsing, then
// closes messages after reporting why.
func readMCP(input io.Reader, messages chan<- jsonRPC, readErr chan<- error) {
	decoder := json.NewDecoder(input)
	for {
		var message jsonRPC
		if err := decoder.Decode(&message); err != nil {
			readErr <- err
			close(messages)
			return
		}
		messages <- message
	}
}

// runMCP answers one message. A tool call runs while the input is still being
// read, because it can block for a minute and a client whose user interrupts it
// (Esc) says so with notifications/cancelled: the call's context is cancelled,
// which drops its request to lich, and the call is not answered, as the protocol
// asks. Anything else arriving meanwhile is handed back to be answered next.
func (c *client) runMCP(request jsonRPC, messages <-chan jsonRPC) (jsonRPC, bool, []jsonRPC) {
	if request.Method != "tools/call" || len(request.ID) == 0 {
		response, answer := c.handleMCP(context.Background(), request)
		return response, answer, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type outcome struct {
		response jsonRPC
		answer   bool
	}
	done := make(chan outcome, 1)
	go func() {
		response, answer := c.handleMCP(ctx, request)
		done <- outcome{response, answer}
	}()

	var arrived []jsonRPC
	for {
		select {
		case o := <-done:
			if ctx.Err() != nil {
				return jsonRPC{}, false, arrived
			}
			return o.response, o.answer, arrived
		case message, ok := <-messages:
			switch {
			case !ok:
				messages = nil
			case cancels(message, request.ID):
				cancel()
			default:
				arrived = append(arrived, message)
			}
		}
	}
}

// cancels reports whether message is the client withdrawing the request with id.
func cancels(message jsonRPC, id json.RawMessage) bool {
	if message.Method != "notifications/cancelled" {
		return false
	}
	var params struct {
		RequestID json.RawMessage `json:"requestId"`
	}
	if err := json.Unmarshal(message.Params, &params); err != nil {
		return false
	}
	return bytes.Equal(bytes.TrimSpace(params.RequestID), bytes.TrimSpace(id))
}

// handleMCP answers one message. The second return is false for a notification,
// which the protocol says gets no reply — answering one is a protocol error on
// this side, not a courtesy.
//
// A request whose _meta names a protocol version is modern and its result says
// so; one without is legacy and gets the bytes an initialize-era client has
// always got, since nobody has measured what a strict legacy client does with
// fields its revision never defined.
func (c *client) handleMCP(ctx context.Context, request jsonRPC) (jsonRPC, bool) {
	if len(request.ID) == 0 {
		return jsonRPC{}, false
	}
	response := jsonRPC{Version: "2.0", ID: request.ID}
	requested, modern := requestedProtocol(request.Params)
	if modern && !slices.Contains(mcpModernVersions, requested) {
		response.Error = &jsonRPCError{
			Code:    codeUnsupportedProtocolVersion,
			Message: "Unsupported protocol version",
			Data:    map[string]any{"supported": mcpModernVersions, "requested": requested},
		}
		return response, true
	}
	if modern && request.Method == "initialize" {
		response.Error = &jsonRPCError{Code: codeMethodNotFound, Message: "initialize has no modern counterpart; use server/discover"}
		return response, true
	}

	var result map[string]any
	switch request.Method {
	case "initialize":
		lang := c.lang()
		result = mcpHandshake(request.Params, c.version, lang, c.mcpCards(lang))
	case "server/discover":
		lang := c.lang()
		result = mcpDiscovery(lang, c.mcpCards(lang))
	case "tools/list":
		result = map[string]any{"tools": mcpToolList(c.offeredTools(ctx))}
	case "tools/call":
		result, response.Error = c.callMCPTool(ctx, request.Params)
	case "ping":
		result = map[string]any{}
	default:
		response.Error = &jsonRPCError{Code: codeMethodNotFound, Message: "unknown method " + request.Method}
	}
	if result == nil {
		return response, true
	}
	if modern || request.Method == "server/discover" {
		markModern(request.Method, result, c.version)
	}
	response.Result = result
	return response, true
}

// requestedProtocol reads the version a modern request names in its _meta. The
// second return is false for a legacy request, which names none.
func requestedProtocol(params json.RawMessage) (string, bool) {
	var envelope struct {
		Meta struct {
			ProtocolVersion *string `json:"io.modelcontextprotocol/protocolVersion"`
		} `json:"_meta"`
	}
	if err := json.Unmarshal(params, &envelope); err != nil || envelope.Meta.ProtocolVersion == nil {
		return "", false
	}
	return *envelope.Meta.ProtocolVersion, true
}

// mcpDiscovery answers server/discover, the modern era's counterpart of
// initialize: the same capabilities and briefing, without a session.
func mcpDiscovery(lang prompt.Lang, cards string) map[string]any {
	return map[string]any{
		"supportedVersions": mcpModernVersions,
		"capabilities":      map[string]any{"tools": map[string]any{}},
		"instructions":      mcpInstructions(lang, cards),
	}
}

// markModern adds what a modern result carries over a legacy one. Both are
// cached privately, since one session's copy is not another's: discovery's
// briefing is written in the calling session's language, and a subagent card or a
// bot's session is listed fewer tools (offeredTools).
func markModern(method string, result map[string]any, version string) {
	result["resultType"] = "complete"
	result["_meta"] = map[string]any{"io.modelcontextprotocol/serverInfo": mcpServerInfo(version)}
	if method == "server/discover" || method == "tools/list" {
		result["ttlMs"] = mcpCacheTTL.Milliseconds()
		result["cacheScope"] = "private"
	}
}

func mcpServerInfo(version string) map[string]any {
	return map[string]any{"name": relay.MCPServerName, "version": version}
}

// mcpHandshake answers initialize, echoing the client's protocol version when
// it named one (see mcpProtocolVersion).
func mcpHandshake(params json.RawMessage, version string, lang prompt.Lang, cards string) map[string]any {
	var asked struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(params, &asked)
	protocol := asked.ProtocolVersion
	if protocol == "" {
		protocol = mcpProtocolVersion
	}
	return map[string]any{
		"protocolVersion": protocol,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      mcpServerInfo(version),
		"instructions":    mcpInstructions(lang, cards),
	}
}

// callMCPTool runs one tool. A tool that fails answers with isError so the
// agent sees the reason; only an unknown tool or unreadable arguments are
// protocol errors.
func (c *client) callMCPTool(ctx context.Context, params json.RawMessage) (map[string]any, *jsonRPCError) {
	var call struct {
		Name      string  `json:"name"`
		Arguments mcpArgs `json:"arguments"`
	}
	if err := json.Unmarshal(params, &call); err != nil {
		return nil, &jsonRPCError{Code: codeInvalidParams, Message: err.Error()}
	}
	for _, tool := range mcpTools {
		if tool.Name != call.Name {
			continue
		}
		text, err := tool.Run(ctx, c, call.Arguments)
		if err != nil {
			return mcpText(err.Error(), true), nil
		}
		return mcpText(text, false), nil
	}
	return nil, &jsonRPCError{Code: codeInvalidParams, Message: "unknown tool " + call.Name}
}

// mcpText is a tool result: MCP carries them as content blocks, and everything
// here is text.
func mcpText(text string, failed bool) map[string]any {
	result := map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}
	if failed {
		result["isError"] = true
	}
	return result
}

// offeredTools is the tool list this server shows: a subagent card gets
// cardTools, everything else every tool, and a session that works for a bot
// either one without the folders (botSessionTools). A session lich cannot name is offered
// everything, as before lich knew cards.
func (c *client) offeredTools(ctx context.Context) []mcpTool {
	if c.sessionID() == "" {
		return mcpTools
	}
	self, err := callMethod(ctx, c, api.RelaySelf, relay.SelfOptions{From: c.sessionID()}, shortCall)
	if err != nil {
		fmt.Fprintf(c.stderr, "lich mcp: offering every tool, since this session's subagent depth could not be read: %v\n", err)
		return mcpTools
	}
	tools := mcpTools
	if self.Subagent > 0 {
		tools = cardTools
	}
	if self.UnderBot {
		tools = botSessionTools(tools)
	}
	return tools
}

const botOpenUsage = " The new session stays under your bot in the sidebar, in no folder."

// botSessionTools is tools for a session that works for a bot, whose sessions
// are filed in no folder: no folder tools, and open_session without one.
func botSessionTools(tools []mcpTool) []mcpTool {
	tools = slices.DeleteFunc(slices.Clone(tools), func(tool mcpTool) bool {
		return slices.ContainsFunc(folderTools, func(folder mcpTool) bool { return folder.Name == tool.Name })
	})
	for i, tool := range tools {
		if tool.Name != "open_session" {
			continue
		}
		properties := maps.Clone(tool.Schema["properties"].(map[string]any))
		delete(properties, "folder")
		tools[i].Schema = maps.Clone(tool.Schema)
		tools[i].Schema["properties"] = properties
		tools[i].Description += botOpenUsage
	}
	return tools
}

func mcpToolList(tools []mcpTool) []map[string]any {
	list := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		entry := map[string]any{
			"name":        tool.Name,
			"description": tool.Description,
			"inputSchema": tool.Schema,
		}
		if tool.ReadOnly {
			entry["annotations"] = map[string]any{"readOnlyHint": true}
		}
		list = append(list, entry)
	}
	return list
}

// mcpArgs is one tool call's arguments, read leniently: a model that sends a
// number as a string, or omits an optional field, should not lose its turn to a
// type error.
type mcpArgs map[string]any

func (a mcpArgs) text(key string) string {
	switch v := a[key].(type) {
	case string:
		return v
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

// flag reads a boolean, and a string only counts as one when it spells "true".
// A model that sends "false", "yes", or anything else it invented must not read
// as consent, because the one flag this carries discards uncommitted work.
func (a mcpArgs) flag(key string) bool {
	switch v := a[key].(type) {
	case bool:
		return v
	case string:
		return v == "true"
	default:
		return false
	}
}

// optionalFlag is nil for a boolean not given, or given as something that does
// not spell one: what nil keeps must not change on a guess.
func (a mcpArgs) optionalFlag(key string) *bool {
	b, err := strconv.ParseBool(a.text(key))
	if err != nil {
		return nil
	}
	return &b
}

// list reads a list of names: an array, or one string of comma-separated
// names from a model that flattened it. Blank entries are dropped.
func (a mcpArgs) list(key string) []string {
	var raw []string
	switch v := a[key].(type) {
	case []any:
		for _, x := range v {
			raw = append(raw, fmt.Sprint(x))
		}
	case string:
		raw = strings.Split(v, ",")
	}
	var out []string
	for _, x := range raw {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// optionalText reads a string that may be absent: nil when left out, so an
// empty string stays a request of its own.
func (a mcpArgs) optionalText(key string) *string {
	if v, ok := a[key]; !ok || v == nil {
		return nil
	}
	s := a.text(key)
	return &s
}

// seconds reads a wait from the arguments, clamped to what an MCP call may
// block for (see mcpMaxWait). A caller asking for longer gets the cap, not the
// detachment it was heading for.
func (a mcpArgs) seconds(key string) int {
	asked := 0
	switch v := a[key].(type) {
	case float64:
		asked = int(v)
	case string:
		_, _ = fmt.Sscanf(v, "%d", &asked)
	}
	if asked <= 0 || asked > mcpMaxWait {
		return mcpMaxWait
	}
	return asked
}

// schema builds an inputSchema from named properties and the subset of them
// that is required.
func schema(properties map[string]any, required ...string) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{
		"type":       "object",
		"properties": properties,
		"required":   required,
	}
}

func property(kind, description string) map[string]any {
	return map[string]any{"type": kind, "description": description}
}

// listProperty is a property holding a list of strings.
func listProperty(description string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": description}
}

// mcpTools is the whole tool surface. Adding one is an entry here, or in
// folderTools, controlTools, closeProjectTools, serviceTools, browserTools, scheduleTools, checkLogTools, handoffTools, codeTools or threadTools. That is why registering
// MCP once buys every tool lich grows later, on every provider that took the
// registration, with no further per-provider work.
var mcpTools = append([]mcpTool{
	{
		Name: relay.ToolList,
		Description: "List the other lich sessions that are live right now and can be given work. " +
			"Returns each session's label (how it is addressed), its project, which agent runs " +
			"in it, and the state it last reported: `busy` is mid-turn, `done` finished its turn " +
			"and is free, and `waiting` is blocked on a human — a permission prompt nobody has " +
			"answered, so that session can take nothing on until someone does. Tell the user a " +
			"session is waiting instead of sending work into it. An empty state is not reported: " +
			"only some providers report at all, so it says nothing about whether that session is " +
			"free. A busy session may also carry `tool` and `detail`, the tool it is running and " +
			"what it acts on, and a waiting one `reason`, what it is blocked on. The session " +
			"whose card lich's window has on screen, the one the user is looking at, carries " +
			"`focused: true`. A bot carries its `role`.",
		Schema:   schema(map[string]any{}),
		ReadOnly: true,
		Run: func(ctx context.Context, c *client, _ mcpArgs) (string, error) {
			peers, err := callMethod(ctx, c, api.RelayPeers, relay.PeersOptions{From: c.sessionID()}, shortCall)
			if err != nil {
				return "", err
			}
			if len(peers) == 0 {
				return "No other live sessions.", nil
			}
			out, err := json.Marshal(peers)
			if err != nil {
				return "", err
			}
			return string(out), nil
		},
	},
	{
		Name: relay.ToolSend,
		Description: "Give another lich session a task. The task is put at that session's prompt " +
			"as if typed there, or held and delivered when it gets to one rather than " +
			"being lost. Returns the answer when it comes back quickly; for anything " +
			"slower you get a ticket and carry on — when the result is ready, a lich-notification " +
			"block arrives at your prompt, with the result in it or a line saying to collect it " +
			"with wait_for_answer and the ticket, so you never poll. " +
			"Sessions are addressed by the label on their lich card — call list_sessions for " +
			"the labels. If you were given a name like `myrepo-a1b2`, that is a peer-roster " +
			"name from your own cross-session messaging, not a lich label: reach it with your " +
			"own messaging tool instead of this one.",
		Schema: schema(map[string]any{
			"session": property("string",
				"Label of the target session, exactly as list_sessions returns it, or its id from there."),
			"prompt": property("string",
				"What to ask that session's agent to do. Capped at 8 KB: it is typed at a "+
					"terminal prompt, so name the paths, branches and commits to read rather "+
					"than pasting a diff or a file — the target has the repository."),
			"project": property("string", "Project name, needed only when two live sessions share a label."),
			"timeout_seconds": property("number",
				"Seconds to hold the line for a quick answer, at most 90 — longer is capped, "+
					"because a call running past 120s is detached by the client and stops being a "+
					"wait at all. Running out costs nothing: the answer arrives at your prompt."),
			"private": property("boolean", privateToolUsage),
		}, "session", "prompt"),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			method := sendMethod(args.flag("private"))
			timeout := args.seconds("timeout_seconds")
			result, err := callMethod(ctx, c, method, relay.SendOptions{
				From: c.sessionID(), Target: args.text("session"), Project: args.text("project"),
				Prompt: args.text("prompt"), WaitSeconds: timeout,
			}, waitBudget(timeout))
			if err != nil {
				return "", err
			}
			return sendOutcome(c.lang(), result), nil
		},
	},
	{
		Name: relay.ToolCollect,
		Description: "Collect the results of tasks you sent with send_to_session. Without a " +
			"ticket it returns every result that is ready — the one call to make when a " +
			"lich-notification says a result is waiting — and, when none is, holds the line for " +
			"the next one. With no_wait it returns at once instead, with what is ready and " +
			"who still owes one: the look to take mid-turn, where a notification cannot reach you, " +
			"at the points where an answer would change your next step: before delegating " +
			"more, after a long validation, before the final synthesis. Once per such point; " +
			"if nothing is ready, carry on, never call it again in a loop. With a ticket it " +
			"waits on that one errand, and a ticket sent private is collected that way only: " +
			"holding the line on it is not polling. A result a worker-finished block carried with " +
			"a truncated attribute was cut there; its ticket returns it whole.",
		Schema: schema(map[string]any{
			"ticket": property("string",
				"A ticket send_to_session returned. Omit to collect everything that is ready."),
			"timeout_seconds": property("number",
				"Seconds to hold the line when nothing is ready yet, at most 90. Call again for longer."),
			"no_wait": property("boolean",
				"Return at once with whatever is ready instead of holding the line. Takes no ticket."),
		}),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			timeout := args.seconds("timeout_seconds")
			noWait := args.flag("no_wait")
			if ticket := args.text("ticket"); ticket != "" {
				if noWait {
					return "", fmt.Errorf("no_wait collects everything that is ready and takes no ticket: " +
						"drop the ticket to look without waiting, or drop no_wait to wait on it")
				}
				result, err := callMethod(ctx, c, api.RelayWait, relay.WaitOptions{Ticket: ticket, WaitSeconds: timeout}, waitBudget(timeout))
				if err != nil {
					return "", err
				}
				return mcpOutcome(c.lang(), result), nil
			}
			var collected relay.Collected
			if err := c.collect(ctx, noWait, timeout, &collected); err != nil {
				return "", err
			}
			return collectedText(c.lang(), collected), nil
		},
	},
	{
		Name: "open_session",
		Description: "Open a new lich session and start it. Optionally creates a git worktree " +
			"first and roots the new session in it, which is how you give a task its own " +
			"checkout instead of sharing yours — and optionally hands it the task in the same " +
			"call, so fanning work out costs one call per worker instead of two. Returns the " +
			"names the new session is addressed by, whether it runs confined — nobody is here " +
			"to answer the sandbox's \"ask each time\" rung, so a session opened this way takes " +
			"the confined side of it — and, when a task came with it, that task's outcome: the " +
			"answer if it was quick, otherwise a ticket to carry on from, exactly as " +
			"send_to_session returns one.",
		Schema: schema(map[string]any{
			"project": property("string",
				"Project to open the session in: the name of one already open, or the "+
					"absolute path of a directory, which is opened as a project first — a "+
					"directory lich closed comes back with the sessions it was closed with. "+
					"Defaults to your own project, the only one you may name if you run in the sandbox."),
			"kind": property("string",
				"What the session runs: claude, codex, antigravity, opencode, omp, crush, "+
					"cursor, kiro, or shell. Defaults to the same agent you are."),
			"worktree": property("string",
				"Branch name for a git worktree to root the session in. A branch that already "+
					"exists is checked out as it stands; one that does not is created. Omit to "+
					"open the session in the project's own directory, beside yours."),
			"base": property("string",
				"Branch a new worktree starts from. Defaults to the project's current branch, "+
					"and is ignored when the worktree branch already exists."),
			"model": property("string",
				"Model the new session's provider runs, spelled exactly as that provider's own "+
					"--model flag takes it — the name or alias, never a lich name for it. Omit "+
					"to leave the provider on its default. Crush and shell sessions cannot be "+
					"given one."),
			"effort": property("string",
				"Reasoning effort the new session's provider runs at, spelled as that provider "+
					"takes it (low, medium, high, and whatever else it lists). Omit to leave the "+
					"provider on its default. opencode, Crush, Cursor and shell sessions cannot be "+
					"given one; on Cursor the effort is part of the model name."),
			"ultracode": property("boolean",
				"Turn Claude Code's ultracode on for the new session: standing multi-agent "+
					"workflow orchestration, at whatever effort it runs. It stays on across "+
					"the session's restarts. Claude sessions only; omit to leave it off."),
			"folder": property("string",
				"Sidebar folder to file the new session under from its first frame, which is how "+
					"a set of workers opened for one piece of work stays together on the user's "+
					"screen. Names are matched exactly: list_folders shows the ones there are, "+
					"and a name none of them has starts a new folder."),
			"fork": property("boolean", forkFlagUsage+
				". Only Claude Code, Codex and opencode can; a fork opens in its terminal."),
			"prompt": property("string",
				"Task to hand the new session as soon as its agent is up. Omit to open it idle "+
					"and send later. Capped at 8 KB, like send_to_session: name what to read, "+
					"do not paste it."),
			"private": property("boolean", privateToolUsage+" Applies to the task handed over with prompt."),
		}),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			prompt := args.text("prompt")
			// Refused before anything is opened, as `lich open --private` is.
			if args.flag("private") && prompt == "" {
				return "", fmt.Errorf("private applies to the task handed over with prompt: add a prompt, or drop private")
			}
			method := sendMethod(args.flag("private"))
			opened, err := callMethod(ctx, c, api.SpawnOpen, spawn.OpenOptions{
				From: c.sessionID(), Project: args.text("project"), Kind: args.text("kind"),
				Worktree: args.text("worktree"), Base: args.text("base"), Model: args.text("model"),
				Effort: args.text("effort"), Folder: args.text("folder"), Ultracode: args.flag("ultracode"),
				Fork: args.flag("fork"),
			}, openCall)
			if err != nil {
				return "", err
			}
			if prompt == "" {
				return openedText(c.lang(), opened), nil
			}
			return openedText(c.lang(), opened) + "\n" + c.handOver(ctx, opened, prompt, method), nil
		},
	},
	{
		Name: "close_session",
		Description: "Close a session opened in lich. Closing the last session in a git " +
			"worktree decides what happens to that checkout, so it needs the worktree " +
			"argument: keep it on disk (the session is parked, and opening a session on " +
			"that branch again resumes its conversation) or remove it. A checkout with " +
			"uncommitted work is only removed with force, because what that discards is in " +
			"no commit and on no remote. A checkout lich did not create is removed from the " +
			"window only, so \"remove\" on one is refused here. The session you are running in " +
			"closes only with self, which ends you mid-call: set it only when the user asked " +
			"you to close this session.",
		Schema: schema(map[string]any{
			"session": property("string",
				"The session to close, by the label on its card, the name it answers to or its lich id."),
			"project": property("string",
				"Project to narrow to, by name or by directory path, when the same label "+
					"exists in more than one. In the sandbox, your own only."),
			"worktree": property("string",
				"Required when this is the last session in a worktree: \"keep\" leaves the "+
					"checkout on disk, \"remove\" deletes it."),
			"force": property("boolean",
				"Remove a checkout that still has uncommitted work. Ask the user first."),
			"self": property("boolean",
				"Close the session you are running in. Only when the user asked for exactly that."),
		}, "session"),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			closed, err := callMethod(ctx, c, api.SpawnClose, spawn.CloseOptions{
				From: c.sessionID(), Target: args.text("session"), Project: args.text("project"),
				Worktree: args.text("worktree"), Force: args.flag("force"), Self: args.flag("self"),
			}, openCall)
			if err != nil {
				return "", err
			}
			return closedText(c.lang(), closed), nil
		},
	},
	{
		Name: "rename_session",
		Description: "Rename a lich session: the name on its card, which is also the name it is " +
			"addressed by. Omit the session to rename your own — the way a card comes to say " +
			"what the work in it is, rather than the number it was born with. A name another " +
			"session in that project already holds is refused, because two sessions under one " +
			"name is the one thing send_to_session cannot resolve. The name becomes the user's: " +
			"the provider's own auto-title never overwrites it again.",
		Schema: schema(map[string]any{
			"label": property("string", "The new name for the card."),
			"session": property("string",
				"Session to rename, by the label on its card, the name it answers to or its lich id. "+
					"Omit to rename the session you are running in."),
			"project": property("string",
				"Project to narrow to, by name or by directory path, when the same label "+
					"exists in more than one. In the sandbox, your own only."),
		}, "label"),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			renamed, err := callMethod(ctx, c, api.SpawnRename, spawn.RenameOptions{
				From: c.sessionID(), Target: args.text("session"), Project: args.text("project"),
				Label: args.text("label"),
			}, shortCall)
			if err != nil {
				return "", err
			}
			return renamedText(renamed), nil
		},
	},
	{
		Name: "list_worktrees",
		Description: "The git worktrees of a project: what each is called, whether it has " +
			"uncommitted work, and which sessions are open in it. Use it before opening a " +
			"session on a branch (one that is already checked out is opened, not created) " +
			"and before closing one (the last session in a checkout decides its fate).",
		Schema: schema(map[string]any{
			"project": property("string",
				"Project to list, by name or by directory path. Defaults to your own."),
		}),
		ReadOnly: true,
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			opts := spawn.WorktreesOptions{From: c.sessionID(), Project: args.text("project")}
			checkouts, err := callMethod(ctx, c, api.SpawnWorktrees, opts, shortCall)
			if err != nil {
				return "", err
			}
			out, err := json.Marshal(asList(checkouts))
			if err != nil {
				return "", fmt.Errorf("encode the worktrees: %w", err)
			}
			return string(out), nil
		},
	},
	{
		Name: relay.ToolReply,
		Description: "Answer a task another session gave you. Call this when a lich-notification " +
			"of kind task says answer=\"reply\"; whoever asked is blocked on its ticket until you do. " +
			"One that says answer=\"last-message\" is answered by your turn's final message instead. " +
			"It is the only route back — a peer message does not reach them, because they are " +
			"waiting on the ticket and reading nothing else.",
		Schema: schema(map[string]any{
			"ticket": property("string", "The ticket attribute of the task you were given. "+
				"Leave it out only if that message is no longer in your context — then the one "+
				"request open against this session is answered. With two open the call is "+
				"refused, naming each ticket and what it asked, because nothing in an answer "+
				"says which request it belongs to: retry with the ticket you mean."),
			"answer": property("string", "Your answer, in full — nothing else is sent back."),
		}, "answer"),
		Run: func(ctx context.Context, c *client, args mcpArgs) (string, error) {
			opts := relay.ReplyOptions{From: c.sessionID(), Ticket: args.text("ticket"), Answer: args.text("answer")}
			if _, err := callMethod(ctx, c, api.RelayReply, opts, shortCall); err != nil {
				return "", err
			}
			return "Answer sent.", nil
		},
	},
}, append(append(append(append(append(append(append(append(append(append(folderTools, controlTools...), closeProjectTools...), serviceTools...), browserTools...), handoffTools...), scheduleTools...), checkLogTools...), codeTools...), threadTools...), botTools...)...)

// adminTools look after the workspace: its folders, projects, services and
// handoffs. A subagent card does the task it was handed and reports back, so
// its list leaves them out: each tool's description rides every request the
// card makes. Calling one by name still works (callMCPTool reads mcpTools); the
// list is about tokens, not permission.
var adminTools = slices.Concat(folderTools, closeProjectTools, serviceTools, handoffTools)

// cardTools is mcpTools without adminTools, in the same order.
var cardTools = slices.DeleteFunc(slices.Clone(mcpTools), func(tool mcpTool) bool {
	return slices.ContainsFunc(adminTools, func(admin mcpTool) bool { return admin.Name == tool.Name })
})

// handOver gives a just-opened session its first task, wording the outcome the
// way send_to_session words it — the caller should not have to learn two
// spellings of one answer.
//
// A delivery that fails is reported beside the opened session rather than as a
// failed call. The session exists either way, and a failed call would read as if
// nothing had happened — leaving an agent that opens three workers convinced it
// has none.
func (c *client) handOver(ctx context.Context, opened spawn.Session, task string, method sendCall) string {
	result, err := c.deliver(ctx, opened, task, method)
	if err != nil {
		return handOverFailure(c.lang(), err, method)
	}
	return mcpOutcome(c.lang(), result)
}

// handOverFailure words a first task that did not reach a session that is open
// all the same, naming the call that sends it again.
func handOverFailure(lang prompt.Lang, err error, method sendCall) string {
	text := prompt.For(lang)
	send := relay.ToolSend
	if method == relaySendPrivate {
		send = text.SendToSessionPrivate
	}
	return fmt.Sprintf(text.HandOverFailed, err, send)
}

// mcpOutcome words a Send or Wait result for an agent: the answer alone when
// there is one, otherwise what to call next. A bare ticket would leave the
// agent guessing what it is for.
func mcpOutcome(lang prompt.Lang, result relay.Result) string {
	text := prompt.For(lang)
	switch result.Status {
	case relay.StatusAnswered:
		return result.Answer
	case relay.StatusUnanswered:
		return unansweredText(lang, result.Target)
	case relay.StatusUnread:
		return unreadText(lang, result.Target)
	case relay.StatusUndelivered:
		return undeliveredText(lang, result.Target)
	case relay.StatusStopped:
		return stoppedText(lang, result.Target)
	case relay.StatusExpired:
		return expiredText(lang, result.Target)
	}
	if result.Private {
		return fmt.Sprintf(text.StillWorkingPrivate, result.Target, result.Ticket)
	}
	return fmt.Sprintf(text.StillWorkingOpen, result.Target, result.Ticket)
}

// sendOutcome is mcpOutcome for a send, which also says when the target's
// context is large enough that a new session would cost less.
func sendOutcome(lang prompt.Lang, result relay.Result) string {
	out := mcpOutcome(lang, result)
	if result.TargetContext > 0 {
		out += "\n\n" + largeTargetText(prompt.For(lang).LargeTarget, result)
	}
	return out
}

// largeTargetText words a result's TargetContext with format, LargeTarget or
// LargeTargetCLI.
func largeTargetText(format string, result relay.Result) string {
	return fmt.Sprintf(format, result.Target, result.TargetContext/1000)
}

// collectedText words a drain: each result in the order it arrived, then who
// still owes one. Statuses reuse the same words a single wait answers with —
// the reader should not meet two spellings of one outcome.
func collectedText(lang prompt.Lang, collected relay.Collected) string {
	text := prompt.For(lang)
	if len(collected.Results) == 0 && len(collected.Open) == 0 {
		return text.CollectedNothing
	}
	var parts []string
	for _, result := range collected.Results {
		switch result.Status {
		case relay.StatusAnswered:
			parts = append(parts, fmt.Sprintf(text.CollectedAnswer, result.Target, result.Ticket, result.Answer))
		case relay.StatusUnread:
			parts = append(parts, unreadText(lang, result.Target))
		case relay.StatusUnanswered:
			parts = append(parts, unansweredText(lang, result.Target))
		case relay.StatusUndelivered:
			parts = append(parts, undeliveredText(lang, result.Target))
		case relay.StatusStopped:
			parts = append(parts, stoppedText(lang, result.Target))
		case relay.StatusExpired:
			parts = append(parts, expiredText(lang, result.Target))
		}
	}
	if len(collected.Open) > 0 {
		parts = append(parts, fmt.Sprintf(text.CollectedStillWorking, relay.QuotedList(collected.Open)))
	}
	return strings.Join(parts, "\n\n")
}

// unreadText is what both surfaces say about a task that reached the terminal
// and nothing read: the session never started working on it. What is usually
// there is a question only a person can answer, so this has to send the reader
// to that card rather than suggest waiting or trying the same thing again.
func unreadText(lang prompt.Lang, target string) string {
	return fmt.Sprintf(prompt.For(lang).OutcomeUnread, target)
}

// undeliveredText is what both surfaces say about a task that was held for a
// session that never reached a prompt. It is the one outcome where nothing was
// read and nothing was typed, so the reader has to hear that the task is gone
// rather than queued somewhere — and that the session itself is what needs
// looking at before it is sent again.
func undeliveredText(lang prompt.Lang, target string) string {
	return fmt.Sprintf(prompt.For(lang).OutcomeUndelivered, target)
}

// stoppedText is what both surfaces say about a subagent worker that was closed
// before it answered. Whoever closed it stopped the work on purpose, so there
// is no card to send the reader to.
func stoppedText(lang prompt.Lang, target string) string {
	return fmt.Sprintf(prompt.For(lang).OutcomeStopped, target)
}

// expiredText is what both surfaces say about an errand nobody answered within
// the hour a ticket lives: the ticket is gone, so a late answer has nowhere to
// land, and the reader decides without it.
func expiredText(lang prompt.Lang, target string) string {
	return fmt.Sprintf(prompt.For(lang).OutcomeExpired, target)
}

// unansweredText is what both surfaces say when the target worked through the
// request and ended its turn without replying here. It has to send the reader
// to the other session: whatever the agent there produced is on its screen and
// nowhere lich can reach, so an answer that reads as "nothing happened" would
// be the one wrong thing to say.
func unansweredText(lang prompt.Lang, target string) string {
	return fmt.Sprintf(prompt.For(lang).OutcomeUnanswered, target)
}
