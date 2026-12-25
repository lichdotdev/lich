package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// about is a comment on a passage reading passage.
func about(passage, text string) *chatComment {
	return &chatComment{chatRemark: remark(passage, text)}
}

func remark(passage, text string) chatRemark {
	return chatRemark{at: markdown.Passage{Text: passage}, text: text}
}

func TestTheMessageSentIsEachPassageQuotedOverItsComment(t *testing.T) {
	const why = "attach the listener first"
	cases := map[string]struct {
		comments []chatRemark
		typed    string
		want     string
	}{
		"no comment":                {nil, "plain", "plain"},
		"nothing at all":            {nil, "", ""},
		"one, alone":                {[]chatRemark{remark(why, "Why?")}, "", "> attach the listener first\n\nWhy?"},
		"two, then the message":     {[]chatRemark{remark("one", "Yes."), remark("two", "No.")}, "Go on.", "> one\n\nYes.\n\n> two\n\nNo.\n\n---\n\nGo on."},
		"lines of one":              {[]chatRemark{remark("first line\n\nthird line", "Why?")}, "", "> first line\n>\n> third line\n\nWhy?"},
		"trailing spaces":           {[]chatRemark{remark("code  ", "x")}, "", "> code\n\nx"},
		"no words, no rule":         {[]chatRemark{remark("one", ""), remark("two", "")}, "Both?", "> one\n\n> two\n\nBoth?"},
		"words in one of them":      {[]chatRemark{remark("one", ""), remark("two", "No.")}, "Go on.", "> one\n\n> two\n\nNo.\n\n---\n\nGo on."},
		"a quote alone":             {[]chatRemark{remark(why, "")}, "", "> attach the listener first"},
		"a list and quoted lines":   {[]chatRemark{remark("one", "- a\n- b\n\n> said before")}, "End.", "> one\n\n- a\n- b\n\n> said before\n\n---\n\nEnd."},
		"a code block":              {[]chatRemark{remark("one", "```go\nx := 1\n```")}, "End.", "> one\n\n```go\nx := 1\n```\n\n---\n\nEnd."},
		"a code block left open":    {[]chatRemark{remark("one", "```go\nx := 1"), remark("two", "No.")}, "", "> one\n\n```go\nx := 1\n```\n\n> two\n\nNo."},
		"one open inside a list":    {[]chatRemark{remark("one", "- a\n  ~~~~\n  ~~~")}, "End.", "> one\n\n- a\n  ~~~~\n  ~~~\n  ~~~~\n\n---\n\nEnd."},
		"backticks inside one line": {[]chatRemark{remark("one", "```x```")}, "End.", "> one\n\n```x```\n\n---\n\nEnd."},
	}
	for name, c := range cases {
		if got := commentedText(c.comments, c.typed); got != c.want {
			t.Errorf("%s: sent %q, want %q", name, got, c.want)
		}
	}
}

// The message that went takes the comments with it, and one handed back to the
// composer brings them back as comments, over those added since.
func TestAMessageHandedBackBringsItsCommentsBack(t *testing.T) {
	p := newChatPane()
	first, second := about("one", "Yes."), about("two", "No.")
	p.comments = []*chatComment{first}
	p.editor.SetText("  and?  ")
	m := p.composed()
	if m.text != "> one\n\nYes.\n\n---\n\nand?" {
		t.Errorf("composed %q", m.text)
	}
	p.clearComposer()
	if len(p.comments) != 0 || !p.composed().empty() {
		t.Errorf("a cleared composer kept %v", p.comments)
	}
	p.comments = []*chatComment{second}
	p.editor.SetText("then")
	p.restore(m)
	if len(p.comments) != 2 || p.comments[0].text != "Yes." || p.comments[1] != second || p.editor.Text() != "and?\n\nthen" {
		t.Errorf("handed back %v and %q, want both comments and both texts", p.comments, p.editor.Text())
	}
}

// selectIn drags over the first line of the text drawn around from, which
// shows Comment over the selection once the press ends.
func selectIn(t *testing.T, r *frameRig, from image.Point, across float32) {
	t.Helper()
	start := textStart(t, r, from)
	r.dragAcross(start, start.Add(f32.Pt(across, 0)))
	r.frame()
}

// answerSpot is a point over the answer selectFrames draws, personSpot one over
// their message.
func answerSpot(t *testing.T, r *frameRig) image.Point {
	return image.Pt(composerBox(t, r).Min.X+48, composerBox(t, r).Min.Y-140)
}

func personSpot(t *testing.T, r *frameRig) image.Point {
	return labelBox(t, r, selectAsk).Min.Add(image.Pt(48, 0))
}

// openBox selects 90px of the text around from, clicks Comment and answers the
// box, drawn.
func openBox(t *testing.T, r *frameRig, p *chatPane, from image.Point) *chatCommentBox {
	t.Helper()
	selectIn(t, r, from, 90)
	// not settled first: a turn running keeps its mark moving
	r.queueClick(r.at(t, i18n.T("chat.comment.add")))
	r.frames(4)
	if p.commentBox == nil || !p.commentBox.placed {
		t.Fatalf("Comment opened no box:\n%s", r.drawn())
	}
	return p.commentBox
}

// write types text in b.
func (b *chatCommentBox) write(r *frameRig, text string) {
	b.editor.SetText(text)
	b.editor.SetCaret(b.editor.Len(), b.editor.Len())
	r.frame()
}

func boxFocused(r *frameRig, p *chatPane) bool {
	return p.commentBox != nil && r.router.Source().Focused(&p.commentBox.editor)
}

// Comment over a selection, in an answer or in the person's message, opens the
// box with the keyboard; until the click Ctrl+C copies the selection, and what
// the box adds stands over the composer's text, which takes the keyboard back.
func TestCommentWritesOnTheSelection(t *testing.T) {
	cases := map[string]struct {
		from func(*testing.T, *frameRig) image.Point
		read string
	}{
		"an answer":            {answerSpot, "Run the bold part and go test ./... before you push"},
		"the person's message": {personSpot, "Can you check app.go before lunch?"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			u, r := selectFrames(t)
			p := u.chats.pane("s1")
			label := i18n.T("chat.comment.add")
			if r.shows(label) {
				t.Fatal("Comment is drawn with nothing selected")
			}
			typeIn(r, p, "in the composer")
			selectIn(t, r, c.from(t, r), 90)
			copied := r.copiedText()
			if len(copied) < 5 || !strings.HasPrefix(c.read, copied) {
				t.Fatalf("Ctrl+C copied %q with Comment shown, want the opening of %q", copied, c.read)
			}
			shot := strings.ReplaceAll(strings.ReplaceAll(name, " ", "-"), "'", "")
			writeShot(t, r, "shot-chat-comment-selection-"+shot+".png")
			r.clickLabel(t, label)
			r.frames(3)
			if !boxFocused(r, p) {
				t.Fatal("the box does not have the keyboard")
			}
			if r.shows(label) {
				t.Error("Comment stayed drawn over its box")
			}
			r.router.Queue(key.EditEvent{Text: "Why?"})
			r.frame()
			writeShot(t, r, "shot-chat-comment-box-"+shot+".png")
			r.press(key.NameReturn)
			if len(p.comments) != 1 || p.comments[0].at.Text != copied || p.comments[0].text != "Why?" {
				t.Fatalf("comments %+v, want Why? on %q", p.comments, copied)
			}
			if p.commentBox != nil || p.editor.Text() != "in the composer" {
				t.Errorf("box %v and composer %q, want the box shut and the text left alone", p.commentBox, p.editor.Text())
			}
			r.frame()
			if !r.router.Source().Focused(&p.editor) {
				t.Error("the composer does not have the keyboard after Enter")
			}
			writeShot(t, r, "shot-chat-comment-composer-"+shot+".png")
		})
	}
}

// Escape lets go of the selection and Comment with it.
func TestEscapeDropsTheSelectionAndComment(t *testing.T) {
	_, r := selectFrames(t)
	selectIn(t, r, personSpot(t, r), 90)
	label := i18n.T("chat.comment.add")
	if !r.shows(label) {
		t.Fatalf("no Comment over the selection:\n%s", r.drawn())
	}
	r.press(key.NameEscape)
	if r.shows(label) {
		t.Error("Comment stayed after Escape")
	}
}

// Enter with no words adds the plain quote, and Ctrl+Enter there sends
// nothing.
func TestAnEmptyBoxAddsAQuoteAndSendsNothing(t *testing.T) {
	u, r := selectFrames(t)
	p := u.chats.pane("s1")
	b := openBox(t, r, p, personSpot(t, r))
	b.write(r, "  ")
	r.pressWith(key.NameReturn, key.ModShortcut)
	if p.commentBox != b || u.model.chat.holding("s1") || b.editor.Text() != "  " {
		t.Fatalf("Ctrl+Enter on an empty box: box %v, holding %v", p.commentBox, u.model.chat.holding("s1"))
	}
	r.press(key.NameReturn)
	if len(p.comments) != 1 || p.comments[0].text != "" {
		t.Errorf("comments %+v, want the plain quote", p.comments)
	}
}

// What was written and not added comes back on the same passage, however the
// box shut, and not on another.
func TestTheBoxKeepsWhatWasNotAdded(t *testing.T) {
	shuts := map[string]func(t *testing.T, r *frameRig){
		"Escape":        func(_ *testing.T, r *frameRig) { r.press(key.NameEscape) },
		"a press aside": func(t *testing.T, r *frameRig) { r.click(t, f32.Pt(6, 500)) },
	}
	for name, shut := range shuts {
		t.Run(name, func(t *testing.T) {
			u, r := selectFrames(t)
			p := u.chats.pane("s1")
			at := personSpot(t, r)
			openBox(t, r, p, at).write(r, "half a thought")
			shut(t, r)
			r.frames(2)
			if p.commentBox != nil || len(p.comments) != 0 {
				t.Fatalf("box %v and comments %v, want neither", p.commentBox, p.comments)
			}
			if got := openBox(t, r, p, answerSpot(t, r)).editor.Text(); got != "" {
				t.Errorf("another passage opened with %q", got)
			}
			r.press(key.NameEscape)
			r.frames(2)
			if got := openBox(t, r, p, at).editor.Text(); got != "half a thought" {
				t.Errorf("the passage opened with %q", got)
			}
			r.press(key.NameReturn)
			if len(p.comments) != 1 || len(p.unadded) != 0 {
				t.Errorf("added %v and kept %v", p.comments, p.unadded)
			}
		})
	}
}

// A click on the mark, or on the comment in the composer, opens the box on it,
// and what it adds replaces the words where they stood.
func TestACommentOpensAgainToEdit(t *testing.T) {
	opens := map[string]func(t *testing.T, r *frameRig, mark f32.Point){
		"the mark":    func(t *testing.T, r *frameRig, mark f32.Point) { r.click(t, mark) },
		"the comment": func(t *testing.T, r *frameRig, _ f32.Point) { r.click(t, r.at(t, "first words")) },
	}
	for name, open := range opens {
		t.Run(name, func(t *testing.T) {
			u, r := selectFrames(t)
			p := u.chats.pane("s1")
			at := personSpot(t, r)
			start := textStart(t, r, at)
			openBox(t, r, p, at).write(r, "first words")
			r.press(key.NameReturn)
			p.comments = append(p.comments, about("another", "after"))
			r.settle(t)
			// the message moved up as the composer grew
			moved := personSpot(t, r).Sub(at)
			open(t, r, start.Add(f32.Pt(float32(moved.X)+30, float32(moved.Y))))
			r.frames(3)
			if !boxFocused(r, p) || p.commentBox.editor.Text() != "first words" {
				t.Fatalf("no box on the comment:\n%s", r.drawn())
			}
			p.commentBox.write(r, "better words")
			r.press(key.NameReturn)
			if len(p.comments) != 2 || p.comments[0].text != "better words" {
				t.Errorf("comments %+v, want the first one reworded in place", p.comments)
			}
		})
	}
}

// A comment's × takes that comment off whole, leaving the others and the text.
func TestACommentsXRemovesItWhole(t *testing.T) {
	u, r := selectFrames(t)
	p := u.chats.pane("s1")
	p.comments = []*chatComment{about("first passage", "one"), about("second passage", "two")}
	typeIn(r, p, "typed")
	r.settle(t)
	x := labelBox(t, r, "first passage")
	r.click(t, r.smallestClickIn(t, image.Rect(x.Max.X, x.Min.Y-8, composerBox(t, r).Max.X, x.Max.Y+8)))
	if len(p.comments) != 1 || p.comments[0].text != "two" {
		t.Fatalf("comments %+v after the first one's ×, want the second alone", p.comments)
	}
	if p.commentBox != nil || p.editor.Text() != "typed" {
		t.Errorf("box %v and text %q", p.commentBox, p.editor.Text())
	}
}

// scroll turns the wheel by dy over the conversation, aside from the box.
func (r *frameRig) scroll(dy float32) {
	r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(40, 100), Scroll: f32.Pt(0, dy)})
	r.frame()
}

// boxWindow is where p's box stands in the window.
func boxWindow(t *testing.T, r *frameRig, p *chatPane) image.Rectangle {
	t.Helper()
	at, ok := r.router.Source().Origin(&p.commentBox.ground)
	if !ok {
		t.Fatal("no box drawn")
	}
	foot, ok := r.router.Source().Origin(&p.commentBox.sendTip)
	if !ok {
		t.Fatal("no arrow drawn")
	}
	return image.Rectangle{Min: at.Round(), Max: image.Pt(at.Round().X+480, foot.Round().Y+28+8)}
}

// The box is 480 wide, opens 3 lines tall, ends 3 over its passage, grows
// upward to 10 lines and no further.
func TestTheBoxGrowsUpwardOverItsPassage(t *testing.T) {
	u, r := selectFrames(t)
	p := u.chats.pane("s1")
	b := openBox(t, r, p, answerSpot(t, r))
	top, _ := r.router.Source().Origin(&b.from)
	for lines, want := range map[int]int{1: 116, 3: 116, 5: 156, 10: 256, 14: 256} {
		b.write(r, strings.Repeat("line\n", lines-1)+"line")
		r.frames(2)
		box := boxWindow(t, r, p)
		if box.Dy() != want || box.Max.Y != top.Round().Y-3 {
			t.Errorf("%d lines: the box is %v, %d tall, want %d ending at %d", lines, box, box.Dy(), want, top.Round().Y-3)
		}
	}
}

// Where it does not fit over the passage, the box opens under it.
func TestTheBoxOpensUnderAPassageAtTheTop(t *testing.T) {
	u, r := selectFrames(t)
	p := u.chats.pane("s1")
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: selectAsk},
		{ID: "a1", Kind: api.ItemAgent, Turn: 1, Text: selectAnswer + strings.Repeat("\n\nAnother paragraph.", 8)}})
	r.settle(t)
	r.scroll(-10_000)
	r.settle(t)
	b := openBox(t, r, p, personSpot(t, r))
	foot, _ := r.router.Source().Origin(&b.to)
	if box := boxWindow(t, r, p); box.Min.Y != foot.Round().Y+3 {
		t.Errorf("the box is %v, want its top at %d, 3 under the passage", box, foot.Round().Y+3)
	}
	writeShot(t, r, "shot-chat-comment-box-under.png")
}

// Pushed in by the pane's right edge, the box stands 8 from the messages'
// scrollbar, itself 8 wide.
func TestTheBoxStandsClearOfTheScrollbar(t *testing.T) {
	u, r := selectFrames(t)
	p := u.chats.pane("s1")
	b := openBox(t, r, p, personSpot(t, r))
	view, _ := r.router.Source().Origin(&p.view)
	if right, edge := boxWindow(t, r, p).Max.X, view.Round().X+b.seen.room.X; right != edge-16 {
		t.Errorf("the box ends at %d, want %d, 8 from the scrollbar of a pane ending at %d", right, edge-16, edge)
	}
}

// The conversation scrolled under the open box takes it along in the same
// frame; with the passage out of sight the box stays in the pane.
func TestTheBoxFollowsItsPassage(t *testing.T) {
	u, r := selectFrames(t)
	p := u.chats.pane("s1")
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: selectAsk},
		{ID: "a1", Kind: api.ItemAgent, Turn: 1, Text: strings.Repeat("Another paragraph.\n\n", 14) + selectAnswer}})
	r.settle(t)
	b := openBox(t, r, p, answerSpot(t, r))
	b.write(r, "kept")
	gap := func() int {
		from, ok := r.router.Source().Origin(&b.from)
		if !ok {
			t.Fatal("the passage is not drawn")
		}
		return boxWindow(t, r, p).Max.Y - from.Round().Y
	}
	before := boxWindow(t, r, p)
	r.scroll(-40)
	if got := gap(); got != -3 || boxWindow(t, r, p) == before {
		t.Errorf("scrolled, the box ends %d from its passage and stands at %v, want -3 and moved from %v", got, boxWindow(t, r, p), before)
	}
	r.scroll(-200)
	r.frames(3)
	if box := boxWindow(t, r, p); box.Min.Y < 0 || box.Max.Y > r.size.Y || b.editor.Text() != "kept" {
		t.Errorf("with its passage gone the box is %v holding %q", box, b.editor.Text())
	}
}

// promptText is the text a ChatPrompt or ChatSteer call carried.
func promptText(t *testing.T, body string) string {
	t.Helper()
	var o []api.ChatPromptOptions
	if err := json.Unmarshal([]byte(body), &o); err != nil || len(o) != 1 {
		t.Fatalf("body %s: %v", body, err)
	}
	return o[0].Text
}

// waitAside leaves the wait for a message to go, real time, to run beside the
// other subtests'. Only the wait: a window draws on one goroutine, so t draws
// nothing more.
func waitAside(t *testing.T) { t.Parallel() }

// The agents a chat runs, by the three ways their messages go: Claude Code,
// Codex, and ACP for the others. Crush has no chat.
var chatKinds = []string{claudeKind, codexKind, opencodeKind, "antigravity", "omp", "cursor", "kiro"}

// kindFrames is session s1 of kind with a turn of its own behind it, running
// another or not.
func kindFrames(t *testing.T, kind string, running bool) (*window, *frameRig, *chatBackend, *chatPane) {
	t.Helper()
	u, r, f := chatFrames(t, api.ViewChat)
	u.model.client = u.client
	u.model.projects[0].Sessions[0].Kind = kind
	u.model.chat.kinds = []string{kind}
	u.model.chat.history("s1", []backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: selectAsk}})
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: running})
	r.frames(4)
	return u, r, f, u.chats.pane("s1")
}

// A message with comments reaches the agent as the same plain text from every
// way a message goes, for each of the chat's providers.
func TestAMessageWithCommentsGoesAsTheSameTextEveryWay(t *testing.T) {
	const want = "> attach the listener first\n\nWhy?\n\n---\n\nDoes that hold on Windows too?"
	type path struct {
		running bool
		method  string
		send    func(u *window, r *frameRig)
	}
	paths := map[string]path{
		"held, then sent": {false, api.ChatPrompt.Name, func(_ *window, r *frameRig) {
			r.press(key.NameReturn)
			r.now = r.now.Add(chatSendHold + time.Second)
			r.frame()
		}},
		"queued, then sent at the turn's end": {true, api.ChatPrompt.Name, func(u *window, r *frameRig) {
			r.press(key.NameReturn)
			u.model.flushQueue(context.Background(), api.ChatTurn{SessionID: "s1", StopReason: "end_turn"})
		}},
		"queued, then sent into the turn": {true, api.ChatSteer.Name, func(_ *window, r *frameRig) {
			r.press(key.NameReturn)
			r.pressWith(key.NameReturn, key.ModShortcut)
		}},
	}
	for _, kind := range chatKinds {
		for name, c := range paths {
			t.Run(kind+"/"+name, func(t *testing.T) {
				u, r, f, p := kindFrames(t, kind, c.running)
				p.comments = []*chatComment{about("attach the listener first", "Why?")}
				typeIn(r, p, "Does that hold on Windows too?")
				c.send(u, r)
				waitAside(t)
				if got := promptText(t, f.waitCall(t, c.method)); got != want {
					t.Errorf("%s sent %q, want %q", c.method, got, want)
				}
				if len(p.comments) != 0 {
					t.Errorf("the composer kept %v after the message went", p.comments)
				}
			})
		}
	}
}

// Ctrl+Enter and the arrow send the box's comment alone, with its passage: the
// comments, the text and the files in the composer stay, and so does the queue.
// It goes into the turn running, or as a message of its own.
func TestTheArrowSendsTheCommentAlone(t *testing.T) {
	sends := map[string]func(t *testing.T, r *frameRig, p *chatPane){
		"Ctrl+Enter": func(_ *testing.T, r *frameRig, _ *chatPane) { r.pressWith(key.NameReturn, key.ModShortcut) },
		"the arrow": func(t *testing.T, r *frameRig, p *chatPane) {
			box := boxWindow(t, r, p)
			r.queueClick(f32.Pt(float32(box.Max.X-8-14), float32(box.Max.Y-8-14)))
			r.frames(2)
		},
	}
	for _, kind := range chatKinds {
		for name, send := range sends {
			for _, running := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/running %v", kind, name, running), func(t *testing.T) {
					u, r, f, p := kindFrames(t, kind, running)
					waiting := about("another passage", "stays")
					p.comments = []*chatComment{waiting}
					p.attached = []backend.Attachment{{Path: "/tmp/a.txt"}}
					typeIn(r, p, "stays too")
					if running {
						u.model.chat.enqueue("s1", chatMessage{text: "queued"})
					}
					r.frames(3)
					b := openBox(t, r, p, personSpot(t, r))
					passage := b.comment.at.Text
					b.write(r, "Why?")
					send(t, r, p)
					waitAside(t)
					method := api.ChatPrompt.Name
					if running {
						method = api.ChatSteer.Name
					}
					body := f.waitCall(t, method)
					if got, want := promptText(t, body), "> "+passage+"\n\nWhy?"; got != want {
						t.Errorf("sent %q, want %q", got, want)
					}
					if strings.Contains(body, "a.txt") {
						t.Errorf("the composer's file went with it: %s", body)
					}
					if p.commentBox != nil || !slices.Equal(p.comments, []*chatComment{waiting}) || p.editor.Text() != "stays too" || len(p.attached) != 1 {
						t.Errorf("the composer holds %v, %q and %v, want all it held", p.comments, p.editor.Text(), p.attached)
					}
					if q := u.model.chat.queued("s1"); running && (len(q) != 1 || q[0].text != "queued") {
						t.Errorf("the queue holds %v, want it as it was", q)
					}
				})
			}
		}
	}
}

// A comment the backend refuses is not lost: into the turn it waits at the
// queue's head, as a refused Send now does, and as a message of its own it is
// back in the composer, a comment still.
func TestARefusedCommentIsKept(t *testing.T) {
	refuse := func(t *testing.T, kind string, running bool) (*window, *frameRig, *chatPane) {
		u, r, f, p := kindFrames(t, kind, running)
		f.fails = map[string]bool{api.ChatPrompt.Name: true, api.ChatSteer.Name: true}
		typeIn(r, p, "typed")
		if running {
			u.model.chat.enqueue("s1", chatMessage{text: "queued"})
		}
		r.frames(3)
		openBox(t, r, p, personSpot(t, r)).write(r, "Why?")
		r.pressWith(key.NameReturn, key.ModShortcut)
		return u, r, p
	}
	// sent together, for one wait: the messages of their own are refused once
	// their hold is over
	type refused struct {
		r *frameRig
		p *chatPane
	}
	alone := map[string]refused{}
	for _, kind := range chatKinds {
		_, r, p := refuse(t, kind, false)
		alone[kind] = refused{r, p}
	}
	for _, kind := range chatKinds {
		t.Run(kind+"/running", func(t *testing.T) {
			u, r, _ := refuse(t, kind, true)
			r.until(t, "the comment in the queue", func() bool { return len(u.model.chat.queued("s1")) == 2 })
			q := u.model.chat.queued("s1")
			if !strings.HasSuffix(q[0].text, "\n\nWhy?") || q[1].text != "queued" || len(q[0].comments) != 1 {
				t.Errorf("the queue holds %+v, want the comment, then what waited", q)
			}
		})
		t.Run(kind+"/alone", func(t *testing.T) {
			r, p := alone[kind].r, alone[kind].p
			r.until(t, "the comment in the composer", func() bool { return len(p.comments) == 1 })
			if p.comments[0].text != "Why?" || p.editor.Text() != "typed" {
				t.Errorf("the composer holds %+v and %q", p.comments[0], p.editor.Text())
			}
		})
	}
}

// Escape takes back a comment still waiting to go, as it takes a message.
func TestEscapeTakesBackACommentJustSent(t *testing.T) {
	u, r, _, p := kindFrames(t, claudeKind, false)
	openBox(t, r, p, personSpot(t, r)).write(r, "Why?")
	r.pressWith(key.NameReturn, key.ModShortcut)
	r.frames(1)
	if !u.model.chat.holding("s1") {
		t.Fatal("the comment is not waiting to go")
	}
	r.press(key.NameEscape)
	if u.model.chat.holding("s1") || len(p.comments) != 1 || p.editor.Text() != "" {
		t.Errorf("holding %v, comments %v, text %q: want the comment back", u.model.chat.holding("s1"), p.comments, p.editor.Text())
	}
}

// Enter on comments alone sends them, though a session waiting on the person
// would open on an empty box.
func TestCommentsAloneAreSentByEnter(t *testing.T) {
	_, r, f, p := kindFrames(t, claudeKind, false)
	p.comments = []*chatComment{about("one", "Yes.")}
	p.openOnEnter = &sessionView{projectID: "p", ID: "s2"}
	r.press(key.NameReturn)
	r.now = r.now.Add(chatSendHold + time.Second)
	r.frame()
	if got := promptText(t, f.waitCall(t, api.ChatPrompt.Name)); got != "> one\n\nYes." {
		t.Errorf("sent %q", got)
	}
}

// A permission that comes while the box is written in does not take its
// keyboard: the digit meant for the comment would answer it.
func TestAPermissionLeavesTheBoxTheKeyboard(t *testing.T) {
	u, r, f := permissionFrames(t)
	p := u.chats.pane("s1")
	p.openComment(about("one", ""))
	r.frames(4)
	if !boxFocused(r, p) {
		t.Fatal("the permission took the keyboard")
	}
	r.press("1")
	r.press(key.NameEscape)
	r.frames(2)
	if f.callsOf(api.ChatAnswer.Name) != 0 || p.commentBox != nil {
		t.Errorf("%d answers and box %v, want the box shut alone", f.callsOf(api.ChatAnswer.Name), p.commentBox)
	}
}

// In a channel the box adds to the composer and sends by posting, alone too; a
// refused post comes back as the comment it was.
func TestAChannelPostsTheCommentAlone(t *testing.T) {
	for _, refused := range []bool{false, true} {
		t.Run(fmt.Sprintf("refused %v", refused), func(t *testing.T) {
			u, r, f := channelFrames(t,
				api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: selectAsk, At: 1},
				api.ChannelMessage{ID: 2, Kind: api.MessagePost, Author: "s1", AuthorLabel: "Atlas", Text: selectAnswer, At: 2})
			f.fails = map[string]bool{"channels.Post": refused}
			p := u.channels.pane("c1")
			r.settle(t)
			b := openBox(t, r, p, personSpot(t, r))
			if !boxFocused(r, p) {
				t.Fatal("the box does not have the keyboard")
			}
			b.write(r, "first")
			r.press(key.NameReturn)
			typeIn(r, p, "typed")
			r.frames(2)
			p.openComment(about("another", ""))
			r.frames(3)
			p.commentBox.write(r, "Why?")
			writeShot(t, r, "shot-channel-comment.png")
			r.pressWith(key.NameReturn, key.ModShortcut)
			if body := f.waitCall(t, "channels.Post"); !strings.Contains(body, `"text":"\u003e another\n\nWhy?"`) && !strings.Contains(body, `"text":"> another\n\nWhy?"`) {
				t.Errorf("posted %s, want the comment alone", body)
			}
			want := 1
			if refused {
				want = 2
				r.until(t, "the comment back", func() bool { return len(p.comments) == want })
			}
			if len(p.comments) != want || p.editor.Text() != "typed" {
				t.Errorf("the composer holds %v and %q", p.comments, p.editor.Text())
			}
		})
	}
}

// Past 240 of height the composer's comments scroll, and its text stays.
func TestTheComposersCommentsScroll(t *testing.T) {
	u, r := selectFrames(t)
	p := u.chats.pane("s1")
	typeIn(r, p, "typed")
	for range 12 {
		p.comments = append(p.comments, about("a passage", "a comment"))
	}
	r.settle(t)
	if h := p.commentList.Position.Length; h <= 240 {
		t.Fatalf("twelve comments are %d tall: this test shows nothing", h)
	}
	if tall := composerBox(t, r).Dy(); tall > 240+120 {
		t.Errorf("the composer is %d tall", tall)
	}
	writeShot(t, r, "shot-chat-comments-scroll.png")
}

// A palette opened from the keyboard over the open box stands alone: the box,
// drawn over all that is there, steps aside, and is back with its words and the
// keyboard once the palette is gone.
func TestTheBoxStepsAsideForThePalette(t *testing.T) {
	places := map[string]func(t *testing.T) (*window, *frameRig, *chatPane, func(gtx C) error){
		"chat": func(t *testing.T) (*window, *frameRig, *chatPane, func(gtx C) error) {
			u, r, _, p := kindFrames(t, claudeKind, false)
			return u, r, p, func(gtx C) error {
				sv, _ := u.model.sessionViewOf("s1")
				band := u.sessionBand(gtx, stageView{active: sv, hasActive: true})
				return u.bandedSession(gtx, sv, band, 0, u.theme.Background, !u.palette.open)
			}
		},
		"channel": func(t *testing.T) (*window, *frameRig, *chatPane, func(gtx C) error) {
			u, r, _ := channelFrames(t, api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: selectAsk, At: 1})
			return u, r, u.channels.pane("c1"), u.channelsIsland
		},
	}
	for name, open := range places {
		t.Run(name, func(t *testing.T) {
			u, r, p, screen := open(t)
			u.palette, u.settings, u.topbar = newCommandPalette(r.invalidate), &settingsScreen{}, &topbar{}
			r.theme.Overlays = new(ui.OverlayCount)
			// as the window's own frame: the palette, then what is under it
			r.draw = func(gtx C, th *ui.Theme) {
				u.theme = th
				th.Overlays.Frame()
				u.root.Layout(gtx, func(gtx C) D {
					u.layoutPalette(gtx, th)
					if err := screen(gtx); err != nil {
						t.Fatal(err)
					}
					return D{Size: gtx.Constraints.Max}
				})
				th.Overlays.Settle(gtx)
			}
			r.frames(3)
			b := openBox(t, r, p, personSpot(t, r))
			b.write(r, "half a thought")
			u.palette.show(nil)
			r.frames(3)
			if _, drawn := r.router.Source().Origin(&b.ground); drawn || !r.router.Source().Focused(&u.palette.query) {
				t.Errorf("under the palette the box is drawn %v, and the palette has the keyboard %v", drawn, r.router.Source().Focused(&u.palette.query))
			}
			r.press(key.NameEscape)
			r.frames(4)
			if _, drawn := r.router.Source().Origin(&b.ground); u.palette.open || !drawn {
				t.Fatalf("after Escape the palette is open %v and the box drawn %v", u.palette.open, drawn)
			}
			if !boxFocused(r, p) || p.commentBox != b || b.editor.Text() != "half a thought" {
				t.Errorf("the box is back with the keyboard %v and %q", boxFocused(r, p), b.editor.Text())
			}
		})
	}
}
