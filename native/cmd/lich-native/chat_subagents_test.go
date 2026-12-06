package main

import (
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

func TestSubagentsListRunningFirstNewestFirst(t *testing.T) {
	subagents := []backend.ChatSubagent{
		{ID: "a", State: api.SubagentCompleted},
		{ID: "b", State: api.SubagentRunning},
		{ID: "c", State: api.SubagentFailed},
		{ID: "d", State: api.SubagentRunning},
	}
	if n := runningSubagents(subagents); n != 2 {
		t.Errorf("running = %d, want 2", n)
	}
	var got []string
	for _, a := range subagentsOrdered(subagents) {
		got = append(got, a.ID)
	}
	if want := []string{"d", "b", "c", "a"}; len(got) != 4 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestSubagentRowNamesByTheCallsWordsElseTheType(t *testing.T) {
	name, desc := subagentNames(backend.ChatSubagent{Type: "addon-reviewer", Description: "Review the addon"})
	if name != "Review the addon" || desc != "addon-reviewer" {
		t.Errorf("with words: %q, %q", name, desc)
	}
	name, desc = subagentNames(backend.ChatSubagent{Type: "addon-reviewer"})
	if name != "addon-reviewer" || desc != "" {
		t.Errorf("without words: %q, %q", name, desc)
	}
}

// An agent's line says its state in words, as a shell's does (contract
// changed: a state glyph said it): running and failed with the time, the time
// alone once it completed, and waiting before a workflow agent starts.
func TestAnAgentsStateIsInWords(t *testing.T) {
	gtx := C{Now: time.UnixMilli(20_000)}
	for _, c := range []struct {
		state string
		want  string
	}{
		{api.SubagentRunning, "running · 10s"},
		{api.SubagentCompleted, "8s"},
		{api.SubagentFailed, "failed · 8s"},
		{api.SubagentStopped, "stopped · 8s"},
	} {
		a := backend.ChatSubagent{State: c.state, Started: 10_000}
		if c.state != api.SubagentRunning {
			a.Ended = 18_000
		}
		if got := subagentWords(gtx, a); got != c.want {
			t.Errorf("a %s subagent says %q, want %q", c.state, got, c.want)
		}
	}
	for _, c := range []struct {
		state string
		want  string
	}{
		{api.WorkflowRunning, "running · 10s"},
		{api.WorkflowCompleted, "8s"},
		{api.WorkflowFailed, "failed · 8s"},
		{api.WorkflowStopped, "stopped · 8s"},
		{api.WorkflowQueued, "waiting"},
	} {
		a := api.ChatWorkflowAgent{State: c.state, Started: 10_000}
		if c.state != api.WorkflowRunning {
			a.Ended = 18_000
		}
		if c.state == api.WorkflowQueued {
			a.Started, a.Ended = 0, 0
		}
		if got := workflowAgentWords(gtx, a); got != c.want {
			t.Errorf("a %s workflow agent says %q, want %q", c.state, got, c.want)
		}
	}
}

// A call that starts a subagent wears the mark of the provider whose chat it
// is, on every provider (contract changed: it wore the bot glyph); any other
// call keeps its tool's glyph.
func TestASubagentCallWearsTheProvidersMark(t *testing.T) {
	for kind := range providerIcons {
		for _, name := range []string{"Task", "Agent"} {
			if got := toolGlyph(kind, name); got != providerIcon(kind) {
				t.Errorf("a %s call in a %s chat wears %v", name, kind, got)
			}
		}
		if got := toolGlyph(kind, "Bash"); got != icToolRun {
			t.Errorf("a Bash call in a %s chat wears %v", kind, got)
		}
	}
}
