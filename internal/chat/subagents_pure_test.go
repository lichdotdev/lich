package chat

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// claudeSubagentLines is the system/task_* lines two native Explore
// subagents wrote on Claude Code 2.1.333's stream (measured), one in the
// foreground and one in the background.
//
//go:embed testdata/claude_subagents.jsonl
var claudeSubagentLines []byte

// subagentReplay feeds the first n lines of the measured run to a reader,
// every line when n is negative.
func subagentReplay(t *testing.T, n int) []api.ChatSubagent {
	t.Helper()
	var s claudeSubagents
	lines := bytes.Split(bytes.TrimSpace(claudeSubagentLines), []byte("\n"))
	if n < 0 {
		n = len(lines)
	}
	now := time.UnixMilli(1796152800000)
	for _, line := range lines[:n] {
		var head struct {
			Subtype string `json:"subtype"`
		}
		if err := json.Unmarshal(line, &head); err != nil {
			t.Fatalf("fixture line: %v", err)
		}
		s.task(head.Subtype, line, now)
	}
	return s.all()
}

func TestClaudeSubagentsStartRunningInTheForegroundAndBackground(t *testing.T) {
	got := subagentReplay(t, 2)
	want := []api.ChatSubagent{
		{ID: "a44d645f53e0e3c0e", Type: "Explore", Description: "Count files", State: api.SubagentRunning, Started: 1796152800000},
		{ID: "aeb578d4b9ff86a2b", Type: "Explore", Description: "Read a.txt", State: api.SubagentRunning, Started: 1796152800000},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("subagents = %+v, want %+v", got, want)
	}
}

func TestClaudeSubagentsEndAtTheirTaskUpdate(t *testing.T) {
	got := subagentReplay(t, -1)
	if len(got) != 2 {
		t.Fatalf("subagents = %+v", got)
	}
	for _, a := range got {
		if a.State != api.SubagentCompleted {
			t.Errorf("%s state = %q, want completed", a.ID, a.State)
		}
	}
	if got[1].Ended != 1796152816787 || got[0].Ended != 1796152819992 {
		t.Errorf("ends = %d, %d, want the patches' end_time", got[0].Ended, got[1].Ended)
	}
}

func TestClaudeSubagentsLeaveOtherTasksOut(t *testing.T) {
	var s claudeSubagents
	now := time.UnixMilli(1)
	for _, line := range []string{
		`{"type":"system","subtype":"task_started","task_id":"b1","task_type":"local_bash","description":"ls"}`,
		`{"type":"system","subtype":"task_started","task_id":"w1","task_type":"local_workflow","workflow_name":"review"}`,
		`{"type":"system","subtype":"task_updated","task_id":"unknown","patch":{"status":"completed"}}`,
	} {
		var head struct {
			Subtype string `json:"subtype"`
		}
		_ = json.Unmarshal([]byte(line), &head)
		if s.task(head.Subtype, []byte(line), now) {
			t.Errorf("%s moved a subagent", line)
		}
	}
	if got := s.all(); len(got) != 0 {
		t.Fatalf("subagents = %+v", got)
	}
}

func TestClaudeSubagentEndsOnceWithTheStateItsStatusNames(t *testing.T) {
	for status, want := range map[string]string{
		"completed": api.SubagentCompleted,
		"failed":    api.SubagentFailed,
		"killed":    api.SubagentStopped,
		"stopped":   api.SubagentStopped,
	} {
		var s claudeSubagents
		now := time.UnixMilli(5)
		s.task("task_started", []byte(`{"task_id":"a1","task_type":"local_agent","subagent_type":"addon-reviewer"}`), now)
		if s.task("task_progress", []byte(`{"task_id":"a1","description":"Reading"}`), now) {
			t.Errorf("%s: progress moved the subagent", status)
		}
		s.task("task_notification", []byte(`{"task_id":"a1","status":"`+status+`"}`), time.UnixMilli(9))
		if s.task("task_notification", []byte(`{"task_id":"a1","status":"completed"}`), time.UnixMilli(20)) {
			t.Errorf("%s: a second end moved the subagent", status)
		}
		got := s.all()[0]
		if got.State != want || got.Ended != 9 {
			t.Errorf("%s: got %+v, want state %q ended 9", status, got, want)
		}
	}
}
