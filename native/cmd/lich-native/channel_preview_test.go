package main

import (
	"testing"

	"github.com/lichdotdev/lich/api"
)

// A channel's row reads its last message as it does rendered, without its marks.
func TestAChannelsRowReadsItsLastMessageWithoutMarks(t *testing.T) {
	for name, c := range map[string]struct{ src, want string }{
		"bold":              {"**Achado 44 entregue**", "Achado 44 entregue"},
		"italics":           {"_one_ and *two*", "one and two"},
		"inline code":       {"run `go test` now", "run go test now"},
		"link":              {"[the PR](https://x.dev/1) is up", "the PR is up"},
		"heading":           {"## Done\n\nThe docs open.", "The docs open."},
		"heading alone":     {"## Done", "Done"},
		"list":              {"- one\n- two", "one two"},
		"table":             {"| a | b |\n|---|---|\n| c | d |", "a"},
		"fence":             {"```go\nfunc a() {}\n```", "func a() {}"},
		"quote":             {"> one\n> two", "one two"},
		"mark never closed": {"**half a mark", "**half a mark"},
		"underscores":       {"TestX_foo_bar fails", "TestX_foo_bar fails"},
		"asterisks":         {"2 * 3 * 4", "2 * 3 * 4"},
		"mention":           {"@Atlas go on", "@Atlas go on"},
		"a file's name":     {"`__init__.py`", "__init__.py"},
		"nothing to read":   {"---", "---"},
		"one line, cut":     {"## Done **now**", "Done now"},
	} {
		m := &model{}
		m.channels.set("", []api.Channel{{ID: "c1", LastAuthor: "Josias", LastText: c.src}})
		if got, want := lastMessage(m.channels.all()[0]), "Josias: "+c.want; got != want {
			t.Errorf("%s: %q reads %q, want %q", name, c.src, got, want)
		}
	}
}

func TestAQuoteReadsWithoutItsMarks(t *testing.T) {
	_, r := bubbleFrames(t, bubbleReply(2, "Yes.", bubbleAt(11, 3),
		api.ChannelQuote{ID: 90, AuthorLabel: "Forge", Text: "**Achado 44**\n\n- in `a.go`"}))
	r.settle(t)
	r.boundsOf(t, "Forge: Achado 44 in a.go")
}

// The bell's row for a post says its first line as it reads, whatever marks it
// is written with.
func TestABellRowSaysAPostsFirstLineAsItReads(t *testing.T) {
	u := bellWindow(t, "claude")
	list := bellChannel(true)
	list[0].Members[1].WaitText = "## Which _branch_ of [the repo](https://x.dev)?\n\n- main\n- dev"
	u.model.channels.set("", list)
	items := u.model.notifications()
	if len(items) != 1 || items[0].under() != "lich · Which branch of the repo?" {
		t.Errorf("the bell holds %q", bellTitles(items))
	}
}
