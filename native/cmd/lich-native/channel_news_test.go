package main

import (
	"strconv"
	"strings"
	"testing"

	"gioui.org/io/key"
	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
)

// newsThread is n messages of a member from id first, each new to a person who
// read up to a smaller one.
func newsThread(first int64, n int) []api.ChannelMessage {
	msgs := make([]api.ChannelMessage, n)
	for i := range msgs {
		id := first + int64(i)
		msgs[i] = bubblePost(id, "s1", "Atlas", "Line "+strconv.FormatInt(id, 10), bubbleAt(10, 0)+id)
	}
	return msgs
}

// newsFrames is channel c1 on screen with msgs, the person having read up to
// read with unread messages past it.
func newsFrames(t *testing.T, read int64, unread int, msgs ...api.ChannelMessage) (*window, *frameRig, *chatBackend) {
	t.Helper()
	u, r, f := channelFrames(t, msgs...)
	heardChannel(u, read, unread)
	return u, r, f
}

func heardChannel(u *window, read int64, unread int) {
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Unread: unread, PersonRead: read,
		Members: []api.ChannelMember{{SessionID: "s1", Label: "Atlas"}}}})
}

func seesLine(r *frameRig) bool { return r.shows(i18n.T("bots.channels.newSince")) }

func atEnd(u *window) bool { return !u.channels.pane("c1").list.Position.BeforeEnd }

func TestAChannelOpensAtTheFirstMessageNotRead(t *testing.T) {
	u, r, f := newsFrames(t, 110, 30, newsThread(101, 40)...)
	r.settle(t)
	line := r.boundsOf(t, i18n.T("bots.channels.newSince"))
	read, unread := r.boundsOf(t, "Line 110"), r.boundsOf(t, "Line 111")
	if !(read.Max.Y <= line.Min.Y && line.Min.Y < unread.Min.Y) {
		t.Errorf("the line at %v is not between %v and %v", line, read, unread)
	}
	if read.Min.Y < 0 || atEnd(u) || !r.shows(i18n.T("chat.view.latest")) {
		t.Errorf("not opened at the line:\n%s", r.drawn())
	}
	f.waitCall(t, api.ChannelsMarkRead.Name)
	if got := f.bodiesOf(api.ChannelsMarkRead.Name); len(got) != 1 || !strings.Contains(got[0], `"upTo":140`) {
		t.Errorf("marked %v, want up to the last message shown", got)
	}
	// marking read keeps where the line stood, and what arrives does not move it
	heardChannel(u, 140, 0)
	u.model.channels.add(newsThread(141, 1)[0])
	heardChannel(u, 140, 1)
	r.settle(t)
	if after := r.boundsOf(t, i18n.T("bots.channels.newSince")); after != line {
		t.Errorf("the line moved from %v to %v", line, after)
	}
}

func TestAFewNewMessagesOpenAtTheEnd(t *testing.T) {
	u, r, _ := newsFrames(t, 138, 2, newsThread(101, 40)...)
	r.settle(t)
	if !atEnd(u) || !seesLine(r) {
		t.Errorf("want the end with the line in sight:\n%s", r.drawn())
	}
}

func TestNotesAloneMakeNoLine(t *testing.T) {
	notes := newsThread(101, 3)
	notes[0].Kind, notes[1].Kind, notes[2].Author = api.MessageJoined, api.MessageWorked, ""
	_, r, _ := newsFrames(t, 100, 1, notes...)
	r.settle(t)
	if seesLine(r) {
		t.Errorf("a line over notes and the person's own words:\n%s", r.drawn())
	}
}

func TestTheLineGoesOnLeavingAndOnSending(t *testing.T) {
	for name, leave := range map[string]func(*window, *frameRig){
		"leaving": func(u *window, r *frameRig) {
			u.model.closeServices()
			u.leaveNews()
			u.model.openChannel("c1")
		},
		"a screen of the rail": func(u *window, r *frameRig) {
			u.usageView.open = true
			u.leaveNews()
			u.usageView.open = false
		},
		"sending": func(u *window, r *frameRig) {
			p := u.channels.pane("c1")
			r.router.Source().Execute(key.FocusCmd{Tag: &p.editor})
			r.frame()
			typeIn(r, p, "on it")
			r.press(key.NameReturn)
		},
	} {
		t.Run(name, func(t *testing.T) {
			u, r, _ := newsFrames(t, 138, 2, newsThread(101, 40)...)
			u.settings, u.extension, u.usageView = new(settingsScreen), new(extensionScreen), new(usageScreen)
			r.settle(t)
			heardChannel(u, 140, 0)
			leave(u, r)
			r.settle(t)
			if seesLine(r) {
				t.Errorf("the line is still there:\n%s", r.drawn())
			}
		})
	}
}

func TestAFarLineIsReadBackToBehindASkeleton(t *testing.T) {
	u, r, f := channelFrames(t, newsThread(301, 100)...)
	release := f.holdReads()
	f.answerPage(newsThread(201, 100))
	heardChannel(u, 250, 150)
	r.frames(3)
	if r.shows("Line 400") || !r.shows(i18n.T("chat.view.latest")) || f.countCalls(api.ChannelsMarkRead.Name) != 0 {
		t.Fatalf("want a skeleton with Latest and nothing marked:\n%s", r.drawn())
	}
	release()
	pageLanded(t, u, r)
	r.settle(t)
	if !seesLine(r) || !r.shows("Line 251") || atEnd(u) {
		t.Errorf("not opened at the line:\n%s", r.drawn())
	}
}

func TestAFarLineTakesSeveralPages(t *testing.T) {
	u, r, f := channelFrames(t, newsThread(301, 100)...)
	f.answerPage(newsThread(201, 100))
	heardChannel(u, 150, 250)
	r.frames(1)
	waitThat(t, "the first page", func() bool { r.frames(1); ids := threadIDs(u, "c1"); return ids[0] == 201 })
	f.answerPage(newsThread(101, 100))
	waitThat(t, "the line", func() bool { r.frames(1); return seesLine(r) })
	if !r.shows("Line 151") {
		t.Errorf("not opened at the line:\n%s", r.drawn())
	}
}

func TestLatestGivesUpTheReadBackToTheLine(t *testing.T) {
	u, r, f := channelFrames(t, newsThread(301, 100)...)
	release := f.holdReads()
	defer release()
	heardChannel(u, 150, 250)
	r.frames(3)
	r.click(t, r.at(t, i18n.T("chat.view.latest")))
	r.frames(3)
	if !r.shows("Line 400") || !atEnd(u) || seesLine(r) {
		t.Errorf("want the thread's end, no line:\n%s", r.drawn())
	}
}

func TestAWindowBehindAnotherMarksNothingAndOffersTheLine(t *testing.T) {
	u, r, f := newsFrames(t, 120, 0, newsThread(101, 20)...)
	r.settle(t)
	u.model.focused = false
	for _, m := range newsThread(121, 30) {
		u.model.channels.add(m)
	}
	heardChannel(u, 120, 30)
	r.settle(t)
	if n := f.countCalls(api.ChannelsMarkRead.Name); n != 0 {
		t.Fatalf("marked %d times behind another window", n)
	}
	before := u.channels.pane("c1").list.Position
	u.model.focused = true
	r.settle(t)
	if after := u.channels.pane("c1").list.Position; after.First != before.First || !atEnd(u) {
		t.Errorf("coming back scrolled from %+v to %+v", before, after)
	}
	f.waitCall(t, api.ChannelsMarkRead.Name)
	count := i18n.T("bots.channels.newCount", i18n.Args{"count": 30})
	r.click(t, r.at(t, count))
	r.settle(t)
	if !seesLine(r) || !r.shows("Line 121") || r.shows(count) {
		t.Errorf("the pill did not go to the line:\n%s", r.drawn())
	}
}

// awayFor has n messages from id first reach the channel while the window is
// behind another one, then brings it back and lands the mark.
func awayFor(u *window, r *frameRig, t *testing.T, first int64, n int) {
	t.Helper()
	u.model.focused = false
	for _, m := range newsThread(first, n) {
		u.model.channels.add(m)
	}
	heardChannel(u, first-1, n)
	r.settle(t)
	u.model.focused = true
	r.settle(t)
	heardChannel(u, first+int64(n)-1, 0)
	r.settle(t)
}

func newCount(n int) string { return i18n.T("bots.channels.newCount", i18n.Args{"count": n}) }

func TestANewAbsenceMovesALineAlreadySeen(t *testing.T) {
	u, r, _ := newsFrames(t, 120, 0, newsThread(101, 20)...)
	r.settle(t)
	awayFor(u, r, t, 121, 30)
	r.click(t, r.at(t, newCount(30)))
	r.settle(t)
	r.click(t, r.at(t, i18n.T("chat.view.latest")))
	r.settle(t)
	awayFor(u, r, t, 151, 30)
	if !r.shows(newCount(30)) {
		t.Fatalf("want the second absence's own count:\n%s", r.drawn())
	}
	r.click(t, r.at(t, newCount(30)))
	r.settle(t)
	line := r.boundsOf(t, i18n.T("bots.channels.newSince"))
	read, unread := r.boundsOf(t, "Line 150"), r.boundsOf(t, "Line 151")
	if !(read.Max.Y <= line.Min.Y && line.Min.Y < unread.Min.Y) {
		t.Errorf("the line at %v is not between %v and %v", line, read, unread)
	}
}

func TestALineNotReachedStaysAndTheCountAddsUp(t *testing.T) {
	u, r, _ := newsFrames(t, 120, 0, newsThread(101, 20)...)
	r.settle(t)
	awayFor(u, r, t, 121, 30)
	awayFor(u, r, t, 151, 2)
	if !r.shows(newCount(32)) {
		t.Fatalf("want both absences counted:\n%s", r.drawn())
	}
	r.click(t, r.at(t, newCount(32)))
	r.settle(t)
	if !seesLine(r) || !r.shows("Line 121") {
		t.Errorf("the line moved:\n%s", r.drawn())
	}
}

func TestWhatArrivesWhileWatchedDoesNotMoveTheLine(t *testing.T) {
	u, r, _ := newsFrames(t, 138, 2, newsThread(101, 40)...)
	r.settle(t)
	line := r.boundsOf(t, i18n.T("bots.channels.newSince"))
	read := r.boundsOf(t, "Line 138")
	heardChannel(u, 140, 0)
	u.model.channels.add(newsThread(141, 1)[0])
	heardChannel(u, 140, 1)
	r.settle(t)
	// the list follows its end, so the line is measured against its neighbour
	if got := r.boundsOf(t, i18n.T("bots.channels.newSince")).Min.Y - r.boundsOf(t, "Line 138").Min.Y; got != line.Min.Y-read.Min.Y {
		t.Errorf("the line moved against the message over it: %d", got)
	}
}

func TestNothingPastWhatWasReadMakesNoLine(t *testing.T) {
	worked := newsThread(122, 1)[0]
	worked.Kind = api.MessageWorked
	for name, lands := range map[string][]api.ChannelMessage{"nothing": nil, "a worked line": {worked}} {
		t.Run(name, func(t *testing.T) {
			u, r, _ := newsFrames(t, 120, 0, newsThread(101, 20)...)
			r.settle(t)
			u.model.channels.add(newsThread(121, 1)[0])
			heardChannel(u, 120, 1)
			r.frames(2)
			// the focus goes before the mark is back
			u.model.focused = false
			for _, m := range lands {
				u.model.channels.add(m)
			}
			r.frames(2)
			u.model.focused = true
			heardChannel(u, 121, 0)
			r.frames(2)
			u.model.channels.add(newsThread(123, 1)[0])
			heardChannel(u, 121, 1)
			r.settle(t)
			if seesLine(r) {
				t.Errorf("a line over a message read live:\n%s", r.drawn())
			}
		})
	}
}
