package main

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

// Whatever happens to a conversation, the rows kept from the frame before
// and brought up to date are the ones folding it whole gives, and a row said
// unchanged is.
func TestChatRowCacheFollowsTheConversation(t *testing.T) {
	var s chatStore
	s.history("s1", longChat(3))
	at := novDay(18, 23, 50)
	put := func(it backend.ChatItem) func() {
		return func() { s.apply(api.ChatItemUpdate{SessionID: "s1", Item: it}) }
	}
	running := false
	call := func(id, state, diff string, turn int) backend.ChatItem {
		return backend.ChatItem{ID: id, Kind: api.ItemTool, Turn: turn, At: at + 1000, Tool: &backend.ChatToolCall{Name: "Bash", State: state, Diff: diff}}
	}
	permission := backend.ChatItem{ID: "p", Kind: api.ItemPermission, Turn: 5, At: at, Permission: &backend.ChatPermission{}}
	answered := permission
	answered.Permission = &backend.ChatPermission{Chosen: "yes"}
	steps := []struct {
		name string
		do   func()
	}{
		{"history", func() {}},
		{"nothing", func() {}},
		{"a message", func() {
			running = true
			put(backend.ChatItem{ID: "u4", Kind: api.ItemUser, Turn: 4, At: at, Text: "go"})()
		}},
		{"a call", put(call("c1", api.ToolRunning, "", 4))},
		{"time", func() {}},
		{"the call ends", put(call("c1", api.ToolDone, "", 4))},
		{"an edit", put(call("e1", api.ToolDone, "+a", 4))},
		{"an answer", put(backend.ChatItem{ID: "a4", Kind: api.ItemAgent, Turn: 4, At: at + 2000, Text: "one"})},
		{"the answer grows", put(backend.ChatItem{ID: "a4", Kind: api.ItemAgent, Turn: 4, At: at + 2000, Text: "one two"})},
		{"an old answer changes", put(backend.ChatItem{ID: "a1", Kind: api.ItemAgent, Turn: 2, At: at - 5000, Text: "other"})},
		{"the turn ends", func() { running = false }},
		{"a message the next day", func() {
			running = true
			put(backend.ChatItem{ID: "u5", Kind: api.ItemUser, Turn: 5, At: at + 20*60*1000, Text: "more"})()
		}},
		{"a permission", put(permission)},
		{"a message past it", put(backend.ChatItem{ID: "u6", Kind: api.ItemUser, Turn: 6, At: at + 21*60*1000, Text: "and"})},
		{"the permission answered", put(answered)},
		{"a turn that opens with an edit", put(call("e7", api.ToolDone, "+b", 7))},
		{"an earlier turn's late item", put(backend.ChatItem{ID: "late", Kind: api.ItemAgent, Turn: 5, At: at, Text: "late"})},
		{"a new conversation", func() { running = false; s.history("s1", longChat(1)) }},
	}
	var c chatRowCache
	var before []chatRow
	for i, step := range steps {
		step.do()
		now := time.UnixMilli(at).Add(time.Duration(i) * time.Minute)
		items := s.of("s1")
		rows, changed := c.rowsOf(items, claudeKind, running, now, turnFold{})
		want, _ := turnFold{}.rows(time.Time{}, items, claudeKind, running, now)
		if !reflect.DeepEqual(rows, want) {
			t.Fatalf("%s: the rows kept are not the ones the conversation folds to:\n got %+v\nwant %+v", step.name, rows, want)
		}
		for j := range changed {
			got, was := rows[j], before[j]
			got.took, was.took = 0, 0
			if !reflect.DeepEqual(got, was) {
				t.Errorf("%s: row %d changed and was said not to", step.name, j)
			}
		}
		before = append([]chatRow(nil), rows...)
	}
}

// What a frame reads of a conversation stays as it was read while the next
// updates land.
func TestChatItemsReadAreNotWrittenTo(t *testing.T) {
	var s chatStore
	s.history("s1", longChat(2))
	read := s.of("s1")
	want := append([]backend.ChatItem(nil), read...)
	for i := range 3 {
		s.apply(api.ChatItemUpdate{SessionID: "s1", Item: backend.ChatItem{ID: "a1", Kind: api.ItemAgent, Turn: 2, Text: strconv.Itoa(i)}})
		s.apply(api.ChatItemUpdate{SessionID: "s1", Item: backend.ChatItem{ID: "n" + strconv.Itoa(i), Kind: api.ItemAgent, Turn: 3}})
	}
	if !reflect.DeepEqual(read, want) {
		t.Error("an update wrote to the conversation a frame holds")
	}
	if got := s.of("s1"); len(got) != len(want)+3 || got[len(want)-1].Text != "2" {
		t.Errorf("the conversation holds %d items and %q, want %d and the last update", len(got), got[len(want)-1].Text, len(want)+3)
	}
}
