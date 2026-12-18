package terminal

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"iter"
	"os"
)

// claudeRewound marks the line Claude Code writes when a conversation goes back
// to an earlier message (rewind_conversation, measured on 2.1.352):
// {"type":"last-prompt","leafUuid":...,"rewound":true,"cutUuid":...}. The
// transcript stays append-only: the messages it took out stay in the file, and
// what follows hangs from leafUuid by parentUuid.
var claudeRewound = []byte(`"rewound":true`)

// claudeLink is what a transcript line says of its place in the conversation.
type claudeLink struct {
	Type      string `json:"type"`
	UUID      string `json:"uuid"`
	Parent    string `json:"parentUuid"`
	Logical   string `json:"logicalParentUuid"`
	Sidechain bool   `json:"isSidechain"`
	Rewound   bool   `json:"rewound"`
	Leaf      string `json:"leafUuid"`
}

// claudeChained is whether a line of this type is a step of the conversation,
// the newest of which is where Claude Code resumes.
func claudeChained(kind string) bool {
	switch kind {
	case roleUser, roleAssistant, "system", "attachment":
		return true
	}
	return false
}

// claudeBranch is the uuids of the branch Claude Code resumes: from the newest
// step back by parentUuid, across a compaction by logicalParentUuid, where the
// newest step is the one a later rewind marker names. rooted is false when the
// walk stopped at a parent the lines do not hold, which a tail always does.
// nil when no rewind marker is among the lines: every line is then on the
// branch, and nothing is parsed.
func claudeBranch(lines iter.Seq[[]byte]) (live map[string]bool, rooted bool) {
	var rewound bool
	links := map[string]claudeLink{}
	var leaf string
	for line := range lines {
		var l claudeLink
		if json.Unmarshal(line, &l) != nil {
			continue
		}
		switch {
		case l.Type == "last-prompt" && l.Rewound && l.Leaf != "":
			leaf, rewound = l.Leaf, true
		case l.UUID != "" && !l.Sidechain && claudeChained(l.Type):
			links[l.UUID] = l
			leaf = l.UUID
		}
	}
	if !rewound {
		return nil, false
	}
	live = map[string]bool{}
	for id := leaf; id != "" && !live[id]; {
		l, ok := links[id]
		if !ok {
			return live, false
		}
		live[id] = true
		id = cmp.Or(l.Parent, l.Logical)
	}
	return live, true
}

// ClaudeBranch is claudeBranch over transcript path, for a reader that walks
// it line by line. nil, every line counting, when the transcript holds no
// rewind or its branch does not reach the conversation's start: a chain lich
// cannot follow is shown whole rather than cut short.
func ClaudeBranch(path string) map[string]bool {
	if !fileHolds(path, claudeRewound) {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	live, rooted := claudeBranch(scanLines(f))
	if !rooted {
		return nil
	}
	return live
}

// claudeLiveLines drops from a run of transcript lines the messages a rewind
// took out, keeping every line that names no uuid. A run with no rewind marker
// comes back as it was.
func claudeLiveLines(lines []byte) []byte {
	if !bytes.Contains(lines, claudeRewound) {
		return lines
	}
	live, _ := claudeBranch(bytes.Lines(lines))
	var out []byte
	for line := range bytes.Lines(lines) {
		var l claudeLink
		if json.Unmarshal(line, &l) == nil && l.UUID != "" && !live[l.UUID] {
			continue
		}
		out = append(out, line...)
	}
	return out
}

// fileHolds reports whether the file at path contains needle, reading it line
// by line.
func fileHolds(path string, needle []byte) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	for line := range scanLines(f) {
		if bytes.Contains(line, needle) {
			return true
		}
	}
	return false
}

// scanLines yields the lines of r, however long one is.
func scanLines(r *os.File) iter.Seq[[]byte] {
	return func(yield func([]byte) bool) {
		br := bufio.NewReader(r)
		for {
			line, err := br.ReadBytes('\n')
			if len(line) > 0 && !yield(line) {
				return
			}
			if err != nil {
				return
			}
		}
	}
}
