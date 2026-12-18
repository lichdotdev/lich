package terminal

import (
	"bufio"
	"bytes"
	"encoding/json"
	"iter"
	"os"
)

// claudeRewound marks the line Claude Code writes when a conversation goes back
// to an earlier message (rewind_conversation, measured on 2.1.352):
// {"type":"last-prompt","leafUuid":...,"rewound":true,"cutUuid":...}, leafUuid
// null when the first message went. The transcript stays append-only: the line
// cutUuid names and every line that hangs from it stay in the file, out of the
// conversation, and what follows hangs from leafUuid.
var claudeRewound = []byte(`"rewound":true`)

// claudeLink is what a transcript line says of its place in the conversation.
type claudeLink struct {
	Type    string `json:"type"`
	UUID    string `json:"uuid"`
	Parent  string `json:"parentUuid"`
	Logical string `json:"logicalParentUuid"`
	Rewound bool   `json:"rewound"`
	Cut     string `json:"cutUuid"`
}

// claudeCut is the uuids rewinds took out of a conversation: the line each
// rewind marker cut and every line that hangs from it, by parentUuid, or by
// logicalParentUuid across a compaction. Only those: a step that branched off
// before the cut, as parallel tool calls do, stays. complete is false when a cut
// line is not among the lines, as a tail's can be, and its descendants beyond
// the tail's first lines cannot be told. nil when no marker is among them.
func claudeCut(lines iter.Seq[[]byte]) (cut map[string]bool, complete bool) {
	children := map[string][]string{}
	seen := map[string]bool{}
	var cuts []string
	for line := range lines {
		var l claudeLink
		if json.Unmarshal(line, &l) != nil {
			continue
		}
		if l.Type == "last-prompt" && l.Rewound && l.Cut != "" {
			cuts = append(cuts, l.Cut)
			continue
		}
		if l.UUID == "" {
			continue
		}
		seen[l.UUID] = true
		for _, parent := range []string{l.Parent, l.Logical} {
			if parent != "" {
				children[parent] = append(children[parent], l.UUID)
			}
		}
	}
	if len(cuts) == 0 {
		return nil, true
	}
	cut, complete = map[string]bool{}, true
	for len(cuts) > 0 {
		id := cuts[len(cuts)-1]
		cuts = cuts[:len(cuts)-1]
		if cut[id] {
			continue
		}
		cut[id] = true
		complete = complete && seen[id]
		cuts = append(cuts, children[id]...)
	}
	return cut, complete
}

// ClaudeCut is claudeCut over transcript path, for a reader that walks it line
// by line. nil when the transcript holds no rewind.
func ClaudeCut(path string) map[string]bool {
	if !fileHolds(path, claudeRewound) {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	cut, _ := claudeCut(scanLines(f))
	return cut
}

// claudeLiveLines drops from a run of transcript lines the ones a rewind took
// out. complete is false when it could not tell them all from these lines
// alone (claudeCut): a reader of a tail then reads the whole file. A run with
// no rewind marker comes back as it was.
func claudeLiveLines(lines []byte) (live []byte, complete bool) {
	if !bytes.Contains(lines, claudeRewound) {
		return lines, true
	}
	cut, complete := claudeCut(bytes.Lines(lines))
	for line := range bytes.Lines(lines) {
		var l claudeLink
		if json.Unmarshal(line, &l) == nil && cut[l.UUID] {
			continue
		}
		live = append(live, line...)
	}
	return live, complete
}

// claudeLiveTail is claudeLiveLines over a tail of transcript path, read whole
// when the tail cannot tell what a rewind in it took out.
func claudeLiveTail(path string, tail []byte) []byte {
	live, complete := claudeLiveLines(tail)
	if complete {
		return live
	}
	whole, err := os.ReadFile(path)
	if err != nil {
		return tail
	}
	live, _ = claudeLiveLines(whole)
	return live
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
