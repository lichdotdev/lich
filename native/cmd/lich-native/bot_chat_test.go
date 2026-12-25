package main

import (
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

func botChatFrames(t *testing.T, items ...backend.ChatItem) (*window, *frameRig) {
	t.Helper()
	u, r, _ := chatFrames(t, api.ViewChat)
	u.model.projects[0].Sessions[0].Label = "Atlas"
	u.model.bots.set("", []api.Bot{{SessionID: "s1", Role: "Plans the work", Look: "king"}})
	u.model.chat.history("s1", items)
	return u, r
}

// A bot's own chat names it at the head with its role, and at each answer
// without it; the time a turn worked stands in the answer's head and opens
// what led to the answer. The head of a finished turn is the same for any
// provider: the rows come from the one chat.
func TestABotsChatLeadsWithTheBot(t *testing.T) {
	_, r := botChatFrames(t,
		backend.ChatItem{ID: "u1", Kind: api.ItemUser, Turn: 1, At: 1000, Text: "what is left?"},
		backend.ChatItem{ID: "t0", Kind: api.ItemTool, Turn: 1, At: 2000, Tool: &backend.ChatToolCall{Name: "Read", Title: "tax.go", State: api.ToolDone, Ended: 49000}},
		backend.ChatItem{ID: "a1", Kind: api.ItemAgent, Turn: 1, At: 49000, Text: "Two things."},
	)
	r.settle(t)
	label := i18n.T("bots.channels.workedShort", i18n.Args{"duration": chatElapsed(48_000_000_000)})
	if !r.showsAll("Atlas", "Plans the work", label) {
		t.Fatalf("the chat lacks the bot's head or the turn's time:\n%s", r.drawn())
	}
	if r.shows(chatDoneLabel("", 48_000_000_000)) {
		t.Errorf("the turn kept a line of its own:\n%s", r.drawn())
	}
	r.clickLabel(t, label)
	r.settle(t)
	if !r.shows("tax.go") {
		t.Errorf("the head did not open what led to the answer:\n%s", r.drawn())
	}
}

// An empty bot's chat has the bot in the middle, name and role, and none of
// the start screen's question.
func TestAnEmptyBotsChatHasTheBotInTheMiddle(t *testing.T) {
	_, r := botChatFrames(t)
	r.settle(t)
	before, _ := chatStartQuestion("s1")
	if !r.showsAll("Atlas", "Plans the work") || r.shows(before) {
		t.Errorf("the empty chat:\n%s", r.drawn())
	}
}
