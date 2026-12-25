package main

import (
	"encoding/json"
	"image"
	"image/draw"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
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
	hint := i18n.T("chat.composer.botPlaceholder", i18n.Args{"name": "Atlas"})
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
	// Sampled at 1.5 times, the same sprite moves pixels with its height and
	// renderer: how far right it reaches does not, and the sceptre of the
	// working pose reaches past the body.
	idle, old, live := reach(still[0]), reach(working[0]), reach(working[1])
	if live-idle < sceptreReach {
		t.Errorf("the answer under way reaches %d and the still face %d: it holds still", live, idle)
	}
	if old-idle >= sceptreReach {
		t.Errorf("the finished answer reaches %d and the still face %d: it plays the work under way", old, idle)
	}
}

// sceptreReach is the columns the working king adds at 1x, under the 4 it
// measures and over the one sampling moves.
const sceptreReach = 3

// reach is the rightmost column of a face that is not its ground.
func reach(face *image.RGBA) int {
	ground, right := face.RGBAAt(0, 0), 0
	for y := range face.Bounds().Dy() {
		for x := right + 1; x < face.Bounds().Dx(); x++ {
			if face.RGBAAt(x, y) != ground {
				right = x
			}
		}
	}
	return right
}

// Whatever leads an answer stands right under its head, as its text does: the
// face beside them takes no room of its own under a finished turn's fold.
func TestAnAnswersFirstRowStandsUnderItsHead(t *testing.T) {
	call := func(id, name, title, diff string) backend.ChatItem {
		return backend.ChatItem{ID: id, Kind: api.ItemTool, Turn: 1, At: 2000, Tool: &backend.ChatToolCall{Name: name, Title: title, Diff: diff, State: api.ToolDone, Ended: 49000}}
	}
	text := backend.ChatItem{ID: "a1", Kind: api.ItemAgent, Turn: 1, At: 49000, Text: "Two things."}
	const diff = "@@ -0,0 +1 @@\n+one\n"
	worked := i18n.T("bots.channels.workedShort", i18n.Args{"duration": chatElapsed(48_000_000_000)})
	cases := []struct {
		name  string
		items []backend.ChatItem
		// opens is whether the first row is behind the fold.
		opens bool
	}{
		{"text", []backend.ChatItem{call("t0", "Read", "tax.go", ""), text}, false},
		{"a call", []backend.ChatItem{call("t0", "Read", "tax.go", ""), text}, true},
		{"a fold of calls", []backend.ChatItem{call("t0", "Read", "tax.go", ""), call("t1", "Read", "vat.go", ""), text}, true},
		{"a thought", []backend.ChatItem{{ID: "th", Kind: api.ItemThought, Turn: 1, At: 2000, Text: "Hm."}, text}, true},
		{"a file", []backend.ChatItem{call("t0", "Read", "tax.go", ""), call("e0", "Edit", "a.txt", diff)}, false},
		{"files", []backend.ChatItem{call("t0", "Read", "tax.go", ""), call("e0", "Edit", "a.txt", diff), call("e1", "Edit", "b.txt", diff)}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, r := botChatFrames(t, append([]backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, At: 1000, Text: "go"}}, c.items...)...)
			r.settle(t)
			if c.opens {
				r.clickLabel(t, worked)
				r.settle(t)
			}
			// the answer's head, not the chat's own at the top
			var name image.Rectangle
			for _, n := range r.nodes() {
				if b := n.Desc.Bounds; n.Desc.Label == "Atlas" && b.Min.Y > 52 {
					name = b
				}
			}
			if name.Empty() {
				t.Fatalf("no answer head:\n%s", r.drawn())
			}
			// a label's bounds run on downwards, so it is told from the name's
			// top: the name's line, 4, and what a 28-high line has over its
			// words. Under the face it would be past 48.
			if gap := inkUnder(t, r, name.Min); gap > int(ui.Space(10)) {
				t.Errorf("the first row stands %d under the head's top", gap)
			}
		})
	}
}

// A turn that left nothing but its head keeps its face's room: the head's row
// gives it up only to the rows the fold opens under it.
func TestAnAnswerOfAFoldAloneKeepsItsFacesRoom(t *testing.T) {
	u, r := botChatFrames(t,
		backend.ChatItem{ID: "u1", Kind: api.ItemUser, Turn: 1, At: 1000, Text: "go"},
		backend.ChatItem{ID: "t0", Kind: api.ItemTool, Turn: 1, At: 2000, Tool: &backend.ChatToolCall{Name: "Read", Title: "tax.go", State: api.ToolDone, Ended: 49000}},
	)
	head := func() int {
		r.settle(t)
		p := u.chats.pane("s1")
		for key, row := range p.seen {
			if row.kind == chatRowDone {
				return p.heights[key]
			}
		}
		t.Fatalf("no fold head:\n%s", r.drawn())
		return 0
	}
	shut := head()
	r.clickLabel(t, i18n.T("bots.channels.workedShort", i18n.Args{"duration": chatElapsed(48_000_000_000)}))
	if open := head(); shut <= open {
		t.Errorf("the head's row stands %d alone and %d over what it opens", shut, open)
	}
}

// inkUnder is how far below the head at its first thing is drawn in the
// column of the answer's rows.
func inkUnder(t *testing.T, r *frameRig, at image.Point) int {
	t.Helper()
	img := renderGrounded(t, r)
	from := at.Y + int(ui.Space(6))
	ground := img.RGBAAt(at.X, from)
	for y := from; y < img.Bounds().Max.Y; y++ {
		for x := at.X; x < at.X+int(ui.Space(60)); x++ {
			if img.RGBAAt(x, y) != ground {
				return y - at.Y
			}
		}
	}
	return img.Bounds().Max.Y
}
