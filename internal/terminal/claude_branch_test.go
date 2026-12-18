package terminal

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/internal/providers"
)

// linked is a transcript line with its place in the conversation.
func linked(uuid, parent, rest string) string {
	p := "null"
	if parent != "" {
		p = `"` + parent + `"`
	}
	return `{"uuid":"` + uuid + `","parentUuid":` + p + `,` + rest + `}`
}

func linkedUser(uuid, parent, text string) string {
	return linked(uuid, parent, `"type":"user","message":{"content":"`+text+`"}`)
}

func linkedAnswer(uuid, parent, text string, input int) string {
	return linked(uuid, parent, `"type":"assistant","message":{"model":"claude-haiku-4-5-20251001","content":[{"type":"text","text":"`+text+`"}],"usage":{"input_tokens":`+strconv.Itoa(input)+`,"output_tokens":1}}`)
}

func rewoundTo(leaf, cut string) string {
	return `{"type":"last-prompt","leafUuid":"` + leaf + `","rewound":true,"cutUuid":"` + cut + `"}`
}

// twoTurns is a conversation of two messages, each answered.
var twoTurns = []string{
	linkedUser("u1", "", "one"),
	linkedAnswer("a1", "u1", "first answer", 1000),
	linkedUser("u2", "a1", "two"),
	linkedAnswer("a2", "u2", "second answer", 5000),
}

func writeBranchTranscript(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func rewoundFirst(cut string) string {
	return `{"type":"last-prompt","leafUuid":null,"rewound":true,"cutUuid":"` + cut + `"}`
}

// parallelTools is a turn whose two tool calls branch off the answer that made
// them, as Claude Code files parallel calls: the second result hangs from the
// second call, the first from the first, and the conversation goes on from the
// second.
var parallelTools = []string{
	linkedUser("u1", "", "one"),
	linked("t1", "u1", `"type":"assistant","message":{"content":[{"type":"tool_use","id":"x"}]}`),
	linked("t2", "t1", `"type":"assistant","message":{"content":[{"type":"tool_use","id":"y"}]}`),
	linked("r1", "t1", `"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"x"}]}`),
	linked("r2", "t2", `"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"y"}]}`),
	linkedAnswer("a1", "r2", "first answer", 1000),
	linkedUser("u2", "a1", "two"),
	linkedAnswer("a2", "u2", "second answer", 5000),
}

// What a rewind took out is the line it cut and what hangs from it, and only
// that: a parallel tool call off the branch stays, a new message after the
// rewind stays, a cut of the first message takes everything (its marker names
// no leaf), and a transcript with no rewind has nothing cut.
func TestClaudeCut(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		lines []string
		want  []string
	}{
		"no rewind":              {lines: twoTurns},
		"rewound, nothing after": {lines: append(slices.Clone(twoTurns), rewoundTo("a1", "u2")), want: []string{"a2", "u2"}},
		"rewound, then a new message": {
			lines: append(slices.Clone(twoTurns), rewoundTo("a1", "u2"), linkedUser("u3", "a1", "two again")),
			want:  []string{"a2", "u2"},
		},
		"parallel tool calls before the cut": {
			lines: append(slices.Clone(parallelTools), rewoundTo("a1", "u2")),
			want:  []string{"a2", "u2"},
		},
		"the first message": {lines: append(slices.Clone(twoTurns), rewoundFirst("u1")), want: []string{"a1", "a2", "u1", "u2"}},
		"across a compaction": {
			lines: []string{
				linkedUser("u1", "", "one"),
				linkedUser("u2", "u1", "two"),
				linked("c1", "", `"type":"system","subtype":"compact_boundary","logicalParentUuid":"u2"`),
				linkedUser("u3", "c1", "three"),
				rewoundTo("u1", "u2"),
			},
			want: []string{"c1", "u2", "u3"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := ClaudeCut(writeBranchTranscript(t, tc.lines...))
			if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, tc.want) {
				t.Errorf("cut = %v, want %v", keys, tc.want)
			}
		})
	}
}

// The context readout reads a tail; a rewind whose cut line is behind it is
// read from the whole file rather than leaving the answers it took out, or
// dropping every line of the tail.
func TestContextUsageFollowsARewindBehindTheTail(t *testing.T) {
	t.Parallel()
	pad := `{"type":"progress","data":"` + strings.Repeat("x", 1024) + `"}`
	lines := slices.Clone(twoTurns)
	for range usageTailBytes/len(pad) + 1 {
		lines = append(lines, pad)
	}
	lines = append(lines, linkedAnswer("a3", "a2", "third answer", 9000), rewoundTo("a1", "u2"))
	got, ok := claudeContextUsage(writeBranchTranscript(t, lines...))
	if !ok || got.tokens != 1000 {
		t.Errorf("context = %+v, %v; want the first answer's 1000 tokens", got, ok)
	}
}

// The card's task list after a rewind is the last one left in the
// conversation: the list of a turn the rewind took out goes with it.
func TestTodoFollowsARewind(t *testing.T) {
	t.Parallel()
	todo := func(uuid, parent string, items ...string) string {
		line := todoLine(items...)
		return linked(uuid, parent, line[1:len(line)-1])
	}
	path := writeBranchTranscript(t,
		linkedUser("u1", "", "one"),
		todo("a1", "u1", todoItemJSON("pending")),
		linkedUser("u2", "a1", "two"),
		todo("a2", "u2", todoItemJSON("completed"), todoItemJSON("pending")),
	)
	src := usageSource{kind: providers.Claude, path: path, id: "x"}
	var cursors todoCursors
	if list, _ := cursors.read("s1", src); list != (todoList{done: 1, total: 2}) {
		t.Fatalf("list = %+v, want the second turn's", list)
	}
	appendTranscript(t, path, rewoundTo("a1", "u2"))
	if list, changed := cursors.read("s1", src); !changed || list != (todoList{done: 0, total: 1}) {
		t.Errorf("list after the rewind = %+v, changed %v; want the first turn's, changed", list, changed)
	}
}

// The closing words after a rewind are the last ones left on the branch, and
// a new answer replaces them as before.
func TestSaidFollowsARewind(t *testing.T) {
	t.Parallel()
	path := writeBranchTranscript(t, twoTurns...)
	var cursors saidCursors
	if got := cursors.walk("s1", path, claudeTurn); got != "second answer" {
		t.Fatalf("walk = %q, want the second answer", got)
	}
	appendTranscript(t, path, rewoundTo("a1", "u2"))
	if got := cursors.walk("s1", path, claudeTurn); got != "first answer" {
		t.Errorf("walk after the rewind = %q, want the first answer", got)
	}
	appendTranscript(t, path, linkedUser("u3", "a1", "two again"), linkedAnswer("a3", "u3", "new answer", 2000))
	if got := cursors.walk("s1", path, claudeTurn); got != "new answer" {
		t.Errorf("walk after the next turn = %q, want the new answer", got)
	}
}

// The context a rewound conversation fills is the answer it went back to.
func TestContextUsageFollowsARewind(t *testing.T) {
	t.Parallel()
	got, ok := claudeContextUsage(writeBranchTranscript(t, append(slices.Clone(twoTurns), rewoundTo("a1", "u2"))...))
	if !ok || got.tokens != 1000 {
		t.Errorf("context = %+v, %v; want the first answer's 1000 tokens", got, ok)
	}
}

func appendTranscript(t *testing.T, path string, lines ...string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		t.Fatal(err)
	}
}
