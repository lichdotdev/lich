package chat

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lichdotdev/lich/api"
)

const (
	// outputLimit bounds what a tool item keeps of its result, Output and
	// OutputEnd together: the item is a short reading of it, and a file the
	// agent read in full would otherwise ride every update.
	outputLimit = 4000
	// outputHead is the start's share of a longer output; the rest is the
	// end's, where a command says how it went.
	outputHead = 1000
)

// acpToolCall is a tool call as ACP reports it, and as each server bends it:
// Antigravity adds the tool's own name, Kiro its own under _meta.
type acpToolCall struct {
	ID       string          `json:"toolCallId"`
	Title    string          `json:"title"`
	ToolKind string          `json:"kind"`
	Status   string          `json:"status"`
	Name     string          `json:"name"`
	Body     json.RawMessage `json:"content"`
	RawInput json.RawMessage `json:"rawInput"`
	Meta     struct {
		Kiro struct {
			Tool string `json:"toolName"`
		} `json:"kiro"`
	} `json:"_meta"`
}

// acpStates maps ACP's tool statuses onto the chat's.
var acpStates = map[string]string{
	"pending":     api.ToolPending,
	"in_progress": api.ToolRunning,
	"completed":   api.ToolDone,
	"failed":      api.ToolFailed,
}

// acpRuns is what a call's state says of whether its edit ran.
var acpRuns = map[string]editRun{
	api.ToolPending: editWaiting,
	api.ToolDone:    editRan,
	api.ToolFailed:  editWaiting,
}

// call is prev with what this report adds: an update repeats only the fields
// that changed. A diff is placed by its file, relative to cwd, except on a
// conversation read back, whose files have moved on.
func (t acpToolCall) call(prev api.ChatToolCall, cwd string, replayed bool) api.ChatToolCall {
	next := prev
	for _, name := range []string{t.Meta.Kiro.Tool, t.Name, t.ToolKind} {
		if name != "" {
			next.Name = name
			break
		}
	}
	if t.Title != "" {
		next.Title = t.Title
	}
	if state, ok := acpStates[t.Status]; ok {
		next.State = state
	}
	if next.State == "" {
		next.State = api.ToolPending
	}
	var blocks []struct {
		Type    string     `json:"type"`
		Content acpContent `json:"content"`
		Path    string     `json:"path"`
		Old     *string    `json:"oldText"`
		New     string     `json:"newText"`
	}
	_ = json.Unmarshal(t.Body, &blocks)
	var texts, diffs []string
	unplaced := false
	for _, b := range blocks {
		switch b.Type {
		case "content":
			if b.Content.Type == "text" {
				texts = append(texts, b.Content.Text)
			}
		case "diff":
			old := ""
			if b.Old != nil {
				old = *b.Old
			}
			diff, placed := unifiedDiff(b.Path, old, b.New), old == ""
			if !replayed {
				diff, placed = editDiff(cwd, b.Path, old, b.New, acpRuns[next.State])
			}
			diffs, unplaced = append(diffs, diff), unplaced || !placed
		}
	}
	if len(texts) > 0 {
		setOutput(&next, strings.Join(texts, "\n"))
	}
	if len(diffs) > 0 {
		next.Diff, next.Unplaced = strings.Join(diffs, ""), unplaced
	}
	return next
}

// setOutput is what tool keeps of its result: the text without terminal
// codes, and of one past outputLimit its start and its end.
func setOutput(tool *api.ChatToolCall, text string) {
	tool.Output, tool.OutputEnd = keptEnds(outputText(text))
}

// outputText is text as a terminal left it: escapes and control characters
// gone, and of a line redrawn with "\r" the last drawing.
func outputText(text string) string {
	lines := strings.Split(strings.ReplaceAll(plainText(text), "\r\n", "\n"), "\n")
	for i, line := range lines {
		line = strings.TrimRight(line, "\r")
		lines[i] = strings.Map(printable, line[strings.LastIndexByte(line, '\r')+1:])
	}
	return strings.Join(lines, "\n")
}

// printable drops a control character; strings.Map reads -1 as drop.
func printable(r rune) rune {
	if r != '\t' && unicode.IsControl(r) {
		return -1
	}
	return r
}

// keptEnds is text whole, or its start and its end, each cut at a line's end
// where one is in the half of it next to the cut.
func keptEnds(text string) (head, tail string) {
	if len(text) <= outputLimit {
		return text, ""
	}
	head = shortenTo(text, outputHead)
	head = strings.TrimSuffix(head, "…")
	if i := strings.LastIndexByte(head, '\n'); i >= len(head)/2 {
		head = head[:i]
	}
	from := len(text) - (outputLimit - outputHead)
	for from < len(text) && !utf8.RuneStart(text[from]) {
		from++
	}
	tail = text[from:]
	if i := strings.IndexByte(tail, '\n'); i >= 0 && i < len(tail)/2 {
		tail = tail[i+1:]
	}
	return head, tail
}

// shortenTo cuts text to limit bytes, on a rune boundary.
func shortenTo(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "…"
}

func diffLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// hunkRange is a hunk's start,count in unified diff's spelling: an empty side
// starts at 0.
func hunkRange(n int) string {
	if n == 0 {
		return "0,0"
	}
	return fmt.Sprintf("1,%d", n)
}

// stamp reads a transcript line's timestamp as unix milliseconds, 0 for none.
func stamp(ts string) int64 {
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return 0
	}
	return t.UnixMilli()
}
