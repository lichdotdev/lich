//go:build !windows

package chat

import (
	"embed"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// acpSubagentFiles is each ACP agent's reports of one native subagent call,
// measured (acp_subagents.go names the versions).
//
//go:embed testdata/acp_subagents
var acpSubagentFiles embed.FS

func acpSubagentLines(kind string) []byte {
	b, _ := acpSubagentFiles.ReadFile("testdata/acp_subagents/" + kind + ".jsonl")
	return b
}

func TestACPNativeSubagentsReachTheWindow(t *testing.T) {
	for _, tc := range []struct {
		kind  string
		want  api.ChatSubagent
		count int
	}{
		{providers.OpenCode, api.ChatSubagent{ID: "call_de0f6913503f45d691aa9e5f", Description: "Read a.txt content", Type: "general"}, 1},
		{providers.OMP, api.ChatSubagent{ID: "toolu_013cXdjq56aiEkwQyDST7rDt", Type: "task"}, 1},
		{providers.Kiro, api.ChatSubagent{ID: "tooluse_qw377NJ8kmTGEBMnAwRhiD", Description: "Read the file a.txt and report its full content"}, 1},
		{providers.Cursor, api.ChatSubagent{ID: "call-62ce611c-e012-4d91-900b-bd29f59b9c2d-1\nfc_aeea5d8f-bc4f-4560-af89-bb06a0fb279f_0"}, 1},
		{providers.Crush, api.ChatSubagent{ID: "call_1798297212982", Description: "child job"}, 1},
		{providers.Antigravity, api.ChatSubagent{}, 0},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			r := newChat(t, tc.kind)
			r.prompt("subagent-" + tc.kind)
			r.turnEnd(0)
			got, err := r.svc.Subagents(t.Context(), api.SessionIDOptions{ID: "s1"})
			if err != nil || len(got) != tc.count {
				t.Fatalf("Subagents = %+v, %v, want %d", got, err, tc.count)
			}
			if tc.count == 0 {
				return
			}
			a := got[0]
			if a.ID != tc.want.ID || a.Type != tc.want.Type || a.State != api.SubagentCompleted || a.Ended == 0 {
				t.Errorf("subagent = %+v, want %+v completed", a, tc.want)
			}
			if tc.want.Description != "" && a.Description != tc.want.Description {
				t.Errorf("description = %q, want %q", a.Description, tc.want.Description)
			}
		})
	}
}
