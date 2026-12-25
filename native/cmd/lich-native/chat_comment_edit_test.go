package main

import (
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

// commentPlaces are where a comment is written: the chat of each provider and
// a channel, with the call their message goes in.
func commentPlaces() map[string]func(t *testing.T) (*frameRig, *chatBackend, *chatPane, string) {
	places := map[string]func(t *testing.T) (*frameRig, *chatBackend, *chatPane, string){
		"channel": func(t *testing.T) (*frameRig, *chatBackend, *chatPane, string) {
			u, r, f := channelFrames(t, api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: selectAsk, At: 1})
			return r, f, u.channels.pane("c1"), "channels.Post"
		},
	}
	for _, kind := range chatKinds {
		places[kind] = func(t *testing.T) (*frameRig, *chatBackend, *chatPane, string) {
			_, r, f, p := kindFrames(t, kind, false)
			return r, f, p, api.ChatPrompt.Name
		}
	}
	return places
}

// editing opens the box on p's comment "old words" and writes text over them.
func editing(t *testing.T, r *frameRig, p *chatPane, text string) {
	t.Helper()
	p.comments = []*chatComment{about("a passage", "old words")}
	r.frames(3)
	p.openComment(p.comments[0])
	r.frames(3)
	if !boxFocused(r, p) || p.commentBox.editor.Text() != "old words" {
		t.Fatalf("no box on the comment:\n%s", r.drawn())
	}
	p.commentBox.write(r, text)
}

func clickSend(t *testing.T, r *frameRig, p *chatPane) {
	at, ok := r.router.Source().Origin(&p.sendTip)
	if !ok {
		t.Fatalf("no Send drawn:\n%s", r.drawn())
	}
	r.queueClick(at.Add(f32.Pt(14, 14)))
	r.frames(3)
}

func clickComposer(t *testing.T, r *frameRig) {
	box := composerBox(t, r)
	r.queueClick(f32.Pt(float32(box.Min.X+60), float32(box.Min.Y+8)))
	r.frames(3)
}

func enterInComposer(t *testing.T, r *frameRig, p *chatPane) {
	clickComposer(t, r)
	if p.commentBox != nil {
		t.Fatal("a click in the composer left the box open")
	}
	r.press(key.NameReturn)
}

// The edit of a comment the composer holds goes with the message, however it is
// sent with the box open.
func TestAnEditedCommentGoesWithTheMessage(t *testing.T) {
	sends := map[string]func(t *testing.T, r *frameRig, p *chatPane){
		"a click on Send":            clickSend,
		"a click in the text, Enter": enterInComposer,
		"a click in the text, Ctrl+Enter": func(t *testing.T, r *frameRig, p *chatPane) {
			clickComposer(t, r)
			r.pressWith(key.NameReturn, key.ModShortcut)
			if p.commentBox == nil && len(p.comments) > 0 {
				r.press(key.NameReturn) // a channel sends on Enter alone
			}
		},
		"Send without a press": func(_ *testing.T, r *frameRig, p *chatPane) {
			p.send.Click()
			r.frames(2)
		},
	}
	for place, open := range commentPlaces() {
		for name, send := range sends {
			for edit, want := range map[string]string{"new words": "> a passage\n\nnew words", "  ": "> a passage"} {
				t.Run(place+"/"+name+"/"+edit, func(t *testing.T) {
					t.Parallel()
					r, f, p, method := open(t)
					editing(t, r, p, edit)
					send(t, r, p)
					r.now = r.now.Add(chatSendHold + time.Second)
					r.frame()
					if got := promptText(t, f.waitCall(t, method)); got != want {
						t.Errorf("sent %q, want %q", got, want)
					}
					if len(p.comments)+len(p.unadded) != 0 || p.commentBox != nil {
						t.Errorf("kept %v, %d never added and the box open %v after the message went", p.remarks(), len(p.unadded), p.commentBox != nil)
					}
				})
			}
		}
	}
}

// Escape leaves the comment as it was: that is what goes, and what was typed
// comes back when the passage is commented again, before or after.
func TestEscapeKeepsAnEditOutOfTheMessage(t *testing.T) {
	for place, open := range commentPlaces() {
		t.Run(place, func(t *testing.T) {
			t.Parallel()
			r, f, p, method := open(t)
			editing(t, r, p, "new words")
			at := p.comments[0].at
			r.press(key.NameEscape)
			r.frames(2)
			if p.commentBox != nil || p.comments[0].text != "old words" {
				t.Fatalf("box %v on %+v, want it shut and the words as they were", p.commentBox, p.comments[0])
			}
			p.commentOn(at)
			if got := p.commentBox.editor.Text(); got != "new words" {
				t.Errorf("the comment opened again with %q", got)
			}
			r.frames(3)
			r.press(key.NameEscape)
			r.frames(2)
			clickSend(t, r, p)
			r.now = r.now.Add(chatSendHold + time.Second)
			r.frame()
			if got, want := promptText(t, f.waitCall(t, method)), "> a passage\n\nold words"; got != want {
				t.Errorf("sent %q, want %q", got, want)
			}
			p.commentOn(at)
			if got := p.commentBox.editor.Text(); got != "new words" {
				t.Errorf("after the message went the passage opened with %q", got)
			}
		})
	}
}

// A comment never added stays out of the message sent over its box, and its
// words wait for the passage.
func TestANewCommentStaysOutOfTheMessage(t *testing.T) {
	for place, open := range commentPlaces() {
		for name, send := range map[string]func(t *testing.T, r *frameRig, p *chatPane){"a click on Send": clickSend, "a click in the text, Enter": enterInComposer} {
			t.Run(place+"/"+name, func(t *testing.T) {
				t.Parallel()
				r, f, p, method := open(t)
				typeIn(r, p, "typed")
				r.frames(3)
				b := openBox(t, r, p, personSpot(t, r))
				at := b.comment.at
				b.write(r, "half a thought")
				send(t, r, p)
				r.now = r.now.Add(chatSendHold + time.Second)
				r.frame()
				if got := promptText(t, f.waitCall(t, method)); got != "typed" {
					t.Errorf("sent %q, want the text alone", got)
				}
				p.commentOn(at)
				if got := p.commentBox.editor.Text(); got != "half a thought" {
					t.Errorf("the passage opened with %q", got)
				}
			})
		}
	}
}

// ↑ through what was sent, a click on another comment and a refused command
// put before the draft change what the composer shows, not the edit under way.
func TestTheComposerChangedUnderAnEditKeepsIt(t *testing.T) {
	changes := map[string]func(t *testing.T, r *frameRig, p *chatPane){
		"up the history": func(t *testing.T, r *frameRig, p *chatPane) {
			clickComposer(t, r)
			r.press(key.NameUpArrow)
			if p.editor.Text() != selectAsk {
				t.Fatalf("up shows %q, want the message sent", p.editor.Text())
			}
		},
		"another comment opened": func(_ *testing.T, r *frameRig, p *chatPane) {
			p.commentOn(about("another passage", "").at)
			p.shutComment()
			r.frames(2)
		},
		"a command handed back": func(_ *testing.T, r *frameRig, p *chatPane) {
			p.restore(chatMessage{text: "!ls"})
			if len(p.comments) != 0 {
				panic("the command did not come alone")
			}
			p.editor.SetText("")
			r.frames(2)
		},
	}
	for place, open := range commentPlaces() {
		for name, change := range changes {
			t.Run(place+"/"+name, func(t *testing.T) {
				t.Parallel()
				r, _, p, _ := open(t)
				editing(t, r, p, "new words")
				change(t, r, p)
				if len(p.comments) != 1 || p.comments[0].text != "new words" {
					t.Errorf("the composer holds %+v, want the comment edited", p.remarks())
				}
			})
		}
	}
}

// The box open on an edit is there, words and all, when the person comes back
// from the session a click opened, which draws nothing more of the first one.
func TestAnEditWaitsForItsSession(t *testing.T) {
	u, r, _, p := kindFrames(t, claudeKind, false)
	u.model.projects[0].Sessions = append(u.model.projects[0].Sessions, api.Session{ID: "s2", Label: "Other", Kind: claudeKind, View: api.ViewChat})
	u.model.chat.history("s2", nil)
	shown := "s1"
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			sv, _ := u.model.sessionViewOf(shown)
			if err := u.bandedSession(gtx, sv, u.sessionBand(gtx, stageView{active: sv, hasActive: true}), 0, th.Background, true); err != nil {
				t.Fatal(err)
			}
			return D{Size: gtx.Constraints.Max}
		})
	}
	editing(t, r, p, "new words")
	r.queueClick(f32.Pt(6, 500))
	shown = "s2"
	r.frames(3)
	if other := u.chats.pane("s2"); other == p || other.commentBox != nil {
		t.Fatalf("the other session holds the box %v", other.commentBox)
	}
	shown = "s1"
	r.frames(3)
	if !boxFocused(r, p) || p.commentBox.editor.Text() != "new words" {
		t.Errorf("back on the session the box is %v", p.commentBox)
	}
}
