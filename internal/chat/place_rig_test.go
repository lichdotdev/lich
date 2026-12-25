//go:build !windows

package chat

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// Claude Code says in its result where an edit landed, so a conversation read
// back is numbered by that and never by the file as it is now.
func TestClaudeNumbersAnEditByItsResult(t *testing.T) {
	r := newRig(t, providers.Claude)
	_ = r.db.SetProviderSession("s1", "conv-e")
	path := editFile(t, "x = 1\n")
	input, _ := json.Marshal(map[string]string{"file_path": path, "old_string": "x = 1", "new_string": "x = 2"})
	use := func(id string) string {
		return `{"type":"assistant","message":{"id":"` + id + `","content":[{"type":"tool_use","id":"` + id + `","name":"Edit","input":` + string(input) + `}]}}`
	}
	patch, _ := json.Marshal(map[string]any{"filePath": path, "structuredPatch": []any{map[string]any{
		"oldStart": 10, "oldLines": 7, "newStart": 10, "newLines": 7,
		"lines": []string{" a", " b", " c", "-x = 1", "+x = 2", " d", " e", " f"},
	}}})
	r.writeClaudeTranscript("conv-e",
		use("e1"),
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"e1","content":"ok"}]},"toolUseResult":`+string(patch)+`}`,
		use("e2"),
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"e2","content":"ok"}]}}`,
	)
	if err := r.setView(api.ViewChat); err != nil {
		t.Fatalf("SetView: %v", err)
	}
	byID := map[string]*api.ChatToolCall{}
	for _, it := range r.history() {
		byID[it.ID] = it.Tool
	}
	want := "--- a/" + path + "\n+++ b/" + path + "\n@@ -12,3 +12,3 @@\n c\n-x = 1\n+x = 2\n d\n"
	if got := byID["e1"]; got == nil || got.Unplaced || got.Diff != want {
		t.Errorf("e1 = %+v, want the result's numbers and a line around", got)
	}
	if got := byID["e2"]; got == nil || !got.Unplaced || !strings.Contains(got.Diff, "@@ -1,1 +1,1 @@") {
		t.Errorf("e2 = %+v, want unplaced: nothing says where it was", got)
	}
}
