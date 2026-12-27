package store

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lichdotdev/lich/api"
)

// A turn of a bot, of its channel seat or of its routine's session is the
// bot's activity; any other session's is nobody's.
func TestTouchBot(t *testing.T) {
	svc := botTestStore(t)
	if _, err := svc.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "team", Members: []string{"s1"}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSeat("c1", "s1", "seat"); err != nil {
		t.Fatal(err)
	}
	if b, _, err := svc.Bot("s1"); err != nil || b.LastAt == 0 {
		t.Fatalf("a new bot's activity = %d, %v; want when it was made", b.LastAt, err)
	}
	for id, want := range map[string]bool{"s1": true, "seat": true, "keep": false} {
		if got, err := svc.TouchBot(id); err != nil || got != want {
			t.Errorf("TouchBot(%q) = %v, %v; want %v", id, got, err, want)
		}
	}
}

// A channel's row reads the start of its newest post or handoff, with who
// wrote it, "" for the person.
func TestAChannelsLastLine(t *testing.T) {
	svc := botTestStore(t)
	if _, err := svc.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "team", Members: []string{"s1"}}); err != nil {
		t.Fatal(err)
	}
	read := func() api.Channel {
		t.Helper()
		chans, err := svc.Channels()
		if err != nil || len(chans) != 1 {
			t.Fatalf("channels = %v, %v", chans, err)
		}
		return chans[0]
	}
	if c := read(); c.LastAt == 0 || c.LastText != "" {
		t.Fatalf("an empty channel = %+v, want when it was made and no line", c)
	}
	add := func(m api.ChannelMessage) {
		t.Helper()
		m.ChannelID, m.At = "c1", 10
		if _, err := svc.AddMessage(m); err != nil {
			t.Fatal(err)
		}
	}
	add(api.ChannelMessage{Kind: api.MessagePost, Author: "s1", AuthorLabel: "Atlas", Text: "done\n\n  " + strings.Repeat("é", 4000)})
	add(api.ChannelMessage{Kind: api.MessageWorked, Author: "s1", AuthorLabel: "Atlas"})
	if c := read(); c.LastAuthor != "Atlas" || !strings.HasPrefix(c.LastText, "done\n\n  é") || utf8.RuneCountInString(c.LastText) != previewRunes {
		t.Errorf("after a long post: %q by %q", c.LastText, c.LastAuthor)
	}
	add(api.ChannelMessage{Kind: api.MessagePost, Files: []string{"/drop/plan.md"}})
	if c := read(); c.LastAuthor != "" || c.LastText != "`plan.md`" {
		t.Errorf("the person's file: %q by %q", c.LastText, c.LastAuthor)
	}
}

// A message that opens with a quote, as one with comments does, is read by what
// it says of it, and by the quote when it says nothing. Any other is as written.
func TestTheLastLineOfAMessageThatQuotes(t *testing.T) {
	for text, want := range map[string]string{
		"> it stays 300 ms, so\n> it can be reached.\n\n300 ms feels slow, try 150.": "300 ms feels slow, try 150.",
		"> one\n\nYes.\n\n> two\n\nNo.\n\n---\n\n@Atlas go on.":                      "Yes.\nNo.\n@Atlas go on.",
		"> one\n\nBoth?":                    "Both?",
		"> first line\n>\n> third line":     "first line\n\nthird line",
		"> one\n\n> two":                    "one\ntwo",
		"plain\nwords":                      "plain\nwords",
		"I said:\n\n> this\n\n---\n\n5 > 3": "I said:\n\n> this\n\n---\n\n5 > 3",
		"":                                  "",
	} {
		for _, author := range []string{"", "Atlas"} {
			svc := botTestStore(t)
			if _, err := svc.SaveChannel(api.SaveChannelOptions{ID: "c1", ProjectID: "p1", Name: "team", Members: []string{"s1"}}); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.AddMessage(api.ChannelMessage{ChannelID: "c1", At: 10, Kind: api.MessagePost, Author: author, AuthorLabel: author, Text: text}); err != nil {
				t.Fatal(err)
			}
			chans, err := svc.Channels()
			if err != nil || len(chans) != 1 {
				t.Fatalf("channels = %v, %v", chans, err)
			}
			if chans[0].LastText != want {
				t.Errorf("%q by %q reads %q, want %q", text, author, chans[0].LastText, want)
			}
		}
	}
}
