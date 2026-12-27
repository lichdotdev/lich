package main

import (
	"context"
	"encoding/json"
	"image"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// searchBackend pages a fixed list of matches, size to a page, over a
// checkout holding files. old answers as a server from before pages: one cut
// answer with no count.
type searchBackend struct {
	mu      sync.Mutex
	files   []string
	matches []searchMatch
	size    int
	old     bool
	// broken refuses every page past the first, saying it.
	broken string
	asked  []api.SearchOptions
}

func (b *searchBackend) answer(o api.SearchOptions) searchResult {
	from := 0
	if o.AfterPath != "" {
		from = slices.IndexFunc(b.matches, func(m searchMatch) bool { return m.Path == o.AfterPath && m.Line == o.AfterLine }) + 1
	}
	end := min(from+b.size, len(b.matches))
	out := searchResult{Matches: b.matches[from:end], Cut: end < len(b.matches)}
	if o.AfterPath == "" && !b.old {
		out.Lines = len(b.matches)
	}
	return out
}

func (b *searchBackend) pages() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.asked)
}

func fileLines(path string, n int) []searchMatch {
	out := make([]searchMatch, n)
	for i := range out {
		out[i] = searchMatch{Path: path, Line: i + 1, Text: "needle " + path + " " + strconv.Itoa(i+1)}
	}
	return out
}

func searchFrames(t *testing.T, b *searchBackend) (*codeTab, *frameRig, *codeTarget) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		defer b.mu.Unlock()
		var answer any
		switch strings.TrimPrefix(r.URL.Path, "/rpc/") {
		case "project.Tree":
			answer = fileListing{Files: b.files}
		case "project.Search":
			var args []api.SearchOptions
			_ = json.NewDecoder(r.Body).Decode(&args)
			b.asked = append(b.asked, args[0])
			if b.broken != "" && args[0].AfterPath != "" {
				w.WriteHeader(http.StatusInternalServerError)
				answer = map[string]string{"error": b.broken}
				break
			}
			answer = b.answer(args[0])
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(srv.Close)
	r := newFrameRig(image.Pt(400, 400), nil)
	opened := new(codeTarget)
	c := newCodeTab(clientOf(srv), r.invalidate, new(commentStore), func(ui.Toast) {}, func(checkout, rel string, line int) {
		*opened = codeTarget{session: checkout, rel: rel, line: line}
	})
	root := new(ui.Root)
	c.root = root
	r.draw = func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			c.layout(gtx, th, dockInput{checkout: "/repo", isGit: true})
			return D{Size: gtx.Constraints.Max}
		})
	}
	// The first frame follows the checkout, which starts its search over.
	r.frame()
	return c, r, opened
}

// typeQuery opens the search on query and plays frames until done.
func typeQuery(t *testing.T, c *codeTab, r *frameRig, query string, done func() bool) {
	t.Helper()
	if !c.searching {
		c.openSearch()
	}
	c.query.SetText(query)
	playUntil(t, r, done)
}

func playUntil(t *testing.T, r *frameRig, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		r.now = r.now.Add(100 * time.Millisecond)
		r.frame()
		if done() {
			r.settle(t)
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("never got there:\n%s", r.drawn())
		}
	}
}

func textRead(c *codeTab, query string) func() bool {
	return func() bool { return c.hits.text.query == query && c.hits.text.cancel == nil }
}

func TestNamesThatStartWithTheQueryComeBeforeNamesAndFoldersThatHoldIt(t *testing.T) {
	got := rankNames([]string{"dock/a.go", "x/my_dock.go", "b/dock_z.go", "dock.go", "none.go"}, "Dock")
	want := []string{"dock.go", "b/dock_z.go", "x/my_dock.go", "dock/a.go"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestEveryNameThatMatchesIsListed(t *testing.T) {
	b := &searchBackend{files: longTree("file"), size: 10}
	c, r, _ := searchFrames(t, b)
	typeQuery(t, c, r, "file", textRead(c, "file"))
	if got := len(c.hits.names); got != len(b.files) || got <= 10 {
		t.Errorf("%d names listed of %d", got, len(b.files))
	}
}

func TestTheNextPageComesAsTheScrollNearsTheEndAndOneAtATime(t *testing.T) {
	b := &searchBackend{matches: append(fileLines("a.go", 150), fileLines("b.go", 150)...), size: 150}
	c, r, _ := searchFrames(t, b)
	typeQuery(t, c, r, "needle", textRead(c, "needle"))
	if got := len(c.hits.text.matches); got != 150 || b.pages() != 1 {
		t.Fatalf("%d matches from %d pages before any scroll", got, b.pages())
	}
	c.hits.textList.ScrollTo(100)
	c.version.Add(1)
	playUntil(t, r, func() bool { return len(c.hits.text.matches) == 300 && c.hits.text.cancel == nil })
	if b.pages() != 2 || c.hits.text.lines != 300 || c.hits.text.cut {
		t.Errorf("%d pages, %d lines, cut %v", b.pages(), c.hits.text.lines, c.hits.text.cut)
	}
	if last := b.asked[1]; last.AfterPath != "a.go" || last.AfterLine != 150 {
		t.Errorf("the second page was asked after %s:%d", last.AfterPath, last.AfterLine)
	}
}

func TestFoldAllHoldsForTheFilesStillToLoad(t *testing.T) {
	b := &searchBackend{matches: append(fileLines("a.go", 5), fileLines("b.go", 5)...), size: 5}
	c, r, _ := searchFrames(t, b)
	typeQuery(t, c, r, "needle", textRead(c, "needle"))
	// The button is a glyph alone, at the right end of the switch.
	r.click(t, r.smallestClickIn(t, image.Rect(340, 30, 400, 90)))
	// A folded list is short, so its end is on screen and the rest comes.
	playUntil(t, r, func() bool { return len(c.hits.text.matches) == 10 && c.hits.text.cancel == nil })
	for _, row := range c.hits.rows {
		if row.kind == searchRowLine {
			t.Fatalf("a line of %s is open", c.hits.groups[row.group].path)
		}
	}
	if len(c.hits.groups) != 2 {
		t.Errorf("%d files", len(c.hits.groups))
	}
	r.clickLabel(t, "b.go")
	r.waitFor(t, "needle")
}

// The tree is read again while a row is held down: the click still lands.
func TestAClickHeldAcrossATreeReadStillOpens(t *testing.T) {
	s := newSearchState(func() {})
	s.nameMatches(&treeData{listing: fileListing{Files: []string{"a.go"}}}, "a")
	held := s.clicks.of(0)
	s.clicks.flip()
	s.nameMatches(&treeData{listing: fileListing{Files: []string{"a.go"}}}, "a")
	if s.clicks.of(0) != held {
		t.Error("the read recreated the row under the pointer")
	}
}

func TestAPageOfAnOlderQueryIsDropped(t *testing.T) {
	var s textSearch
	s.invalidate = func() {}
	release, sent := make(chan struct{}), make(chan struct{}, 2)
	s.want("old", "t", true, func(context.Context, searchMatch) (searchResult, error) {
		<-release
		sent <- struct{}{}
		return searchResult{Matches: fileLines("old.go", 1)}, nil
	})
	landed := make(chan struct{})
	s.invalidate = func() { landed <- struct{}{} }
	s.want("new", "t", true, func(context.Context, searchMatch) (searchResult, error) {
		return searchResult{Matches: fileLines("new.go", 1)}, nil
	})
	<-landed
	close(release)
	<-sent
	s.take()
	s.take()
	if s.query != "new" || len(s.matches) != 1 || s.matches[0].Path != "new.go" {
		t.Errorf("held %q %+v", s.query, s.matches)
	}
}

func TestANewQueryCancelsTheReadOfTheOneBefore(t *testing.T) {
	var s textSearch
	s.invalidate = func() {}
	cancelled := make(chan struct{})
	s.want("old", "t", true, func(ctx context.Context, _ searchMatch) (searchResult, error) {
		<-ctx.Done()
		close(cancelled)
		return searchResult{}, ctx.Err()
	})
	s.stop()
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the read went on")
	}
}

func TestAServerWithoutPagesShowsItsOneAnswerAndSaysItIsCut(t *testing.T) {
	b := &searchBackend{matches: fileLines("a.go", 20), size: 5, old: true}
	c, r, _ := searchFrames(t, b)
	typeQuery(t, c, r, "needle", textRead(c, "needle"))
	r.frames(3)
	if b.pages() != 1 {
		t.Errorf("%d requests to a server that has no next page", b.pages())
	}
	want := i18n.T("git.fileSearch.cutNote", i18n.Args{"count": 5})
	if !r.shows(want) || !r.shows("5+") {
		t.Errorf("want %q and 5+:\n%s", want, r.drawn())
	}
}

func TestTheSwitchGoesToTextByItselfUntilThePersonPicks(t *testing.T) {
	b := &searchBackend{files: []string{"needle.go", "other.go"}, matches: fileLines("a.go", 2), size: 10}
	c, r, _ := searchFrames(t, b)
	typeQuery(t, c, r, "needle", textRead(c, "needle"))
	if c.hits.textShown {
		t.Fatal("with a name matching, Files is not what opened")
	}
	typeQuery(t, c, r, "zz", textRead(c, "zz"))
	if !c.hits.textShown {
		t.Fatal("no name matches and the text does, and the switch stayed on Files")
	}
	r.clickLabel(t, i18n.T("dock.searchResults.files"))
	typeQuery(t, c, r, "yy", textRead(c, "yy"))
	if c.hits.textShown {
		t.Error("the switch undid the person's choice")
	}
}

func TestNoMatchInEitherIsOneLineAndNoSwitch(t *testing.T) {
	b := &searchBackend{files: []string{"a.go"}, size: 10}
	c, r, _ := searchFrames(t, b)
	typeQuery(t, c, r, "dokc", textRead(c, "dokc"))
	if !r.shows(i18n.T("dock.searchResults.noMatch", i18n.Args{"query": "dokc"})) {
		t.Fatalf("no notice:\n%s", r.drawn())
	}
	if r.shows(i18n.T("dock.searchResults.files")) {
		t.Error("the switch is on screen over nothing")
	}
}

func TestUpDownAndEnterFromTheFieldMoveAndOpen(t *testing.T) {
	b := &searchBackend{files: []string{"needle_a.go", "needle_b.go"}, matches: append(fileLines("a.go", 2), fileLines("b.go", 2)...), size: 10}
	c, r, opened := searchFrames(t, b)
	typeQuery(t, c, r, "needle", textRead(c, "needle"))
	for _, k := range []key.Name{key.NameDownArrow, key.NameDownArrow, key.NameReturn} {
		r.press(k)
	}
	if opened.rel != "needle_b.go" {
		t.Fatalf("opened %+v from the names", *opened)
	}
	r.clickLabel(t, i18n.T("dock.searchResults.text"))
	r.focus(&c.query)
	// Folding the first file leaves its lines out of the walk.
	c.hits.toggle("a.go")
	r.settle(t)
	for _, k := range []key.Name{key.NameDownArrow, key.NameDownArrow, key.NameUpArrow, key.NameEnter} {
		r.press(k)
	}
	if want := (codeTarget{session: "/repo", rel: "b.go", line: 1}); *opened != want {
		t.Errorf("opened %+v, want %+v", *opened, want)
	}
}

func TestEnterAndTheArrowsDoNothingOnAnEmptiedField(t *testing.T) {
	b := &searchBackend{files: []string{"needle_a.go", "needle_b.go"}, size: 10}
	c, r, opened := searchFrames(t, b)
	typeQuery(t, c, r, "needle", textRead(c, "needle"))
	r.press(key.NameEscape)
	r.settle(t)
	for _, k := range []key.Name{key.NameDownArrow, key.NameUpArrow, key.NameReturn, key.NameEnter} {
		r.press(k)
	}
	if c.query.Text() != "" || (*opened != codeTarget{}) || c.hits.litName != 0 {
		t.Errorf("on the empty field: opened %+v, row %d", *opened, c.hits.litName)
	}
}

func TestAFailedNextPageSaysSoAndIsAskedAgainOnlyByScrollingToTheEnd(t *testing.T) {
	b := &searchBackend{matches: append(fileLines("a.go", 150), fileLines("b.go", 150)...), size: 150, broken: "the disk went away"}
	c, r, _ := searchFrames(t, b)
	typeQuery(t, c, r, "needle", textRead(c, "needle"))
	scroll := func(row int) {
		c.hits.textList.ScrollTo(row)
		c.version.Add(1)
		r.settle(t)
	}
	toEnd := func() {
		c.hits.textList.ScrollTo(len(c.hits.rows))
		c.version.Add(1)
	}
	toEnd()
	playUntil(t, r, func() bool { return b.pages() == 2 && c.hits.text.cancel == nil })
	r.frames(5)
	if b.pages() != 2 {
		t.Fatalf("%d requests while the list stood still, want the failed one alone", b.pages())
	}
	if !r.shows("300") || !r.shows(b.broken) {
		t.Fatalf("want the count kept and the failure said:\n%s", r.drawn())
	}
	b.mu.Lock()
	b.broken = ""
	b.mu.Unlock()
	scroll(20)
	if b.pages() != 2 {
		t.Fatalf("%d requests from scrolling away from the end", b.pages())
	}
	toEnd()
	playUntil(t, r, func() bool { return len(c.hits.text.matches) == 300 && c.hits.text.cancel == nil })
	if b.pages() != 3 || r.shows("the disk went away") {
		t.Errorf("%d requests, still saying the failure: %v", b.pages(), r.shows("the disk went away"))
	}
}

// The name stands in the middle of its 28, which leaves the 8 over the row and
// nothing between it and its own lines, pinned at the top too.
func TestAFilesNameStandsInTheMiddleOfItsRow(t *testing.T) {
	b := &searchBackend{matches: append(fileLines("dir/a.go", 40), fileLines("dir/b.go", 3)...), size: 100}
	c, r, _ := searchFrames(t, b)
	typeQuery(t, c, r, "needle", textRead(c, "needle"))
	// A label's bounds start at its text's top, and a TextXS line is 16.
	const textLine = 16
	want := (int(searchFileRow) - textLine) / 2
	check := func(what string) {
		row, name := topNode(t, r, "dir/a.go"), topNode(t, r, "a.go")
		if over := name.Min.Y - row.Min.Y; over != want {
			t.Errorf("%s: %d over the name in a row of %d, want %d", what, over, row.Dy(), want)
		}
	}
	check("at rest")
	c.hits.textList.ScrollTo(20)
	c.version.Add(1)
	r.settle(t)
	check("pinned")
}

// topNode is the bounds of the highest node drawn with label.
func topNode(t *testing.T, r *frameRig, label string) (best image.Rectangle) {
	t.Helper()
	for _, n := range r.nodes() {
		if n.Desc.Label == label && (best.Empty() || n.Desc.Bounds.Min.Y < best.Min.Y) {
			best = n.Desc.Bounds
		}
	}
	if best.Empty() {
		t.Fatalf("nothing drawn as %q:\n%s", label, r.drawn())
	}
	return best
}

// A match ending on the column's last cell, in a line that goes on, has that
// cell taken by the mark of the cut: the line starts further in instead.
func TestAMatchEndingExactlyAtTheEdgeIsShownWhole(t *testing.T) {
	const line, cols = "and the Review dock showing every change", 19
	runs := lineRuns(line, "dock", cols)
	if got := joinRuns(runs); !strings.Contains(got, "dock") || cells(got) > cols {
		t.Fatalf("shown = %q, the match is cut", got)
	}
	if !slices.Contains(runs, ui.MarkedSegment{Text: "dock", Marked: true}) {
		t.Errorf("runs = %+v, want the match marked", runs)
	}
}

func TestAMatchWiderThanTheColumnShowsItsStartMarked(t *testing.T) {
	runs := lineRuns("x := aVeryLongIdentifierName()", "aVeryLongIdentifierName", 10)
	want := []ui.MarkedSegment{{Text: "…"}, {Text: "aVeryLon", Marked: true}, {Text: "…"}}
	if !reflect.DeepEqual(runs, want) {
		t.Errorf("runs = %+v, want %+v", runs, want)
	}
}

func TestAFilesNameStaysAtTheTopWhileItsLinesScroll(t *testing.T) {
	b := &searchBackend{matches: append(fileLines("a.go", 40), fileLines("b.go", 3)...), size: 100}
	c, r, _ := searchFrames(t, b)
	typeQuery(t, c, r, "needle", textRead(c, "needle"))
	top := func() (at int) {
		for _, n := range r.nodes() {
			if n.Desc.Label == "a.go" && (at == 0 || n.Desc.Bounds.Min.Y < at) {
				at = n.Desc.Bounds.Min.Y
			}
		}
		return at
	}
	rest := top()
	c.hits.textList.ScrollTo(20)
	c.version.Add(1)
	r.settle(t)
	if got := top(); got != rest {
		t.Errorf("the file's name is at %d with its lines scrolled, want %d", got, rest)
	}
}

func TestAnOpenSearchStaysWithItsCheckout(t *testing.T) {
	b := &searchBackend{matches: fileLines("a.go", 3), size: 10}
	c, r, _ := searchFrames(t, b)
	typeQuery(t, c, r, "needle", textRead(c, "needle"))
	c.hits.toggle("a.go")
	held := c.hits
	c.follow("/other")
	if c.query.Text() != "" || c.hits == held {
		t.Fatalf("the other checkout opened on %q", c.query.Text())
	}
	c.follow("/repo")
	if c.query.Text() != "needle" || c.hits != held || !c.hits.folded("a.go") {
		t.Errorf("came back to %q", c.query.Text())
	}
}

func TestALineIsCutAtItsFrontOnlyWhenTheMatchWouldFallOff(t *testing.T) {
	for name, tc := range map[string]struct {
		line, query string
		cols        int
		want        string
	}{
		"fits from its start":  {"the needle is here and on", "needle", 12, "the needle is here and on"},
		"cut at a word":        {"alpha beta gamma delta needle", "needle", 20, "…delta needle"},
		"mid-word, no spaces":  {"abcdefghijklmnopqrstuvwxyzneedle;x", "needle", 16, "…vwxyzneedle;x"},
		"wide runes take two":  {"漢字漢字漢字漢字 needle", "needle", 20, "…字漢字 needle"},
		"a match wider than":   {"ab needle", "needle", 3, "…needle"},
		"nothing to find":      {"short", "needle", 3, "short"},
		"an already cut front": {"…aaaaaaaaaaaaaaaaaaaaneedle", "needle", 12, "…aaneedle"},
	} {
		if got := frontCut(tc.line, tc.query, tc.cols); got != tc.want {
			t.Errorf("%s: frontCut = %q, want %q", name, got, tc.want)
		}
	}
}

func TestALineTooLongEndsAtItsOwnMark(t *testing.T) {
	for line, want := range map[string]string{
		"d.peek.box = xy": "d.peek.box =…",
		"short":           "short",
		"漢字漢字漢字漢字":        "漢字漢字漢字…",
	} {
		if got := tailCut(line, 14); got != want {
			t.Errorf("tailCut(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestANarrowDockInTheLongestLocaleKeepsTheSearchInside(t *testing.T) {
	t.Cleanup(func() { i18n.SetCurrent(i18n.EN) })
	i18n.SetCurrent(i18n.RU)
	b := &searchBackend{files: longTree(strings.Repeat("needle-", 12)), matches: fileLines(strings.Repeat("dir/", 20)+"a.go", 3), size: 10}
	c, r, _ := searchFrames(t, b)
	r.size = image.Pt(280, 400)
	typeQuery(t, c, r, "needle", textRead(c, "needle"))
	for _, textShown := range []bool{false, true} {
		c.hits.textShown, c.hits.picked = textShown, true
		c.version.Add(1)
		r.settle(t)
		for _, n := range r.nodes() {
			if b := n.Desc.Bounds; n.Desc.Gestures != 0 && b.Max.X > r.size.X {
				t.Errorf("text %v: %q ends at %d, past %d", textShown, n.Desc.Label, b.Max.X, r.size.X)
			}
		}
	}
}
