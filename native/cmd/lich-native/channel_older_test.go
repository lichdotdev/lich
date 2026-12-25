package main

import (
	"slices"
	"testing"
	"time"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
)

func (f *chatBackend) answerPage(page []api.ChannelMessage) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers = map[string]any{api.ChannelsMessages.Name: page}
}

// holdReads keeps every read of a thread back until the returned func runs.
func (f *chatBackend) holdReads() func() {
	held := make(chan struct{})
	f.mu.Lock()
	defer f.mu.Unlock()
	f.holds = map[string]chan struct{}{api.ChannelsMessages.Name: held}
	return func() { close(held) }
}

func waitThat(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("never happened: %s", what)
		}
	}
}

func threadIDs(u *window, id string) []int64 {
	msgs, _ := u.model.channels.thread(id)
	ids := make([]int64, len(msgs))
	for i, m := range msgs {
		ids[i] = m.ID
	}
	return ids
}

// landed waits out the read in flight and draws what it brought.
func pageLanded(t *testing.T, u *window, r *frameRig) {
	t.Helper()
	waitThat(t, "the read's end", func() bool { return !u.model.channels.olderState("c1").reading })
	r.frames(3)
}

func threadAt(u *window, r *frameRig, row int) {
	u.channels.pane("c1").list.Position = layout.Position{BeforeEnd: true, First: row}
	r.frames(2)
}

func TestScrollingUpReadsAChannelToItsFirstMessage(t *testing.T) {
	for name, row := range map[string]int{"at the very top": 0, "a few rows short of it": 5} {
		t.Run(name, func(t *testing.T) {
			u, r, f := channelFrames(t, spokenLines(201, 100)...)
			r.settle(t)
			if n := f.countCalls(api.ChannelsMessages.Name); n != 0 {
				t.Fatalf("read %d pages at the thread's end", n)
			}
			release := f.holdReads()
			f.answerPage(spokenLines(101, 100))
			threadAt(u, r, row)
			r.frames(10)
			if n := f.countCalls(api.ChannelsMessages.Name); n != 1 {
				t.Fatalf("%d reads at once, want one", n)
			}
			under := r.boundsOf(t, "Line 206")
			release()
			pageLanded(t, u, r)
			if got := r.boundsOf(t, "Line 206"); got != under {
				t.Errorf("the message under the eye moved from %v to %v", under, got)
			}
			if ids := threadIDs(u, "c1"); len(ids) != 200 || ids[0] != 101 {
				t.Fatalf("the thread holds %d messages from %d", len(ids), ids[0])
			}
			f.answerPage(spokenLines(1, 100))
			threadAt(u, r, 0)
			pageLanded(t, u, r)
			f.answerPage([]api.ChannelMessage{})
			threadAt(u, r, 0)
			pageLanded(t, u, r)
			threadAt(u, r, 0)
			if n := f.countCalls(api.ChannelsMessages.Name); n != 3 {
				t.Errorf("%d reads, want none past the first message", n)
			}
			if ids := threadIDs(u, "c1"); len(ids) != 300 || ids[0] != 1 || !slices.IsSorted(ids) {
				t.Errorf("the thread holds %d messages from %d", len(ids), ids[0])
			}
		})
	}
}

func TestAShortOrEmptyChannelReadsNothingOlder(t *testing.T) {
	for name, msgs := range map[string][]api.ChannelMessage{"empty": {}, "short": spokenLines(1, 40)} {
		t.Run(name, func(t *testing.T) {
			u, r, f := channelFrames(t, msgs...)
			r.settle(t)
			threadAt(u, r, 0)
			if n := f.countCalls(api.ChannelsMessages.Name); n != 0 {
				t.Errorf("read %d older pages", n)
			}
		})
	}
}

func TestAMessageArrivingDuringAReadIsKeptOnce(t *testing.T) {
	u, r, f := channelFrames(t, spokenLines(201, 100)...)
	r.settle(t)
	release := f.holdReads()
	f.answerPage(spokenLines(101, 100))
	threadAt(u, r, 0)
	late := bubblePost(301, "", "", "Late", bubbleAt(11, 0))
	late.ChannelID = "c1"
	u.model.channels.add(late)
	release()
	pageLanded(t, u, r)
	if ids := threadIDs(u, "c1"); len(ids) != 201 || ids[200] != 301 || !slices.IsSorted(ids) {
		t.Errorf("the thread holds %d messages, ending in %d", len(ids), ids[len(ids)-1])
	}

	u, r, f = channelFrames(t)
	u.model.channels.threads = nil
	delete(u.channels.loaded, "c1")
	release = f.holdReads()
	f.answerPage(spokenLines(1, 3))
	r.frame()
	for _, id := range []int64{3, 4} {
		m := bubblePost(id, "", "", "Live", bubbleAt(11, 0))
		m.ChannelID = "c1"
		u.model.channels.add(m)
	}
	release()
	waitThat(t, "the first read", func() bool { _, ok := u.model.channels.thread("c1"); return ok })
	if ids := threadIDs(u, "c1"); !slices.Equal(ids, []int64{1, 2, 3, 4}) {
		t.Errorf("the thread holds %v, want 1 to 4 once each", ids)
	}
}

func TestLeavingAChannelDropsItsReadInFlight(t *testing.T) {
	u, r, f := channelFrames(t, spokenLines(201, 100)...)
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch"}, {ID: "c2", ProjectID: "p", Name: "ops"}})
	u.channels.loaded["c2"] = "1"
	r.settle(t)
	release := f.holdReads()
	f.answerPage(spokenLines(101, 100))
	threadAt(u, r, 0)
	u.model.openChannel("c2")
	r.frames(2)
	release()
	f.waitCall(t, api.ChannelsMessages.Name)
	time.Sleep(50 * time.Millisecond)
	if ids := threadIDs(u, "c1"); len(ids) != 100 {
		t.Fatalf("the dropped read landed: %d messages", len(ids))
	}
	u.model.openChannel("c1")
	r.frames(2)
	threadAt(u, r, 0)
	waitThat(t, "a new read", func() bool { return len(threadIDs(u, "c1")) == 200 })
}

func TestAChannelDeletedDuringAReadIsFine(t *testing.T) {
	u, r, f := channelFrames(t, spokenLines(201, 100)...)
	r.settle(t)
	release := f.holdReads()
	f.answerPage(spokenLines(101, 100))
	threadAt(u, r, 0)
	u.model.channels.set("", nil)
	r.frames(2)
	release()
	pageLanded(t, u, r)
}

func TestAFailedOlderPageIsReadAgainAfterScrollingBack(t *testing.T) {
	u, r, f := channelFrames(t, spokenLines(201, 100)...)
	r.settle(t)
	f.fails = map[string]bool{api.ChannelsMessages.Name: true}
	threadAt(u, r, 0)
	pageLanded(t, u, r)
	r.frames(10)
	if n := f.countCalls(api.ChannelsMessages.Name); n != 1 {
		t.Fatalf("read %d times after a failure, want once", n)
	}
	f.fails = nil
	f.answerPage(spokenLines(101, 100))
	threadAt(u, r, 60)
	threadAt(u, r, 0)
	waitThat(t, "the retry", func() bool { return len(threadIDs(u, "c1")) == 200 })
}

func TestAFailedFirstReadIsReadAgainWhenTheChannelIsOpened(t *testing.T) {
	u, r, f := channelFrames(t)
	u.model.channels.threads = nil
	delete(u.channels.loaded, "c1")
	f.fails = map[string]bool{api.ChannelsMessages.Name: true}
	r.frame()
	waitThat(t, "the failure", func() bool {
		u.model.channels.mu.Lock()
		defer u.model.channels.mu.Unlock()
		_, failed := u.model.channels.failed["c1"]
		return failed
	})
	r.frames(10)
	if n := f.countCalls(api.ChannelsMessages.Name); n != 1 {
		t.Fatalf("read %d times after a failure, want once", n)
	}
	f.fails = nil
	f.answerPage(spokenLines(1, 3))
	u.openChannel("c1")
	r.frame()
	waitThat(t, "the retry", func() bool { return len(threadIDs(u, "c1")) == 3 })
}

// The day line and the worked line are the whole thread's, not a page's.
func TestAPageLandingKeepsTheDayAndWorkedLinesRight(t *testing.T) {
	older := spokenLines(1, 100)
	older[99] = bubblePost(100, "atlas", "Atlas", "Done.", bubbleAt(10, 2))
	newer := spokenLines(102, 99)
	newer = append([]api.ChannelMessage{{ID: 101, Kind: api.MessageWorked, Author: "atlas", AuthorLabel: "Atlas", Seconds: 60, At: bubbleAt(10, 2)}}, newer...)
	u, r, f := channelFrames(t, newer...)
	r.settle(t)
	worked := i18n.T("bots.channels.worked", i18n.Args{"name": "Atlas", "duration": "1m"})
	stamp := func(at int64) string { return bubbleStamp(time.Unix(at, 0), time.Time{}, r.now) }
	release := f.holdReads()
	f.answerPage(older)
	threadAt(u, r, 0)
	if r.count(worked) != 1 || r.count(stamp(newer[0].At)) != 1 {
		t.Fatalf("before the page:\n%s", r.drawn())
	}
	release()
	pageLanded(t, u, r)
	threadAt(u, r, 95)
	if r.count(worked) != 0 {
		t.Errorf("the worked line still stands on its own:\n%s", r.drawn())
	}
	if r.count(stamp(newer[0].At)) != 0 {
		t.Errorf("the old first row is still dated:\n%s", r.drawn())
	}
}

func TestReadingBackMarksTheChannelReadOnce(t *testing.T) {
	u, r, f := channelFrames(t, spokenLines(201, 100)...)
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Unread: 3}})
	r.settle(t)
	f.answerPage(spokenLines(101, 100))
	threadAt(u, r, 0)
	pageLanded(t, u, r)
	f.waitCall(t, api.ChannelsMarkRead.Name)
	if n := f.countCalls(api.ChannelsMarkRead.Name); n != 1 {
		t.Errorf("marked read %d times", n)
	}
}

func TestAQuoteOfAMessageNoPageHoldsIsDropped(t *testing.T) {
	msgs := append(spokenLines(100, 40), bubbleReply(140, "Yes.", bubbleAt(11, 0), api.ChannelQuote{ID: 3, Text: "The third"}))
	u, r, f := channelFrames(t, msgs...)
	f.answerPage([]api.ChannelMessage{})
	r.settle(t)
	r.click(t, r.at(t, i18n.T("chat.copy.you")+": The third"))
	pageLanded(t, u, r)
	if !u.model.channels.isLost(3) || len(u.channels.quoted) != 0 {
		t.Errorf("the quote is still sought after the first message")
	}
	if n := f.countCalls(api.ChannelsMessages.Name); n != 1 {
		t.Errorf("read %d pages, want one", n)
	}
}

// The page holding the original can land after the frame took its messages.
func TestAQuoteSurvivesAPageLandingMidFrame(t *testing.T) {
	msgs := append(spokenLines(100, 40), bubbleReply(140, "Yes.", bubbleAt(11, 0), api.ChannelQuote{ID: 3, Text: "The third"}))
	u, r, _ := channelFrames(t, msgs...)
	r.settle(t)
	c, _ := u.model.channels.byID("c1")
	taken, _ := u.model.channels.thread("c1")
	u.channels.quoted["c1"] = 3
	p, ok := u.model.channels.beginOlder("c1", 100)
	if !ok {
		t.Fatal("no read")
	}
	u.model.channels.endOlder("c1", p, spokenLines(1, 20), nil)
	u.goToQuoted(c, u.channels.pane("c1"), taken, bubbleTurns(taken, r.now))
	r.frames(3)
	if u.model.channels.isLost(3) {
		t.Error("the quote is given up as gone, its original loaded")
	}
	if r.count("Line 3") == 0 {
		t.Error("the thread did not go to the original")
	}
}
