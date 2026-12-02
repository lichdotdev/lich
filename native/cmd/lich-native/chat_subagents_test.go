package main

import (
	"testing"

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
