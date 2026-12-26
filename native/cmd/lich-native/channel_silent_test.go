package main

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

// A turn that ended with no message shows its files under its worked line, and
// a later turn's message keeps its own files only. A line with no files stands
// alone.
func TestAChannelShowsTheFilesOfATurnWithNoMessage(t *testing.T) {
	file := func(path string) api.ChannelChange { return api.ChannelChange{Path: path, Added: 1} }
	_, r, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessageWorked, Seconds: 5, At: 100},
		api.ChannelMessage{ID: 2, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessageWorked, Seconds: 30, At: 200,
			Changes: []api.ChannelChange{file("a.go"), file("b.go"), file("c.go")}},
		api.ChannelMessage{ID: 3, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessagePost, Text: "Done.", At: 300},
		api.ChannelMessage{ID: 4, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessageWorked, Seconds: 20, At: 300,
			Changes: []api.ChannelChange{file("d.go"), file("e.go")}},
	)
	r.settle(t)
	stopped, later, words := r.boundsOf(t, "Changed 3 files"), r.boundsOf(t, "Changed 2 files"), r.boundsOf(t, "Done.")
	if stopped.Min.Y > words.Min.Y || later.Min.Y < words.Min.Y {
		t.Errorf("cards at %v and %v around the message at %v", stopped, later, words)
	}
	if stopped.Min.X != later.Min.X {
		t.Errorf("the card starts at %d, off the balloons' column at %d", stopped.Min.X, later.Min.X)
	}
	r.clickLabel(t, "Changed 3 files")
	r.settle(t)
	if !r.showsAll("a.go", "b.go", "c.go") || r.shows("d.go") {
		t.Errorf("the card did not open on its own files:\n%s", r.drawn())
	}
}
