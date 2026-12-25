package main

import (
	"encoding/json"
	"image"
	"image/draw"
	"slices"
	"testing"
	"time"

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

// The first message to a bot shows in the frame that reads it, and its head
// comes back with no other input: the window draws only when asked to. The
// composer stays where it stood.
func TestTheFirstMessageToABotShowsAtOnce(t *testing.T) {
	u, r := botChatFrames(t)
	r.settle(t)
	hint := i18n.T("chat.composer.placeholder", i18n.Args{"provider": "Atlas"})
	composer := r.glyph(t, hint)
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, At: 1000, Text: "hello there"}})
	_, redraw := r.frame()
	if !r.shows("hello there") {
		t.Fatalf("the message is not on the screen:\n%s", r.drawn())
	}
	if at := r.glyph(t, hint); at != composer {
		t.Errorf("the composer jumped from %v to %v", composer, at)
	}
	for frames := 0; !r.shows("Atlas"); frames++ {
		if !redraw || frames > 100 {
			t.Fatalf("no frame was asked to draw the bot's head:\n%s", r.drawn())
		}
		r.now = r.now.Add(16 * time.Millisecond)
		_, redraw = r.frame()
	}
}

// Only the answer under way plays its state: the ones before it keep the still
// face while the bot works.
func TestABotsOldAnswersHoldStillWhileItWorks(t *testing.T) {
	said := []backend.ChatItem{
		{ID: "u1", Kind: api.ItemUser, Turn: 1, At: 1000, Text: "one"},
		{ID: "a1", Kind: api.ItemAgent, Turn: 1, At: 2000, Text: "First."},
	}
	u, r := botChatFrames(t, said...)
	// faces is each answer's face, cut from the column left of its head's name.
	faces := func() []*image.RGBA {
		r.frames(5)
		img := renderGrounded(t, r)
		var out []*image.RGBA
		for _, n := range r.nodes() {
			if b := n.Desc.Bounds; n.Desc.Label == "Atlas" && b.Min.Y > 52 {
				side := int(channelFace)
				at := image.Pt(b.Min.X-int(channelMarkColumn), b.Min.Y)
				face := image.NewRGBA(image.Rect(0, 0, side, side))
				draw.Draw(face, face.Bounds(), img, at, draw.Src)
				out = append(out, face)
			}
		}
		return out
	}
	still := faces()
	u.model.chat.history("s1", append(said,
		backend.ChatItem{ID: "u2", Kind: api.ItemUser, Turn: 2, At: 3000, Text: "two"},
		backend.ChatItem{ID: "a2", Kind: api.ItemAgent, Turn: 2, At: 4000, Text: "Second."},
	))
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	// the session reports the turn too, which is what a face would play
	data, err := json.Marshal(api.SessionStatus{ID: "s1", State: statusBusy})
	if err != nil {
		t.Fatal(err)
	}
	if err := u.model.applyStatus(t.Context(), backend.Event{Name: api.SessionStatusEvent.Name, Data: data}); err != nil {
		t.Fatal(err)
	}
	working := faces()
	if len(still) != 1 || len(working) != 2 {
		t.Fatalf("found %d then %d answer faces, want 1 then 2:\n%s", len(still), len(working), r.drawn())
	}
	// sampling a face at 1.5 times moves a few pixels with its height, so the
	// finished one is held against what the working one changes
	stayed, live := unlike(working[0], still[0]), unlike(working[1], still[0])
	if live == 0 {
		t.Error("the answer under way holds the still face")
	}
	if stayed*4 > live {
		t.Errorf("the finished answer's face plays the work under way: %d pixels differ, the live one %d", stayed, live)
	}
}

// unlike is how many pixels of two faces differ.
func unlike(a, b *image.RGBA) int {
	n := 0
	for i := 0; i < len(a.Pix); i += 4 {
		if !slices.Equal(a.Pix[i:i+4], b.Pix[i:i+4]) {
			n++
		}
	}
	return n
}
