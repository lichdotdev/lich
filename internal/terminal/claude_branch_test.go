package terminal

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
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

// The branch Claude Code resumes after a rewind: the marker names it until a
// new message hangs from it, a compaction is crossed by its logical parent,
// and a transcript with no rewind, or whose branch lich cannot follow to the
// start, counts every line.
func TestClaudeBranch(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		lines []string
		want  []string
	}{
		"no rewind": {lines: twoTurns},
		"rewound, nothing after": {
			lines: append(slices.Clone(twoTurns), rewoundTo("a1", "u2")),
			want:  []string{"a1", "u1"},
		},
		"rewound, then a new message": {
			lines: append(slices.Clone(twoTurns), rewoundTo("a1", "u2"), linkedUser("u3", "a1", "two again")),
			want:  []string{"a1", "u1", "u3"},
		},
		"across a compaction": {
			lines: []string{
				linkedUser("u1", "", "one"),
				linked("c1", "", `"type":"system","subtype":"compact_boundary","logicalParentUuid":"u1"`),
				linkedUser("u2", "c1", "two"),
				rewoundTo("c1", "u2"),
			},
			want: []string{"c1", "u1"},
		},
		"a parent the file does not hold": {
			lines: append([]string{linkedUser("u2", "gone", "two")}, rewoundTo("u2", "x")),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := ClaudeBranch(writeBranchTranscript(t, tc.lines...))
			if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, tc.want) {
				t.Errorf("branch = %v, want %v", keys, tc.want)
			}
		})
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
