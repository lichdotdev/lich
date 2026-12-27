package main

// The text search's answer, a page at a time: the first as the query settles,
// the next as the scroll nears the end, one in flight at once.

import (
	"context"
	"sync"
)

// searchFetch asks for the page after the given match, the first for none.
type searchFetch func(ctx context.Context, after searchMatch) (searchResult, error)

type textSearch struct {
	invalidate func()

	// query and matches are what is held; lines and tooLarge came with the
	// first page, lines only from a server that sends pages.
	query    string
	matches  []searchMatch
	lines    int
	tooLarge int
	cut      bool
	err      error
	// moreErr is why the next page did not come; the pages held stay. left is
	// set once the list's end was left since, which arms the next ask.
	moreErr error
	left    bool
	pages   int
	// rev moves with every page taken.
	rev int

	// asked and askedTree are what the last first page was asked for.
	asked, askedTree string
	cancel           context.CancelFunc
	seq              int

	mu    sync.Mutex
	inbox *searchPage
}

type searchPage struct {
	seq    int
	first  bool
	result searchResult
	err    error
}

// want asks for query's first page. The same query is asked again when the
// tree was re-read, so a file the agent just wrote is searched without a
// keystroke, but only while still is true: a list the person has moved in is
// left as it is.
func (t *textSearch) want(query, tree string, still bool, fetch searchFetch) {
	if query == "" {
		return
	}
	if query == t.asked && (tree == t.askedTree || t.pages > 1 || !still) {
		return
	}
	t.asked, t.askedTree = query, tree
	t.ask(true, searchMatch{}, fetch)
}

// more asks for the page after the last one held. A server from before pages
// sends a cut answer with no count, and has no next page.
func (t *textSearch) more(fetch searchFetch) {
	if !t.paged() || t.cancel != nil || t.err != nil || t.asked != t.query || len(t.matches) == 0 {
		return
	}
	t.ask(false, t.matches[len(t.matches)-1], fetch)
}

// due reports whether the list asks for its next page: near its end, or, after
// one failed, only once the end was left and is reached again, so a server that
// keeps failing is not asked every frame.
func (t *textSearch) due(near, atEnd bool) bool {
	if t.moreErr == nil {
		return near
	}
	if !atEnd {
		t.left = true
		return false
	}
	return t.left
}

// paged reports more pages to ask for.
func (t *textSearch) paged() bool { return t.cut && t.lines > 0 }

func (t *textSearch) ask(first bool, after searchMatch, fetch searchFetch) {
	if t.cancel != nil {
		t.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel = cancel
	t.seq++
	go func(seq int) {
		result, err := fetch(ctx, after)
		if ctx.Err() != nil {
			return
		}
		t.mu.Lock()
		t.inbox = &searchPage{seq: seq, first: first, result: result, err: err}
		t.mu.Unlock()
		t.invalidate()
	}(t.seq)
}

// take applies the page that landed, and reports whether it answers another
// query than the one held. A page of an older query is dropped.
func (t *textSearch) take() (another bool) {
	t.mu.Lock()
	page := t.inbox
	t.inbox = nil
	t.mu.Unlock()
	if page == nil || page.seq != t.seq || t.cancel == nil {
		return false
	}
	t.cancel()
	t.cancel = nil
	t.rev++
	r := page.result
	if !page.first {
		t.moreErr, t.left = page.err, false
		if page.err == nil {
			t.matches, t.cut = append(t.matches, r.Matches...), r.Cut
			t.pages++
		}
		return false
	}
	another = t.query != t.asked
	t.query, t.err, t.moreErr, t.pages = t.asked, page.err, nil, 1
	t.matches, t.lines, t.tooLarge, t.cut = r.Matches, r.Lines, r.TooLarge, r.Cut
	return another
}

// stop drops the page in flight, so the next want or more asks again.
func (t *textSearch) stop() {
	if t.cancel == nil {
		return
	}
	t.cancel()
	t.cancel = nil
	t.asked, t.askedTree = t.query, ""
}
