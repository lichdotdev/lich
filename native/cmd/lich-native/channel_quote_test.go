package main

import (
	"image"
	"strconv"
	"strings"
	"testing"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

func bubbleReply(id int64, text string, at int64, to api.ChannelQuote) api.ChannelMessage {
	m := bubblePost(id, "atlas", "Atlas", text, at)
	m.ReplyTo = &to
	return m
}

// spokenLines is n of the person's messages from id first on, a minute apart.
func spokenLines(first int64, n int) []api.ChannelMessage {
	msgs := make([]api.ChannelMessage, n)
	for i := range msgs {
		id := first + int64(i)
		msgs[i] = bubblePost(id, "", "", "Line "+strconv.FormatInt(id, 10), bubbleAt(10, 0)+id)
	}
	return msgs
}

// A reply draws the message it answers over its text, two lines at most.
func TestAReplyQuotesTheMessageItAnswers(t *testing.T) {
	long := strings.Repeat("the banner keeps the same margins on every side ", 8)
	_, r := bubbleFrames(t,
		bubblePost(1, "forge", "Forge", "Can you look?", bubbleAt(11, 2)),
		bubbleReply(2, "Give it 24 px.", bubbleAt(11, 3), api.ChannelQuote{ID: 1, Author: "forge", AuthorLabel: "Forge", Text: "Can you look?"}),
		bubbleReply(3, "Done.", bubbleAt(11, 4), api.ChannelQuote{ID: 90, AuthorLabel: "", Text: long}),
	)
	r.settle(t)
	short, cut := r.boundsOf(t, "Forge: Can you look?"), r.boundsOf(t, i18n.T("chat.copy.you")+": "+strings.TrimSpace(long))
	if answer := r.boundsOf(t, "Give it 24 px."); short.Max.Y > answer.Min.Y {
		t.Errorf("the quote %v is not over the answer %v", short, answer)
	}
	if cut.Dy() != 2*short.Dy() {
		t.Errorf("a long quote is %d tall, a short one %d: want two lines", cut.Dy(), short.Dy())
	}
	writeShot(t, r, "channel-talk-quote.png")
}

// A click on a quote brings its original into view.
func TestAQuoteGoesToTheOriginal(t *testing.T) {
	msgs := append(spokenLines(1, 60), bubbleReply(61, "Yes.", bubbleAt(11, 0), api.ChannelQuote{ID: 1, Text: "The first"}))
	_, r := bubbleFrames(t, msgs...)
	r.settle(t)
	if r.count("Line 1") > 0 {
		t.Fatalf("the original is already in view:\n%s", r.drawn())
	}
	r.click(t, r.at(t, i18n.T("chat.copy.you")+": The first"))
	r.settle(t)
	if r.count("Line 1") == 0 {
		t.Errorf("the quote did not go to its original:\n%s", r.drawn())
	}
}

// An original older than the page read is loaded, page by page.
func TestAQuoteLoadsOlderPagesToItsOriginal(t *testing.T) {
	msgs := append(spokenLines(100, 40), bubbleReply(140, "Yes.", bubbleAt(11, 0), api.ChannelQuote{ID: 3, Text: "The third"}))
	u, r, f := channelFrames(t, msgs...)
	f.answers = map[string]any{api.ChannelsMessages.Name: spokenLines(1, 20)}
	r.settle(t)
	r.click(t, r.at(t, i18n.T("chat.copy.you")+": The third"))
	if body := f.waitCall(t, api.ChannelsMessages.Name); !strings.Contains(body, `"before":100`) {
		t.Errorf("channels.Messages = %s, want the page before 100", body)
	}
	r.until(t, "the original", func() bool { return r.count("Line 3") > 0 })
	if got, _ := u.model.channels.thread("c1"); len(got) != 61 {
		t.Errorf("the thread holds %d messages, want the older page too", len(got))
	}
}

// A quote whose original is gone still draws, and a click on it reads nothing.
func TestAQuoteOfAGoneMessageDoesNotClick(t *testing.T) {
	msgs := []api.ChannelMessage{
		bubblePost(5, "", "", "Hello.", bubbleAt(11, 0)),
		bubbleReply(9, "Yes.", bubbleAt(11, 1), api.ChannelQuote{ID: 7, Text: "Old words"}),
	}
	_, r, f := channelFrames(t, msgs...)
	r.settle(t)
	r.click(t, r.at(t, i18n.T("chat.copy.you")+": Old words"))
	r.frames(3)
	if n := f.callsOf(api.ChannelsMessages.Name); n != 0 {
		t.Errorf("a gone original read the thread %d times", n)
	}
}

// A member waiting on the person lights its channel's row, its face on the
// rail and the rail's Bots mark, with no line in the thread.
func TestAMemberWaitingOnThePersonLights(t *testing.T) {
	u, r := bubbleFrames(t, bubblePost(1, "atlas", "Atlas", "Do I mention the price?", bubbleAt(11, 2)))
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas", Seat: "atlas-seat", WaitingOnPerson: true},
	}}})
	r.settle(t)
	if r.shows(i18n.T("bots.channels.waiting", i18n.Args{"name": "Atlas"})) {
		t.Errorf("the thread says it in words:\n%s", r.drawn())
	}
	c, _ := u.model.channels.byID("c1")
	if _, sv := u.memberSessions(c.Members[0]); sv.status != statusWaiting {
		t.Errorf("the rail shows %q, want waiting", sv.status)
	}
	u.model.mu.Lock()
	waiting, _ := u.model.channelMembersAt(c)
	u.model.mu.Unlock()
	if waiting == nil {
		t.Error("the channel's row is not lit")
	}
	if _, bots := u.model.listMarks(nil); !bots.waits {
		t.Error("the Bots mark is not lit")
	}
	writeShot(t, r, "channel-talk-waiting.png")
}

// A quote's first line breaks between words, never inside one.
func TestAQuoteBreaksBetweenWords(t *testing.T) {
	body := []rune(strings.Repeat("banner margins everywhere ", 10))
	var cuts []int
	r := newFrameRig(image.Pt(600, 100), nil)
	r.draw = func(gtx C, th *ui.Theme) {
		cuts = cuts[:0]
		for width := 100; width < 400; width += 7 {
			g := gtx
			g.Constraints = layout.Constraints{Max: image.Pt(width, 100)}
			cuts = append(cuts, quoteBreak(g, th, body))
		}
	}
	r.frame()
	for _, cut := range cuts {
		if cut > 0 && cut < len(body) && body[cut-1] != ' ' && body[cut] != ' ' {
			t.Errorf("the line breaks inside a word: %q | %q", string(body[:cut]), string(body[cut:]))
		}
	}
}

// An excerpt as long as the backend cuts one ends in an ellipsis: it is not
// the whole message, however wide the column is.
func TestACutExcerptEndsInAnEllipsis(t *testing.T) {
	cut, whole := strings.Repeat("a", quoteExcerptRunes), strings.Repeat("b", quoteExcerptRunes-1)
	_, r := bubbleFrames(t,
		bubbleReply(2, "One.", bubbleAt(11, 3), api.ChannelQuote{ID: 90, Text: cut}),
		bubbleReply(3, "Two.", bubbleAt(11, 4), api.ChannelQuote{ID: 91, Text: whole}),
	)
	r.settle(t)
	you := i18n.T("chat.copy.you") + ": "
	r.boundsOf(t, you+cut+"…")
	r.boundsOf(t, you+whole)
}
