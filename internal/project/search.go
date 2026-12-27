package project

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lichdotdev/lich/api"
)

// maxSearchMatches is one page of a search's answer, which keeps what a search
// holds in memory and sends over the wire bounded however loose the query;
// SearchResult.Cut says there is more.
const maxSearchMatches = 500

// maxExcerptBytes caps the line text a match carries: a minified bundle is one
// line of megabytes. A line whose match leaves excerptTailBytes inside the cap
// is sent from its start, since only the window knows how much of it fits;
// past that, excerptLeadBytes of what precedes the match go with it.
const (
	maxExcerptBytes  = 240
	excerptTailBytes = 80
	excerptLeadBytes = 120
)

type SearchMatch = api.SearchMatch

type SearchResult = api.SearchResult

// errTooLarge marks a listed file readSearchable skipped for its size, the one
// skip SearchResult counts.
var errTooLarge = errors.New("file too large to search")

// Search finds the lines that contain opts.Query, case-insensitively and as a
// literal, across the files Tree lists for opts.Path. It reads Tree's listing rather
// than running git grep so that every hit is a file the tree beside it shows,
// in a repository and in a plain folder alike. A file the preview would refuse
// (binary, irregular, above maxReadFileSize) is skipped, so every hit opens.
// Matches come path by path, line by line, one page of maxSearchMatches: the
// first one also counts every matching line and file, and the next goes on from
// the place of the last line sent, so a file written meanwhile neither repeats
// nor skips the rest.
func (s *Service) Search(ctx context.Context, opts api.SearchOptions) (SearchResult, error) {
	if strings.TrimSpace(opts.Query) == "" {
		return SearchResult{}, errors.New("search query is empty")
	}
	// Lowercasing both sides instead of a (?i) regexp: measured over a 25MB
	// checkout, the regexp spent 660ms where this spends 60ms.
	needle := bytes.ToLower([]byte(opts.Query))
	listing, err := s.Tree(ctx, api.PathOptions{Path: opts.Path})
	if err != nil {
		return SearchResult{}, err
	}
	// A plain folder's walk orders by directory, and a place is found again by
	// comparing paths.
	files := listing.Files
	slices.Sort(files)
	first := opts.AfterPath == ""
	from, _ := slices.BinarySearch(files, opts.AfterPath)
	result := SearchResult{Matches: []SearchMatch{}}
	seen := 0
	for _, rel := range files[from:] {
		if err := ctx.Err(); err != nil {
			return SearchResult{}, err
		}
		after := 0
		if rel == opts.AfterPath {
			after = opts.AfterLine
		}
		found, err := searchFile(&result, opts.Path, rel, needle, after)
		if err != nil {
			return SearchResult{}, err
		}
		seen += found
		if first && found > 0 {
			result.Files++
		}
		// A later page has nothing to count: one line past it is enough.
		if !first && seen > len(result.Matches) {
			break
		}
	}
	result.Cut = seen > len(result.Matches)
	if first {
		result.Lines = seen
	}
	return result, nil
}

// searchFile adds rel's matching lines past line after to result, up to the
// page, and answers how many there are, the ones left off included. needle is
// the query already lowercased.
func searchFile(result *SearchResult, root, rel string, needle []byte, after int) (int, error) {
	data, err := readSearchable(root, rel)
	if errors.Is(err, errTooLarge) {
		result.TooLarge++
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	lower := bytes.ToLower(data)
	if !bytes.Contains(lower, needle) {
		return 0, nil
	}
	found := 0
	// Lowercasing keeps every newline, so both sides are walked line by line.
	for line, more := 1, true; more; line++ {
		var low, raw []byte
		low, lower, more = bytes.Cut(lower, []byte("\n"))
		raw, data, _ = bytes.Cut(data, []byte("\n"))
		if line <= after {
			continue
		}
		at := bytes.Index(trimLine(low), needle)
		if at < 0 {
			continue
		}
		found++
		if len(result.Matches) < maxSearchMatches {
			text := excerpt(string(trimLine(raw)), at, len(needle))
			result.Matches = append(result.Matches, SearchMatch{Path: rel, Line: line, Text: text})
		}
	}
	return found, nil
}

// trimLine drops a line's indentation and the CR of a CRLF one.
func trimLine(line []byte) []byte {
	return bytes.TrimLeft(bytes.TrimSuffix(line, []byte("\r")), " \t")
}

// readSearchable returns a listed file's bytes, or nil for a file the search
// passes over: one the preview refuses, and one that went away or locked up
// between the listing and the read, which an agent writing into the checkout
// makes routine. A file above maxReadFileSize is errTooLarge.
func readSearchable(root, rel string) ([]byte, error) {
	full := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Lstat(full)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", rel, err)
	}
	// Lstat, so a symlink is irregular and skipped: ReadFile refuses one that
	// leaves the checkout, and following none is the simplest way to agree.
	if !info.Mode().IsRegular() {
		return nil, nil
	}
	if info.Size() > maxReadFileSize {
		return nil, errTooLarge
	}
	data, err := os.ReadFile(full)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", rel, err)
	}
	if isBinary(data) {
		return nil, nil
	}
	return data, nil
}

// excerpt cuts a long line down to maxExcerptBytes around the match at byte
// offset at, on rune boundaries, marking each cut side. The match's length bytes
// are never cut, whatever the cap: the window marks only a whole one. at
// is an offset into the lowercased line, which a few runes lengthen, so it is
// clamped rather than trusted.
func excerpt(text string, at, length int) string {
	if len(text) <= maxExcerptBytes {
		return text
	}
	start := 0
	if at > maxExcerptBytes-excerptTailBytes {
		start = min(len(text)-1, at-excerptLeadBytes)
	}
	for start > 0 && !utf8.RuneStart(text[start]) {
		start--
	}
	end := min(len(text), max(start+maxExcerptBytes, at+length))
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end--
	}
	cut := text[start:end]
	if start > 0 {
		cut = "…" + cut
	}
	if end < len(text) {
		cut += "…"
	}
	return cut
}
