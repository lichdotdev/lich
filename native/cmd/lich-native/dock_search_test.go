package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/lichdotdev/lich/native/ui"
)

func TestHighlightSegmentsMarksEveryCaseInsensitiveOccurrence(t *testing.T) {
	got := highlightSegments("Foo bar foo", "FOO")
	want := []ui.MarkedSegment{{Text: "Foo", Marked: true}, {Text: " bar ", Marked: false}, {Text: "foo", Marked: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("segments = %+v, want %+v", got, want)
	}
}

func TestHighlightSegmentsMarksPastARuneWhoseLowercaseResizes(t *testing.T) {
	got := highlightSegments("İİ\tİstanbul", "stan")
	want := []ui.MarkedSegment{{Text: "İİ\tİ"}, {Text: "stan", Marked: true}, {Text: "bul"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("segments = %+v, want %+v", got, want)
	}
}

func TestSearchFootnoteSaysWhatWasNotRead(t *testing.T) {
	r := searchResult{Matches: make([]searchMatch, 2), Cut: true, TooLarge: 1}
	want := "Showing the first 2 matching lines. Narrow the search. 1 file over 1 MB not searched."
	if got := searchFootnote(r); got != want {
		t.Errorf("footnote = %q, want %q", got, want)
	}
	if got := searchFootnote(searchResult{}); got != "" {
		t.Errorf("a whole answer owes %q", got)
	}
}

func TestSettlerWaitsForTypingToPauseButClearsAtOnce(t *testing.T) {
	var s settler
	t0 := time.Unix(100, 0)
	if got, next := s.at("ab", t0); got != "" || !next.Equal(t0.Add(searchSettle)) {
		t.Errorf("while typing = %q next %v", got, next)
	}
	if got, _ := s.at("abc", t0.Add(200*time.Millisecond)); got != "" {
		t.Errorf("a keystroke restarted nothing: %q", got)
	}
	if got, next := s.at("abc", t0.Add(450*time.Millisecond)); got != "abc" || !next.IsZero() {
		t.Errorf("after the pause = %q next %v", got, next)
	}
	if got, _ := s.at("", t0.Add(460*time.Millisecond)); got != "" {
		t.Errorf("cleared = %q, want at once", got)
	}
}
