package bots

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/events"
	"github.com/lichdotdev/lich/internal/store"
)

// The most a turn's diffs keep in the database, per file and in all. A file's
// is about 1,500 lines, more than anyone reads under a balloon, and a turn
// that rewrites a tree stays under half a megabyte. Every file keeps its path
// and counts past them.
const (
	fileDiffLimit = 64 << 10
	turnDiffLimit = 512 << 10
)

// ChangeDiff is one file's diffs of a worked line.
func (s *Service) ChangeDiff(_ context.Context, o api.ChannelDiffOptions) (api.ChannelDiff, error) {
	return s.store.ChannelDiff(o)
}

// addWorked writes the worked line m and its turn's changes, then tells the
// window. It wakes nobody, so it does not go through post.
func (s *Service) addWorked(c api.Channel, m api.ChannelMessage, changes []store.ChannelChange) {
	m.ChannelID, m.At = c.ID, s.now().Unix()
	id, err := s.store.AddWorked(m, changes)
	if err != nil {
		slog.Warn("bots: note a member's work", "err", err)
		return
	}
	m.ID = id
	for _, ch := range changes {
		m.Changes = append(m.Changes, ch.ChannelChange)
	}
	events.Send(s.window.Emit, api.ChannelMessageEvent, m)
	s.emitChannels()
}

// turnChanges are the files the edits of w's turn changed, one a file with all
// its diffs, in the order first changed. The bot's own home is left out: it
// writes its notes on most turns, and the Bot tab shows them.
func (s *Service) turnChanges(w wake) []store.ChannelChange {
	dir, calls := s.term.TurnEdits(w.seat)
	home := s.notesDir(w.member)
	at := map[string]int{}
	var out []store.ChannelChange
	for _, call := range calls {
		for _, p := range splitPatch(call.Diff) {
			path := p.path
			if path == "" {
				path = call.Title
			}
			abs := path
			if !filepath.IsAbs(abs) {
				abs = filepath.Join(dir, abs)
			}
			if within(home, abs) {
				continue
			}
			if rel, err := filepath.Rel(dir, abs); err == nil && filepath.IsLocal(rel) {
				path = filepath.ToSlash(rel)
			}
			i, seen := at[path]
			if !seen {
				i = len(out)
				at[path] = i
				out = append(out, store.ChannelChange{Path: path})
			}
			out[i].Added += p.added
			out[i].Removed += p.removed
			out[i].Unplaced = out[i].Unplaced || call.Unplaced
			out[i].Diffs = append(out[i].Diffs, p.diff)
		}
	}
	bound(out)
	return out
}

func within(dir, path string) bool {
	if dir == "" {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

// bound cuts the diffs of changes to fileDiffLimit each and turnDiffLimit in
// all.
func bound(changes []store.ChannelChange) {
	left := turnDiffLimit
	for i := range changes {
		c := &changes[i]
		room := min(fileDiffLimit, left)
		var kept []string
		for _, d := range c.Diffs {
			if len(d) > room {
				c.Cut = true
				if d = cutPatch(d, room); d != "" {
					kept = append(kept, d)
					left -= len(d)
				}
				break
			}
			kept = append(kept, d)
			room -= len(d)
			left -= len(d)
		}
		c.Diffs = kept
	}
}

var hunkHead = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// patch is one file's part of a call's diff.
type patch struct {
	path, diff     string
	added, removed int
}

// splitPatch is a call's diff a file at a time: one call may carry several (a
// Codex patch, an ACP edit), and a removed line that reads like a header is
// told apart by the hunk still counting it.
func splitPatch(diff string) []patch {
	lines := strings.SplitAfter(diff, "\n")
	var out []patch
	oldLeft, newLeft, inHunk := 0, 0, false
	start, end := 0, 0
	for i, line := range lines {
		if line == "" {
			continue
		}
		counted := oldLeft > 0 || newLeft > 0
		header := !counted && strings.HasPrefix(line, "--- ") && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "+++ ")
		if header || len(out) == 0 {
			p := patch{}
			if header {
				p.path = patchPath(line[4:], lines[i+1][4:])
			}
			out, inHunk, start = append(out, p), false, end
		}
		p := &out[len(out)-1]
		// sliced out of diff: appending line by line copies the file once a line
		end += len(line)
		p.diff = diff[start:end]
		if strings.HasPrefix(line, "@@") {
			inHunk = true
			if h := hunkHead.FindStringSubmatch(line); h != nil && !counted {
				oldLeft, newLeft = hunkCount(h[2]), hunkCount(h[4])
				continue
			}
		}
		if !inHunk {
			continue
		}
		switch line[0] {
		case '+':
			p.added++
			newLeft--
		case '-':
			p.removed++
			oldLeft--
		case ' ', '\n':
			oldLeft--
			newLeft--
		}
	}
	return out
}

// hunkCount is one side's count in a hunk header, 1 where it names none.
func hunkCount(n string) int {
	if n == "" {
		return 1
	}
	count, _ := strconv.Atoi(n)
	return count
}

// patchPath is the file a header's two sides name: the new one, the old one of
// a file deleted, without git's a/ and b/.
func patchPath(from, to string) string {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if to == "" || to == "/dev/null" {
		to = from
	}
	if to == "/dev/null" {
		return ""
	}
	if rest, ok := strings.CutPrefix(to, "b/"); ok {
		return rest
	}
	rest, _ := strings.CutPrefix(to, "a/")
	return rest
}

// cutPatch is one file's diff up to the last whole line under limit, its last
// hunk's header counting what is left of it, so it still reads as a diff; ""
// when no line of a hunk fits.
func cutPatch(diff string, limit int) string {
	end := strings.LastIndexByte(diff[:limit], '\n')
	if end < 0 {
		return ""
	}
	lines := strings.Split(diff[:end], "\n")
	at := len(lines) - 1
	for at >= 0 && !strings.HasPrefix(lines[at], "@@") {
		at--
	}
	if at == len(lines)-1 && at >= 0 {
		// A header with none of its lines says nothing.
		lines = lines[:at]
		for at--; at >= 0 && !strings.HasPrefix(lines[at], "@@"); at-- {
		}
	}
	if at < 0 {
		return ""
	}
	if h := hunkHead.FindStringSubmatch(lines[at]); h != nil {
		old, now := 0, 0
		for _, l := range lines[at+1:] {
			if !strings.HasPrefix(l, "+") {
				old++
			}
			if !strings.HasPrefix(l, "-") {
				now++
			}
		}
		lines[at] = fmt.Sprintf("@@ -%s,%d +%s,%d @@", h[1], old, h[3], now)
	}
	return strings.Join(lines, "\n") + "\n"
}
