package chat

import (
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/lichdotdev/lich/api"
)

// A Claude Code chat's native subagents, as measured on 2.1.333: an Agent call
// lich did not open as a session is a task of type local_agent, reported by
// system/task_started with its subagent_type and description, in the
// foreground and in the background alike, then task_updated with its
// patch.status and task_notification with its end. A SendMessage to an ended
// subagent starts it again under the same task_id (2.1.337, measured on a
// session's transcript), so a second task_started reopens its row.

const claudeAgentTask = "local_agent"

// claudeSubagents is the chat's native subagents in the order they started.
type claudeSubagents struct {
	mu   sync.Mutex
	list []api.ChatSubagent
}

type claudeSubagentLine struct {
	TaskID       string `json:"task_id"`
	TaskType     string `json:"task_type"`
	SubagentType string `json:"subagent_type"`
	Description  string `json:"description"`
	Status       string `json:"status"`
	Patch        struct {
		Status  string `json:"status"`
		EndTime int64  `json:"end_time"`
	} `json:"patch"`
}

// task reads a system/task_* line, and reports whether it moved a subagent.
func (s *claudeSubagents) task(subtype string, raw []byte, now time.Time) bool {
	var t claudeSubagentLine
	if json.Unmarshal(raw, &t) != nil || t.TaskID == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.list, func(a api.ChatSubagent) bool { return a.ID == t.TaskID })
	if subtype == "task_started" {
		if t.TaskType != claudeAgentTask {
			return false
		}
		started := api.ChatSubagent{ID: t.TaskID, Type: t.SubagentType, Description: t.Description, State: api.SubagentRunning, Started: now.UnixMilli()}
		if i < 0 {
			s.list = append(s.list, started)
		} else {
			s.list[i] = started
		}
		return true
	}
	if i < 0 {
		return false
	}
	a := &s.list[i]
	status := t.Status
	if subtype == "task_updated" {
		status = t.Patch.Status
	}
	state := claudeSubagentState(status)
	if state == "" || a.State != api.SubagentRunning {
		return false
	}
	a.State, a.Ended = state, t.Patch.EndTime
	if a.Ended == 0 {
		a.Ended = now.UnixMilli()
	}
	return true
}

// claudeSubagentState is the subagent's state a task status names, "" for
// one that is no end.
func claudeSubagentState(status string) string {
	switch status {
	case "completed":
		return api.SubagentCompleted
	case "failed":
		return api.SubagentFailed
	case "killed", "stopped":
		return api.SubagentStopped
	}
	return ""
}

func (s *claudeSubagents) all() []api.ChatSubagent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.list)
}

func (d *claudeDriver) subagentTask(subtype string, raw []byte) {
	if d.subagents.task(subtype, raw, time.Now()) {
		d.c.setSubagents(d.subagents.all())
	}
}
