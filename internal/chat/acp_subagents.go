package chat

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// An ACP agent's native subagent is its subagent tool's call, measured on
// opencode 1.19.4, oh-my-pi 19.1.1, Kiro 2.21.0, Cursor 2026.11.19 and Crush 1.2.1: the
// subagent runs while the call does. Each names the tool in its own field
// (opencode the first report's title, oh-my-pi name, Kiro _meta.kiro.toolName,
// Cursor rawInput._toolName, Crush a first title of its own words), and opencode sends the call's input only on a
// later report. oh-my-pi's call completes once the subagent is spawned, runs
// again and completes once more when it ends. Antigravity's call completes as
// soon as it spawns, with nothing to say when its subagent ends, so it is left
// out (docs/ceilings.md).
var acpSubagentTools = map[string]string{
	providers.OpenCode: "task",
	providers.OMP:      "task",
	providers.Kiro:     "subagent",
	providers.Cursor:   "task",
	providers.Crush:    "Run subagent",
}

// acpSubagentInput is the fields of a subagent call's input each agent fills:
// opencode description and subagent_type, oh-my-pi tasks[].agent, Kiro task,
// Cursor _toolName and description, Crush prompt alone.
type acpSubagentInput struct {
	ToolName     string `json:"_toolName"`
	Description  string `json:"description"`
	SubagentType string `json:"subagent_type"`
	Task         string `json:"task"`
	Prompt       string `json:"prompt"`
	Tasks        []struct {
		Agent string `json:"agent"`
	} `json:"tasks"`
}

// subagentCall reads a tool call report into the chat's native subagents.
func (d *acpDriver) subagentCall(t acpToolCall) {
	var in acpSubagentInput
	if len(t.RawInput) > 0 && json.Unmarshal(t.RawInput, &in) != nil {
		in = acpSubagentInput{}
	}
	d.mu.Lock()
	i := slices.IndexFunc(d.subagents, func(a api.ChatSubagent) bool { return a.ID == t.ID })
	if i < 0 {
		if d.c.conv.replaying() || !isSubagentTool(acpSubagentTools[d.c.kind], t, in) {
			d.mu.Unlock()
			return
		}
		d.subagents = append(d.subagents, api.ChatSubagent{ID: t.ID, State: api.SubagentRunning, Started: time.Now().UnixMilli()})
		i = len(d.subagents) - 1
	}
	movedSubagent(&d.subagents[i], t.Status, in, time.Now())
	list := slices.Clone(d.subagents)
	d.mu.Unlock()
	d.c.setSubagents(list)
}

// isSubagentTool is whether a call's first report names tool, in whichever
// field the agent puts it.
func isSubagentTool(tool string, t acpToolCall, in acpSubagentInput) bool {
	if tool == "" {
		return false
	}
	for _, name := range []string{t.Meta.Kiro.Tool, t.Name, in.ToolName, t.Title} {
		if strings.EqualFold(name, tool) {
			return true
		}
	}
	return false
}

// movedSubagent applies a report to a: the words and type its input gives,
// and its state, a running report opening it again.
func movedSubagent(a *api.ChatSubagent, status string, in acpSubagentInput, now time.Time) {
	line, _, _ := strings.Cut(strings.TrimSpace(in.Prompt), "\n")
	if desc := cmp.Or(in.Description, in.Task, line); desc != "" {
		a.Description = desc
	}
	typ := in.SubagentType
	if typ == "" && len(in.Tasks) > 0 {
		typ = in.Tasks[0].Agent
	}
	if typ != "" {
		a.Type = typ
	}
	switch status {
	case "pending", "in_progress":
		a.State, a.Ended = api.SubagentRunning, 0
	case "completed":
		a.State, a.Ended = api.SubagentCompleted, now.UnixMilli()
	case "failed":
		a.State, a.Ended = api.SubagentFailed, now.UnixMilli()
	}
}
