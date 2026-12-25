package main

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

// The files of a turn hang under its message, shut: a head for several, the
// line itself for one. A click opens the card and then a file, whose diff is
// read then, with a line saying when lich kept only part of it.
func TestAChannelShowsTheFilesATurnChanged(t *testing.T) {
	u, r, f := channelFrames(t,
		api.ChannelMessage{ID: 1, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessagePost, Text: "Done.", At: 100},
		api.ChannelMessage{ID: 2, Author: "s1", AuthorLabel: "Atlas", Kind: api.MessageWorked, Seconds: 30, At: 100,
			Changes: []api.ChannelChange{{Path: "site/a.css", Added: 2, Removed: 1}, {Path: "site/b.css", Added: 1}}},
	)
	f.answers = map[string]any{api.ChannelsDiff.Name: api.ChannelDiff{Diffs: []string{"--- a/site/a.css\n+++ b/site/a.css\n@@ -1 +1 @@\n-x\n+y\n"}, Cut: true}}
	r.settle(t)
	if !r.shows("Changed 2 files") || r.shows("a.css") {
		t.Fatalf("the card does not start shut:\n%s", r.drawn())
	}
	r.clickLabel(t, "Changed 2 files")
	r.settle(t)
	if !r.showsAll("a.css", "b.css") {
		t.Fatalf("the card did not open:\n%s", r.drawn())
	}
	if _, read := u.channels.diffs.get(channelFileKey{"c1", 2, "site/a.css"}); read {
		t.Error("a diff was read before its row opened")
	}
	r.clickLabel(t, "a.css")
	r.until(t, "the diff read", func() bool { _, ok := u.channels.diffs.get(channelFileKey{"c1", 2, "site/a.css"}); return ok })
	r.settle(t)
	if !r.shows("lich kept only the start of this diff") {
		t.Errorf("a cut diff does not say so:\n%s", r.drawn())
	}
}
