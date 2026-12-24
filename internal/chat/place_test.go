package chat

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// editFile is a file of the lines l1 to l9 with body between l4 and l5.
func editFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.go")
	if err := os.WriteFile(path, []byte("l1\nl2\nl3\nl4\n"+body+"l5\nl6\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// An edit is numbered as the file is, with a line of it around, only where the
// file proves where the edit sits.
func TestAnEditIsNumberedOnlyWhereTheFileProvesIt(t *testing.T) {
	t.Parallel()
	const changed = "@@ -4,3 +4,3 @@\n l4\n-x = 1\n+x = 2\n l5\n"
	for _, c := range []struct {
		name, body, old, next string
		run                   editRun
		want                  string
	}{
		{"waiting", "x = 1\n", "x = 1", "x = 2", editWaiting, changed},
		{"ran", "x = 2\n", "x = 1", "x = 2", editRan, changed},
		{"a stretch inside a line", "x = 1\n", "= 1", "= 2", editWaiting, changed},
		{"not told, before", "x = 1\n", "x = 1", "x = 2", editUnknown, changed},
		{"not told, after", "x = 2\n", "x = 1", "x = 2", editUnknown, changed},
		{"not told, lines added", "x = 1\ny\n", "x = 1", "x = 1\ny", editUnknown, "@@ -5,2 +5,3 @@\n x = 1\n+y\n l5\n"},
		{"not told, lines removed", "x\n", "x\ny", "x", editUnknown, "@@ -5,3 +5,2 @@\n x\n-y\n l5\n"},
		{"the stretch twice", "x = 1\nx = 1\n", "x = 1", "x = 2", editWaiting, ""},
		{"ran, the result twice", "x = 2\nx = 2\n", "x = 1", "x = 2", editRan, ""},
		{"the file changed since", "x = 3\n", "x = 1", "x = 2", editRan, ""},
		{"ran, only removed", "x\n", "gone\n", "", editRan, ""},
		{"not told, either could be", "x = 1\nx = 2\n", "x = 1", "x = 2", editUnknown, ""},
	} {
		path := editFile(t, c.body)
		got, placed := editDiff("", path, c.old, c.next, c.run)
		if c.want == "" {
			if placed || got != unifiedDiff(path, c.old, c.next) {
				t.Errorf("%s: placed %v, diff = %q, want the snippet's own and unplaced", c.name, placed, got)
			}
			continue
		}
		if want := "--- a/" + path + "\n+++ b/" + path + "\n" + c.want; !placed || got != want {
			t.Errorf("%s: placed %v, diff = %q, want %q", c.name, placed, got, want)
		}
	}
}

func TestAnEditIsReadWhereTheSessionWorks(t *testing.T) {
	t.Parallel()
	path := editFile(t, "x = 1\n")
	if got, placed := editDiff(filepath.Dir(path), "a.go", "x = 1", "x = 2", editWaiting); !placed || !strings.Contains(got, "@@ -4,3 +4,3 @@") {
		t.Errorf("a relative path: placed %v, diff = %q", placed, got)
	}
	for name, p := range map[string]string{"no directory": "a.go", "no file": path + "x"} {
		if _, placed := editDiff("", p, "x = 1", "x = 2", editWaiting); placed {
			t.Errorf("%s: placed", name)
		}
	}
	big := filepath.Join(t.TempDir(), "big")
	if err := os.WriteFile(big, []byte("x = 1\n"+strings.Repeat("y", placeLimit)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, placed := editDiff("", big, "x = 1", "x = 2", editWaiting); placed {
		t.Error("a file past the limit: placed")
	}
}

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

// The five ACP agents share this: a diff block is placed by the file while the
// session works, never on a conversation read back.
func TestAnACPEditIsPlacedOnlyWhileItIsFresh(t *testing.T) {
	t.Parallel()
	path := editFile(t, "x = 1\n")
	blocks, _ := json.Marshal([]map[string]any{{"type": "diff", "path": path, "oldText": "x = 1", "newText": "x = 2"}})
	report := acpToolCall{ID: "1", ToolKind: "edit", Status: "pending", Body: blocks}
	if got := report.call(api.ChatToolCall{}, "", false); got.Unplaced || !strings.Contains(got.Diff, "@@ -4,3 +4,3 @@") {
		t.Errorf("asked: %+v, want numbered from the file", got)
	}
	if got := report.call(api.ChatToolCall{}, "", true); !got.Unplaced {
		t.Errorf("read back: %+v, want unplaced", got)
	}
	made, _ := json.Marshal([]map[string]any{{"type": "diff", "path": path, "oldText": nil, "newText": "new\n"}})
	if got := (acpToolCall{Body: made}).call(api.ChatToolCall{}, "", true); got.Unplaced {
		t.Errorf("a new file: %+v, want its own numbers", got)
	}
}

// An agent repeats a call's diff as the call moves on; once a removal ran, the
// file no longer says where it was, and the numbers it was given stay.
func TestAnACPEditKeepsThePlaceItWasGiven(t *testing.T) {
	t.Parallel()
	path := editFile(t, "x\ny\n")
	blocks, _ := json.Marshal([]map[string]any{{"type": "diff", "path": path, "oldText": "y\n", "newText": ""}})
	c := &chatSession{conv: newConversation(func(api.ChatItem) {})}
	d := &acpDriver{c: c}
	d.tool(acpToolCall{ID: "1", ToolKind: "edit", Status: "pending", Body: blocks})
	if err := os.WriteFile(path, []byte("l1\nx\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d.tool(acpToolCall{ID: "1", Status: "completed", Body: blocks})
	if it, ok := c.conv.get("tool-1"); !ok || it.Tool.Unplaced || !strings.Contains(it.Tool.Diff, "@@ -5,") {
		t.Errorf("call = %+v, want the place it was given", it.Tool)
	}
}
