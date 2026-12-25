package chat

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/lichdotdev/lich/api"
)

// editRun is what is known of whether an edit has run when its file is read.
type editRun int

const (
	editUnknown editRun = iota
	editWaiting
	editRan
)

// placedContext is the lines of the file kept around a placed edit.
const placedContext = 1

// placeLimit is the largest file read to place an edit: the read holds the
// provider's stream.
const placeLimit = 4 << 20

// editDiff is old becoming next in the file at path, relative to cwd: numbered
// as the file is, with its lines around, where the file proves where that is;
// else old against next alone, and false. A new text is whole, so it always
// is placed.
func editDiff(cwd, path, old, next string, run editRun) (string, bool) {
	whole := old == ""
	if !whole && old != next {
		if text, ok := readEdited(cwd, path); ok {
			if was, became, line, ok := placeEdit(text, old, next, run); ok {
				var b strings.Builder
				b.WriteString("--- a/" + path + "\n+++ b/" + path + "\n")
				writeHunks(&b, lineOps(diffLines(was), diffLines(became)), line, line, placedContext)
				return b.String(), true
			}
		}
	}
	return unifiedDiff(path, old, next), whole || old == next
}

func readEdited(cwd, path string) (string, bool) {
	if !filepath.IsAbs(path) {
		if cwd == "" {
			return "", false
		}
		path = filepath.Join(cwd, path)
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > placeLimit {
		return "", false
	}
	data, err := os.ReadFile(path)
	return string(data), err == nil
}

// placeEdit finds the edit in text, which holds old while it waits and next
// once it ran, each as one place only: the whole lines around it before and
// after the edit, and the number of the first. Not told which of the two text
// is, only one reading may fit: an edit that adds lines leaves old in place,
// and one that removes them finds next there already.
func placeEdit(text, old, next string, run editRun) (was, became string, line int, ok bool) {
	i, j := onlyAt(text, old), onlyAt(text, next)
	before := run != editRan && i >= 0 &&
		(run == editWaiting || strings.Contains(old, next) || !strings.Contains(text, next))
	after := run != editWaiting && j >= 0 &&
		(run == editRan || strings.Contains(next, old) || !strings.Contains(text, old))
	if before == after {
		return "", "", 0, false
	}
	at, found, other := i, old, next
	if after {
		at, found, other = j, next, old
	}
	from := lineStart(text, at)
	if from > 0 {
		from = lineStart(text, from-1)
	}
	end := at + len(found)
	to := lineEnd(text, lineEnd(text, end))
	was = text[from:to]
	became = text[from:at] + other + text[end:to]
	if after {
		was, became = became, was
	}
	return was, became, strings.Count(text[:from], "\n") + 1, true
}

// onlyAt is where text holds s, -1 where it holds none or more than one.
func onlyAt(text, s string) int {
	i := strings.Index(text, s)
	if s == "" || i != strings.LastIndex(text, s) {
		return -1
	}
	return i
}

func lineStart(text string, i int) int { return strings.LastIndexByte(text[:i], '\n') + 1 }

// lineEnd is past the newline of the line i is on.
func lineEnd(text string, i int) int {
	if n := strings.IndexByte(text[i:], '\n'); n >= 0 {
		return i + n + 1
	}
	return len(text)
}

// claudePatch is what Claude Code says of an edit it made: where it landed in
// the file, as it was then.
type claudePatch struct {
	Path  string `json:"filePath"`
	Hunks []struct {
		OldStart int      `json:"oldStart"`
		NewStart int      `json:"newStart"`
		Lines    []string `json:"lines"`
	} `json:"structuredPatch"`
}

// patchDiff is result's own patch as the chat draws one, "" without one.
func patchDiff(result json.RawMessage) string {
	var p claudePatch
	if json.Unmarshal(result, &p) != nil || len(p.Hunks) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("--- a/" + p.Path + "\n+++ b/" + p.Path + "\n")
	for _, h := range p.Hunks {
		ops := make([]diffOp, 0, len(h.Lines))
		for _, l := range h.Lines {
			if l != "" && l[0] != '\\' {
				ops = append(ops, diffOp{l[0], l[1:]})
			}
		}
		writeHunks(&b, ops, h.OldStart, h.NewStart, placedContext)
	}
	return b.String()
}

// placeClaude numbers an Edit call by the file, claudeTool having numbered it
// from the stretch it names alone.
func placeClaude(tool *api.ChatToolCall, input json.RawMessage, cwd string, run editRun) {
	if tool.Name != claudeEditTool {
		return
	}
	var in claudeEdit
	_ = json.Unmarshal(input, &in)
	diff, placed := editDiff(cwd, in.Path, in.Old, in.Next, run)
	tool.Diff, tool.Unplaced = diff, !placed
}

const claudeEditTool = "Edit"

// claudeEdit is what an Edit call of Claude Code names.
type claudeEdit struct {
	Path string `json:"file_path"`
	Old  string `json:"old_string"`
	Next string `json:"new_string"`
}
