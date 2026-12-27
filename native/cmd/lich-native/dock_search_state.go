package main

// What a checkout's open search holds: the query, which of its two lists is
// shown, each list's place, the folded files and the lit row.

import (
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/native/ui"
)

type searchState struct {
	// query is the field's text while another checkout is shown.
	query string
	// list is the Files list's place, textList the Text one's.
	list, textList widget.List
	tabs           ui.TabsState
	// textShown is the list on screen. Files opens; with no name matching and
	// the text doing so it goes to Text, once per query, until the person
	// picks one.
	textShown, picked bool
	decided           string
	litName, litHit   int

	names     []string
	namesFrom *treeData
	namesFor  string

	text textSearch
	// foldAll folds every file, the ones still to load too; flipped are the
	// files the person turned against it.
	foldAll bool
	flipped map[string]bool
	rows    []textRow
	groups  []fileGroup
	built   int // the text.rev the rows were built from, 0 to build again

	foldButton ui.IconActionState
	sticky     ui.Clickable
	clicks     rowClicks
}

func newSearchState(invalidate func()) *searchState {
	s := &searchState{flipped: map[string]bool{}}
	s.list.Axis, s.textList.Axis = layout.Vertical, layout.Vertical
	s.text.invalidate = invalidate
	return s
}

// restart forgets the place in the lists, for another query's answer.
func (s *searchState) restart() {
	s.litHit, s.foldAll, s.built = 0, false, 0
	clear(s.flipped)
	s.clicks.reset()
	s.textList.Position = layout.Position{}
}

// nameMatches is the listing's paths matching query, kept for as long as
// neither changes.
func (s *searchState) nameMatches(data *treeData, query string) []string {
	if data == nil {
		return nil
	}
	if data != s.namesFrom || query != s.namesFor {
		// Another query's rows are others; the same one's, read again, keep
		// their clickables, or a click held across the read would be lost.
		if query != s.namesFor {
			s.litName = 0
			s.list.Position = layout.Position{}
			s.clicks.reset()
		}
		s.names, s.namesFrom, s.namesFor = rankNames(data.listing.Files, query), data, query
		s.litName = max(min(s.litName, len(s.names)-1), 0)
	}
	return s.names
}

// decide moves to the list that has something for query, unless the person
// picked one. known is whether query's text has been read.
func (s *searchState) decide(query string, names int, known bool) {
	switch {
	case s.picked || s.decided == query:
	case names > 0:
		s.textShown, s.decided = false, query
	case known:
		s.textShown, s.decided = len(s.text.matches) > 0, query
	}
}

// fileGroup is a file's run of matches.
type fileGroup struct {
	path     string
	from, to int
}

type textRowKind uint8

const (
	searchRowFile textRowKind = iota
	searchRowLine
	searchRowGap
)

type textRow struct {
	kind  textRowKind
	group int
	hit   int // the match of a searchRowLine
}

func (s *searchState) folded(path string) bool { return s.foldAll != s.flipped[path] }

// build lays the matches out as rows, once per page and per fold.
func (s *searchState) build() {
	if s.built == s.text.rev && s.built != 0 {
		return
	}
	s.built = s.text.rev
	s.rows, s.groups = s.rows[:0], s.groups[:0]
	matches := s.text.matches
	for from := 0; from < len(matches); {
		to := from + 1
		for to < len(matches) && matches[to].Path == matches[from].Path {
			to++
		}
		g := len(s.groups)
		s.groups = append(s.groups, fileGroup{path: matches[from].Path, from: from, to: to})
		s.rows = append(s.rows, textRow{kind: searchRowFile, group: g})
		if !s.folded(matches[from].Path) {
			for hit := from; hit < to; hit++ {
				s.rows = append(s.rows, textRow{kind: searchRowLine, group: g, hit: hit})
			}
		}
		s.rows = append(s.rows, textRow{kind: searchRowGap, group: g})
		from = to
	}
}

func (s *searchState) toggle(path string) {
	s.flipped[path] = !s.flipped[path]
	s.built, s.text.left = 0, true
}

func (s *searchState) toggleAll() {
	s.foldAll, s.built, s.text.left = !s.foldAll, 0, true
	clear(s.flipped)
}

// step moves the lit row of the shown list by one, over folded lines, and
// scrolls it in.
func (s *searchState) step(by int) {
	if !s.textShown {
		s.litName = max(min(s.litName+by, len(s.names)-1), 0)
		scrollIn(&s.list, s.litName)
		return
	}
	s.build()
	best := -1
	for i, r := range s.rows {
		if r.kind != searchRowLine {
			continue
		}
		if by < 0 && r.hit < s.litHit {
			best = i
		}
		if by > 0 && r.hit > s.litHit {
			best = i
			break
		}
	}
	if best >= 0 {
		s.litHit = s.rows[best].hit
		scrollIn(&s.textList, best)
	}
}

// scrollIn brings row into view, clear of the file name pinned over the top.
func scrollIn(list *widget.List, row int) {
	p := list.Position
	switch {
	case row <= p.First:
		list.ScrollTo(max(row-1, 0))
	case row >= p.First+p.Count-1:
		list.ScrollTo(max(row-p.Count+2, 0))
	}
}

// rowClicks holds a clickable for each row drawn last, and no other, so a
// frame's cost does not grow with the list.
type rowClicks struct{ drawn, next map[int]*ui.Clickable }

func (c *rowClicks) of(row int) *ui.Clickable {
	click := c.drawn[row]
	if click == nil {
		click = new(ui.Clickable)
	}
	if c.next == nil {
		c.next = map[int]*ui.Clickable{}
	}
	c.next[row] = click
	return click
}

func (c *rowClicks) flip() {
	c.drawn, c.next = c.next, c.drawn
	clear(c.next)
}

func (c *rowClicks) reset() {
	clear(c.drawn)
	clear(c.next)
}
