package main

import (
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// The line that ends a routine run quietly is lich's, not the person's: the
// chat never shows it.
func TestChatHidesTheQuietMarker(t *testing.T) {
	for in, want := range map[string]string{
		"Nothing new.\n\n" + api.QuietMarker:      "Nothing new.",
		"Nothing new.\n" + api.QuietMarker + "\n": "Nothing new.",
		api.QuietMarker: "",
		"Write " + api.QuietMarker + " to stay quiet.": "Write " + api.QuietMarker + " to stay quiet.",
		"No marker here.": "No marker here.",
	} {
		if got := withoutQuietMarker(backend.ChatItem{Kind: api.ItemAgent, Text: in}).Text; got != want {
			t.Errorf("withoutQuietMarker(%q) = %q, want %q", in, got, want)
		}
	}
	user := backend.ChatItem{Kind: api.ItemUser, Text: api.QuietMarker}
	if got := withoutQuietMarker(user).Text; got != api.QuietMarker {
		t.Errorf("a person's message lost its text: %q", got)
	}
	var s chatStore
	s.apply(api.ChatItemUpdate{SessionID: "s1", Item: api.ChatItem{ID: "a", Kind: api.ItemAgent, Text: "Done.\n" + api.QuietMarker}})
	s.history("s2", []backend.ChatItem{{ID: "b", Kind: api.ItemAgent, Text: "Done.\n" + api.QuietMarker}})
	if s.items["s1"][0].Text != "Done." || s.items["s2"][0].Text != "Done." {
		t.Fatalf("stored texts %q and %q, want the marker gone", s.items["s1"][0].Text, s.items["s2"][0].Text)
	}
}
