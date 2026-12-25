package markdown

import (
	"strings"
	"testing"
	"time"
)

// take is the passage of a drag from rune from to rune to of cell n.
func (r *selectRig) take(n, from, to int) Passage {
	r.t.Helper()
	c := r.cell(n)
	c.sel.anchor, c.sel.caret = from, to
	p := r.cache.Passage("k")
	r.cache.DropSelection()
	return p
}

// markedText is what the mark of passage i reads, a line per cell.
func (r *selectRig) markedText(i int) string {
	var out []string
	for _, c := range r.cache["k"].cells {
		for _, m := range c.marks {
			if m.i == i {
				out = append(out, c.visibleText(m.from, m.to))
			}
		}
	}
	return strings.Join(out, "\n")
}

// Text written twice in one answer is marked where it was selected.
func TestAMarkStandsOnTheOccurrenceSelected(t *testing.T) {
	r := newSelectRig(t, "the delay and the delay again")
	r.marks = &Marks{Active: -1, Passages: []Passage{r.take(0, 14, 23)}}
	r.frame()
	marks := r.cell(0).marks
	if len(marks) != 1 || marks[0].from != 14 || marks[0].to != 23 {
		t.Fatalf("marks %+v, want the second \"the delay\", 14 to 23", marks)
	}
}

// A mark stays on its text as the answer grows, its Markdown closes and its
// lines wrap elsewhere, and is gone with the text.
func TestAMarkFollowsItsText(t *testing.T) {
	r := newSelectRig(t, "one **two three four")
	at := strings.Index("one **two three four", "three")
	r.marks = &Marks{Active: -1, Passages: []Passage{r.take(0, at, at+len("three"))}}
	for name, src := range map[string]string{
		"grown":           "one **two three four five\n\nand another paragraph",
		"its bold closed": "one **two three four** five",
	} {
		r.src = src
		r.frame()
		if got := r.markedText(0); got != "three" {
			t.Errorf("%s: the mark reads %q, want three", name, got)
		}
	}
	r.src = "another text"
	r.frame()
	if got := r.markedText(0); got != "" {
		t.Errorf("the mark reads %q in a body without its text", got)
	}
}

// A path drawn as its file's name only once the checkout was read, and a
// mention, keep the marks that hold them and those after them.
func TestAMarkOutlivesHowItsTextIsDrawn(t *testing.T) {
	const src = "See `internal/app.go` and then ask Atlas about it"
	r := newSelectRig(t, src)
	whole := r.cell(0).cellText()
	from := len([]rune(whole[:strings.Index(whole, "then")]))
	r.marks = &Marks{Active: -1, Passages: []Passage{
		r.take(0, 0, len([]rune(whole))),
		r.take(0, from, from+len("then ask")),
	}}
	want := r.marks.Passages[0].Text
	r.paths = &Paths{Link: func(string) bool { return true }, Version: 1}
	r.frame()
	if got := r.cell(0).cellText(); got == whole {
		t.Fatal("the path is drawn as before: this test shows nothing")
	}
	if got := r.markedText(0); got != want {
		t.Errorf("the whole line's mark reads %q, want %q", got, want)
	}
	if got := r.markedText(1); got != "then ask" {
		t.Errorf("the mark after the path reads %q, want then ask", got)
	}
}

// A click on a mark opens it, one beside it does not, and a click on a link
// in it opens the link.
func TestAClickOnAMarkOpensIt(t *testing.T) {
	r := newSelectRig(t, "alpha beta [site](https://lich.dev) end")
	var opened []int
	whole := r.cell(0).cellText()
	r.marks = &Marks{Active: -1, Open: func(i int) { opened = append(opened, i) }, Passages: []Passage{r.take(0, 6, len([]rune(whole))-4)}}
	r.frame()
	r.at += time.Second
	r.click(r.runeAt(1), 0)
	if len(opened) != 0 {
		t.Errorf("a click beside the mark opened %v", opened)
	}
	r.at += time.Second
	r.click(r.runeAt(8), 0)
	if len(opened) != 1 {
		t.Errorf("a click on the mark opened %v, want it once", opened)
	}
	r.at += time.Second
	r.click(r.runeAt(len([]rune(whole))-6), 0)
	if len(opened) != 1 || len(r.opened) != 1 {
		t.Errorf("a click on the link in it opened marks %v and links %v, want the link alone", opened, r.opened)
	}
}

// Two stretches that read the same are two passages.
func TestPassagesAreToldApartByTheirPlace(t *testing.T) {
	r := newSelectRig(t, "the delay and the delay again")
	first, second := r.take(0, 0, 9), r.take(0, 14, 23)
	if first.Text != second.Text || first.Same(second) || !first.Same(r.take(0, 0, 9)) {
		t.Errorf("%+v and %+v: want one text, two passages, and the first equal to itself", first, second)
	}
}
