package project

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func search(t *testing.T, dir string, after SearchMatch) SearchResult {
	t.Helper()
	got, err := New(nil).Search(t.Context(), api.SearchOptions{Path: dir, Query: "hit", AfterPath: after.Path, AfterLine: after.Line})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	return got
}

// The first page counts the whole answer; the next goes on from the place of
// the last line sent.
func TestSearchPagesByPlaceAndCountsOnTheFirst(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "a.txt", strings.Repeat("hit\n", maxSearchMatches-1))
	write(t, dir, "b.txt", "hit\nno\nhit\nhit\n")
	write(t, dir, "c.txt", "hit\n")

	first := search(t, dir, SearchMatch{})
	if len(first.Matches) != maxSearchMatches || !first.Cut || first.Lines != maxSearchMatches+3 || first.Files != 3 {
		t.Fatalf("first page = %d matches, cut %v, %d lines, %d files", len(first.Matches), first.Cut, first.Lines, first.Files)
	}
	next := search(t, dir, first.Matches[len(first.Matches)-1])
	if keys := matchKeys(next.Matches); keys != "b.txt:3,b.txt:4,c.txt:1" {
		t.Errorf("next page = %q", keys)
	}
	if next.Cut || next.Lines != 0 || next.Files != 0 {
		t.Errorf("next page cut %v, %d lines, %d files; want the end, uncounted", next.Cut, next.Lines, next.Files)
	}
}

// Files written, deleted and added between two pages neither repeat a line nor
// skip one that was there all along.
func TestSearchGoesOnPastFilesThatChangedBetweenPages(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "a.txt", "hit\n")
	write(t, dir, "m.txt", strings.Repeat("hit\n", maxSearchMatches))
	write(t, dir, "z.txt", "hit\n")
	first := search(t, dir, SearchMatch{})
	last := first.Matches[len(first.Matches)-1]
	if last.Path != "m.txt" || last.Line != maxSearchMatches-1 {
		t.Fatalf("first page ends at %s:%d", last.Path, last.Line)
	}

	write(t, dir, "a.txt", "hit\nhit\n")
	write(t, dir, "b.txt", "hit\n")
	write(t, dir, "n.txt", "hit\n")
	if keys := matchKeys(search(t, dir, last).Matches); keys != "m.txt:500,n.txt:1,z.txt:1" {
		t.Errorf("after writes = %q", keys)
	}
	if err := os.Remove(filepath.Join(dir, "m.txt")); err != nil {
		t.Fatal(err)
	}
	if keys := matchKeys(search(t, dir, last).Matches); keys != "n.txt:1,z.txt:1" {
		t.Errorf("after the file of the place was deleted = %q", keys)
	}
}

// A page that ends on the last match says there is no more.
func TestSearchFullPageWithNothingAfterIsNotCut(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "a.txt", strings.Repeat("hit\n", maxSearchMatches))
	if got := search(t, dir, SearchMatch{}); got.Cut || got.Lines != maxSearchMatches {
		t.Errorf("cut %v, %d lines", got.Cut, got.Lines)
	}
}

func TestSearchStopsReadingOnceNobodyWaits(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "a.txt", "hit\n")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := New(nil).Search(ctx, api.SearchOptions{Path: dir, Query: "hit"}); !errors.Is(err, context.Canceled) {
		t.Errorf("Search(cancelled) = %v, want context.Canceled", err)
	}
}

// A line is sent from its start unless the match lies past what a match
// carries; the window does the rest of the cutting, knowing its width.
func TestExcerptKeepsTheStartUnlessTheMatchIsPastTheCap(t *testing.T) {
	t.Parallel()
	near := strings.Repeat("a", 150) + "NEEDLE" + strings.Repeat("b", 300)
	if got := excerpt(near, 150, 6); !strings.HasPrefix(got, "aaa") || !strings.Contains(got, "NEEDLE") {
		t.Errorf("a match inside the cap = %q, want the line from its start", got)
	}
	far := strings.Repeat("a", 1000) + "NEEDLE" + strings.Repeat("b", 300)
	got := excerpt(far, 1000, 6)
	if !strings.HasPrefix(got, "…") || !strings.Contains(got, "NEEDLE") || strings.Index(got, "NEEDLE") < excerptLeadBytes {
		t.Errorf("a match past the cap = %q, want it with its lead", got)
	}
}

// A query longer than what the cap leaves after a match still arrives whole: the
// window can only mark what it is sent.
func TestSearchCarriesAWholeMatchLongerThanTheTail(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	query := strings.Repeat("q", 100)
	write(t, dir, "a.txt", strings.Repeat("a", maxExcerptBytes-excerptTailBytes)+query+strings.Repeat("b", 300)+"\n")
	got, err := New(nil).Search(t.Context(), api.SearchOptions{Path: dir, Query: query})
	if err != nil || len(got.Matches) != 1 || !strings.Contains(got.Matches[0].Text, query) {
		t.Errorf("Search() = %+v, %v, want the whole match in its line", got.Matches, err)
	}
}
