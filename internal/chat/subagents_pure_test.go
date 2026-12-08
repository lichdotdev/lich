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

// A subagent the model resumes (Claude Code's SendMessage to its agent id)
// starts again under its own task id: the row it already has runs again and
// ends with that run, and no second row is left running.
func TestResumedSubagentRunsAgainInItsOwnRow(t *testing.T) {
	for _, tc := range []struct {
		name   string
		ended  int64
		replay func(t *testing.T) []api.ChatSubagent
	}{
		{"claude", 9, func(t *testing.T) []api.ChatSubagent {
			var s claudeSubagents
			for i, line := range []struct{ subtype, raw string }{
				{"task_started", `{"task_id":"a1","task_type":"local_agent","subagent_type":"fork","description":"Bot UI"}`},
				{"task_updated", `{"task_id":"a1","patch":{"status":"completed","end_time":3}}`},
				{"task_started", `{"task_id":"a1","task_type":"local_agent","subagent_type":"fork","description":"Bot UI"}`},
				{"task_updated", `{"task_id":"a1","patch":{"status":"killed","end_time":9}}`},
			} {
				s.task(line.subtype, []byte(line.raw), time.UnixMilli(int64(i*3+1)))
			}
			return s.all()
		}},
		{"acp", 10, func(t *testing.T) []api.ChatSubagent {
			a := api.ChatSubagent{ID: "a1"}
			for i, status := range []string{"in_progress", "completed", "in_progress", "failed"} {
				movedSubagent(&a, status, acpSubagentInput{}, time.UnixMilli(int64(i*3+1)))
			}
			return []api.ChatSubagent{a}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.replay(t)
			if len(got) != 1 {
				t.Fatalf("subagents = %+v, want one row", got)
			}
			if got[0].State == api.SubagentRunning || got[0].Ended != tc.ended {
				t.Errorf("subagent = %+v, want ended by its second run", got[0])
			}
		})
	}
}
