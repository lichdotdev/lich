package main

// The Code tab's search: what the field's words match, by name and by text,
// how a matching line is marked and cut, and the pause the text waits for.

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lichdotdev/lich/native/i18n"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// searchSettle is how long typing has to pause before the checkout is read:
// one search reads every file the tree lists, and a word typed at speed is
// not five searches.
const searchSettle = 250 * time.Millisecond

type (
	searchMatch  = backend.SearchMatch
	searchResult = backend.SearchResult
)

// rankNames is the listing's paths matching query: names that start with what
// was typed, then names that hold it, then folders that hold it, each by name.
func rankNames(paths []string, query string) []string {
	type named struct {
		rank       int
		name, path string
	}
	typed := strings.ToLower(query)
	var found []named
	for _, p := range filterPaths(paths, query) {
		_, base := splitPath(p)
		n := named{rank: 2, name: strings.ToLower(base), path: p}
		switch {
		case strings.HasPrefix(n.name, typed):
			n.rank = 0
		case matchesQuery(base, query):
			n.rank = 1
		}
		found = append(found, n)
	}
	slices.SortFunc(found, func(a, b named) int {
		return cmp.Or(a.rank-b.rank, strings.Compare(a.name, b.name), strings.Compare(a.path, b.path))
	})
	out := make([]string, len(found))
	for i, n := range found {
		out[i] = n.path
	}
	return out
}

// foldedIndex is where needle first stands in text from byte from, both
// lowercased rune by rune as the backend matches, so a rune whose lowercase
// has another length shifts nothing. start and end are offsets into text, and
// start is -1 when there is none.
func foldedIndex(text, needle string, from int) (start, end int) {
	for start = from; start < len(text) && needle != ""; {
		at, rest := start, needle
		for at < len(text) && rest != "" {
			r, n := utf8.DecodeRuneInString(text[at:])
			want, m := utf8.DecodeRuneInString(rest)
			if unicode.ToLower(r) != unicode.ToLower(want) {
				break
			}
			at, rest = at+n, rest[m:]
		}
		if rest == "" {
			return start, at
		}
		_, n := utf8.DecodeRuneInString(text[start:])
		start += n
	}
	return -1, -1
}

// highlightSegments splits text into the runs matching query and the runs
// between, case-insensitively and as a literal.
func highlightSegments(text, query string) []ui.MarkedSegment {
	var out []ui.MarkedSegment
	from := 0
	for {
		start, end := foldedIndex(text, query, from)
		if start < 0 {
			break
		}
		if start > from {
			out = append(out, ui.MarkedSegment{Text: text[from:start]})
		}
		out = append(out, ui.MarkedSegment{Text: text[start:end], Marked: true})
		from = end
	}
	if from < len(text) || out == nil {
		out = append(out, ui.MarkedSegment{Text: text[from:]})
	}
	return out
}

// cutTail is the most cells a front cut leaves after the match, so it does not
// stand flush against the edge.
const cutTail = 12

// frontCut is a line as a column of cols cells shows it: from its start, unless
// the match would fall off the end, where the front is cut at a word before
// the match, or mid-word when there is none. A line that goes on past the
// column gives its last cell to the mark of that cut.
func frontCut(line, query string, cols int) string {
	start, end := foldedIndex(line, query, 0)
	if start < 0 || cells(line) <= cols || cells(line[:end]) < cols {
		return line
	}
	// One cell goes to the mark of the cut.
	room := cols - 1 - min(cols/4, cutTail)
	from := end
	for from > 0 {
		r, n := utf8.DecodeLastRuneInString(line[:from])
		if room -= cellsOf(r); room < 0 {
			break
		}
		from -= n
	}
	from = min(from, start)
	for at := from; at < start; at++ {
		if at > 0 && line[at-1] == ' ' && line[at] != ' ' {
			from = at
			break
		}
	}
	return "…" + strings.TrimPrefix(line[from:], "…")
}

// tailCut ends a line past cols cells at a mark of its own. Left to the
// shaper, a cut after a space pushes its ellipsis past the edge.
func tailCut(line string, cols int) string {
	if cells(line) <= cols {
		return line
	}
	room := cols - 1
	for i, r := range line {
		if room -= cellsOf(r); room < 0 {
			return strings.TrimRight(line[:i], " ") + "…"
		}
	}
	return line
}

// lineRuns is a line as a column of cols cells shows it, the matches marked.
// The cut at the end runs through them, so a match it crosses, one wider than
// the column, stays marked as far as it shows.
func lineRuns(line, query string, cols int) []ui.MarkedSegment {
	whole := frontCut(line, query, cols)
	runs := highlightSegments(whole, query)
	shown := tailCut(whole, cols)
	if shown == whole {
		return runs
	}
	left := len(shown) - len("…")
	var out []ui.MarkedSegment
	for _, r := range runs {
		if left <= 0 {
			break
		}
		r.Text = r.Text[:min(len(r.Text), left)]
		left -= len(r.Text)
		out = append(out, r)
	}
	return append(out, ui.MarkedSegment{Text: "…"})
}

// joinRuns is the text the runs draw.
func joinRuns(runs []ui.MarkedSegment) string {
	var b strings.Builder
	for _, r := range runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

// cells is how many columns of a mono face s takes.
func cells(s string) (n int) {
	for _, r := range s {
		n += cellsOf(r)
	}
	return n
}

// cellsOf is 2 for the East Asian wide blocks and the emoji, 1 otherwise.
func cellsOf(r rune) int {
	switch {
	case r >= 0x1100 && r <= 0x115F, r >= 0x2E80 && r <= 0xA4CF, r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF, r >= 0xFE30 && r <= 0xFE4F, r >= 0xFF00 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6, r >= 0x1F300 && r <= 0x1FAFF, r >= 0x20000 && r <= 0x3FFFD:
		return 2
	}
	return 1
}

// searchFootnote is what the answer did not read: the lines past the one
// answer of a server that sends no more, and the files skipped for size.
func searchFootnote(r searchResult) string {
	var parts []string
	if r.Cut {
		parts = append(parts, i18n.T("git.fileSearch.cutNote", i18n.Args{"count": len(r.Matches)}))
	}
	if r.TooLarge > 0 {
		parts = append(parts, i18n.T("git.fileSearch.tooLarge", i18n.Args{"count": r.TooLarge}))
	}
	return strings.Join(parts, " ")
}

// settler is SearchResults' useSettled: the query once it has held still for
// searchSettle; clearing the box settles at once.
type settler struct {
	typed   string
	since   time.Time
	settled string
}

// at feeds the query typed now and answers the settled one, plus when to look
// again while a pause is still running (zero for never).
func (s *settler) at(query string, now time.Time) (string, time.Time) {
	if query != s.typed {
		s.typed, s.since = query, now
	}
	if query == "" || !now.Before(s.since.Add(searchSettle)) {
		s.settled = query
		return s.settled, time.Time{}
	}
	return s.settled, s.since.Add(searchSettle)
}

// splitPath splits p into the directory and the base name.
func splitPath(p string) (dir, base string) {
	slash := strings.LastIndexByte(p, '/')
	if slash < 0 {
		return "", p
	}
	return p[:slash], p[slash+1:]
}
