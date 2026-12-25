package bots

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func (r *rig) reply(t *testing.T, seat string, to int64, text string) {
	t.Helper()
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: seat, Channel: "launch", Text: text, ReplyTo: to}); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) lastLine(t *testing.T, c api.Channel) api.ChannelMessage {
	t.Helper()
	msgs := r.thread(t, c)
	return msgs[len(msgs)-1]
}

func id(n int64) string { return strconv.FormatInt(n, 10) }

// A reply wakes the member it answers as an @ would, carries lich's own quote
// of the stored original on the event and the page alike, and reads as a reply
// to who is woken with it.
func TestReplyAddressesTheMemberItAnswers(t *testing.T) {
	for _, kind := range providerKinds() {
		t.Run(kind, func(t *testing.T) {
			r, c := waitRig(t, kind)
			ada, linus := r.seatOf(t, c, "ada"), r.seatOf(t, c, "linus")
			r.say(t, ada, "the build\nbroke on main")
			asked := r.lastLine(t, c)
			r.reply(t, linus, asked.ID, "it was the cache")
			want := api.ChannelQuote{ID: asked.ID, Author: "ada", AuthorLabel: "ada", Text: "the build broke on main"}
			got := r.lastLine(t, c)
			if got.ReplyTo == nil || *got.ReplyTo != want {
				t.Fatalf("page quote %+v, want %+v", got.ReplyTo, want)
			}
			r.f.mu.Lock()
			sent := r.f.message
			r.f.mu.Unlock()
			if sent.ID != got.ID || sent.ReplyTo == nil || *sent.ReplyTo != want {
				t.Fatalf("event %+v, want the page's quote", sent)
			}
			r.wokeWith(t, c, "ada", `<message id="`+id(got.ID)+`" reply-to="`+id(asked.ID)+`">linus: it was the cache</message>`)
			if text := r.f.sent(ada); !strings.Contains(text[len(text)-1], `topic="channel-task"`) {
				t.Fatalf("ada was not woken as addressed:\n%s", text[len(text)-1])
			}
		})
	}
}

// A reply to the person or to the poster's own message wakes nobody, and the
// poster reads it as a reply in channel_read.
func TestReplyToThePersonOrYourselfWakesNobody(t *testing.T) {
	r, c := waitRig(t, "claude")
	r.post(t, c, "status?")
	asked := r.lastLine(t, c)
	r.settle(t, c)
	ada, linus := r.seatOf(t, c, "ada"), r.seatOf(t, c, "linus")
	r.say(t, ada, "green")
	mine := r.lastLine(t, c)
	for _, to := range []int64{asked.ID, mine.ID} {
		r.reply(t, ada, to, "and deployed")
		if r.inFlight(c, "ada") || r.inFlight(c, "linus") {
			t.Fatalf("a reply to %d woke a member", to)
		}
	}
	msgs, err := r.Read(t.Context(), api.ChannelReadOptions{From: linus, Channel: "launch"})
	if err != nil {
		t.Fatal(err)
	}
	if last := msgs[len(msgs)-1]; last.ReplyTo == nil || last.ReplyTo.ID != mine.ID {
		t.Fatalf("channel_read lost the reply: %+v", last)
	}
}

// A file with no words is quoted by its name, and the original of a member
// gone from the channel is still quoted by the name it had.
func TestQuoteOfAMemberThatLeft(t *testing.T) {
	r, c := channelRig(t, "")
	linus := r.seatOf(t, c, "linus")
	r.say(t, linus, "the mockup is ready")
	asked := r.lastLine(t, c)
	if _, err := r.EditChannelMembers(t.Context(), api.EditChannelMembersOptions{ID: c.ID, Remove: []string{"linus"}}); err != nil {
		t.Fatal(err)
	}
	r.reply(t, r.seatOf(t, c, "ada"), asked.ID, "thanks, merged")
	if q := r.lastLine(t, c).ReplyTo; q == nil || q.AuthorLabel != "linus" || q.Text != "the mockup is ready" {
		t.Fatalf("quote %+v", q)
	}
}

// Replies count against the cap agents' posts have per request.
func TestRepliesStopAtTheAgentCap(t *testing.T) {
	r, c := waitRig(t, "claude")
	ada := r.seatOf(t, c, "ada")
	r.say(t, ada, "@linus ping 0")
	for i := 1; i <= maxAgentPosts; i++ {
		// A reply continues the request of the wake it answers: one sent before
		// that wake lands starts a request, and a count, of its own.
		seat := r.wokeWith(t, c, []string{"ada", "linus"}[i%2], fmt.Sprintf("ping %d", i-1))
		r.reply(t, seat, r.lastPost(t, c).ID, fmt.Sprintf("ping %d", i))
		r.turn(seat, "", stateDone)
	}
	if n := r.paused(t, c); n != 1 {
		t.Fatalf("%d paused lines, want the chain stopped once", n)
	}
}

func (r *rig) lastPost(t *testing.T, c api.Channel) api.ChannelMessage {
	t.Helper()
	msgs := r.thread(t, c)
	for _, msg := range slices.Backward(msgs) {
		if msg.Kind == api.MessagePost {
			return msg
		}
	}
	t.Fatal("no post")
	return api.ChannelMessage{}
}

// Only a post or a handoff of this channel can be answered.
func TestReplyRefusesWhatIsNoMessageOfTheChannel(t *testing.T) {
	r, c := channelRig(t, "")
	ada := r.seatOf(t, c, "ada")
	other, err := r.SaveChannel(t.Context(), api.SaveChannelOptions{ProjectID: "p1", Name: "design", Members: []string{"linus"}})
	if err != nil {
		t.Fatal(err)
	}
	r.post(t, other, "elsewhere")
	elsewhere := r.lastLine(t, other)
	if _, err := r.EditChannelMembers(t.Context(), api.EditChannelMembersOptions{ID: c.ID, Remove: []string{"grace"}}); err != nil {
		t.Fatal(err)
	}
	left := r.lastLine(t, c)
	before := len(r.thread(t, c))
	for _, to := range []int64{elsewhere.ID, left.ID, 9999, -1} {
		_, err := r.Send(t.Context(), api.ChannelSendOptions{From: ada, Channel: "launch", Text: "yes", ReplyTo: to})
		if err == nil || !strings.Contains(err.Error(), ToolChannelPost) {
			t.Errorf("reply to %d: %v, want a refusal that says what to do", to, err)
		}
	}
	if len(r.thread(t, c)) != before {
		t.Fatal("a refused reply was posted")
	}
}

// The <message> lines of a wake carry the id channel_reply takes, so a task
// handed on can be answered too.
func TestWakeLinesCarryTheIDs(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "the login fails")
	n := r.lastLine(t, c).ID
	seat := r.wokeWith(t, c, "ada", `<message id="`+id(n)+`">the person: the login fails</message>`)
	if brief := r.f.sent(seat)[0]; !strings.Contains(brief, ToolChannelReply+" only to ask") || strings.Contains(brief, "somewhere else") {
		t.Fatalf("the seat's brief:\n%s", brief)
	}
}

func (r *rig) waitingOnPerson(t *testing.T, c api.Channel, member string) (listed, told bool) {
	t.Helper()
	pick := func(chans []api.Channel) bool {
		for _, got := range chans {
			for _, m := range got.Members {
				if got.ID == c.ID && m.SessionID == member {
					return m.WaitingOnPerson
				}
			}
		}
		return false
	}
	chans, err := r.ChannelList(t.Context(), api.None{})
	if err != nil {
		t.Fatal(err)
	}
	r.f.mu.Lock()
	defer r.f.mu.Unlock()
	return pick(chans), pick(r.f.channels)
}

// A wait on the person reaches the window when it starts and when it ends:
// the person posts, or the member posts without it.
func TestWaitOnThePersonReachesTheWindow(t *testing.T) {
	ends := map[string]func(t *testing.T, r *rig, c api.Channel, ada string){
		"the person posts": func(t *testing.T, r *rig, c api.Channel, _ string) { r.post(t, c, "go ahead") },
		"it posts again":   func(t *testing.T, r *rig, _ api.Channel, ada string) { r.say(t, ada, "never mind") },
	}
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			r, c := waitRig(t, "claude")
			ada := r.seatOf(t, c, "ada")
			r.sayWaiting(t, ada, "need your ok", WaitPerson)
			if listed, told := r.waitingOnPerson(t, c, "ada"); !listed || !told {
				t.Fatalf("waiting listed %v, told %v; want both", listed, told)
			}
			end(t, r, c, ada)
			if listed, told := r.waitingOnPerson(t, c, "ada"); listed || told {
				t.Fatalf("after the end listed %v, told %v; want neither", listed, told)
			}
		})
	}
}

// lit fails unless ada's wait on the person still shows and another interval
// wakes nobody for it.
func (r *rig) staysLitAndQuiet(t *testing.T, c api.Channel, ada string) {
	t.Helper()
	before := len(r.f.sent(ada))
	for range followUpLimit + 2 {
		r.advance(followUpAfter)
		if r.inFlight(c, "ada") || len(r.f.sent(ada)) != before {
			t.Fatal("a wait past its chases woke its member again")
		}
	}
	if listed, told := r.waitingOnPerson(t, c, "ada"); !listed || !told {
		t.Fatalf("listed %v, told %v; want the wait kept", listed, told)
	}
}

// A wait on the person lasts until the person answers: the chases stop, the
// wait stays, and the answer still wakes the member as addressed.
func TestWaitOnThePersonOutlastsItsChases(t *testing.T) {
	spent := map[string]func(t *testing.T, r *rig, c api.Channel, ada string){
		"chased out": func(t *testing.T, r *rig, c api.Channel, ada string) {
			for range followUpLimit {
				before := len(r.f.sent(ada))
				r.advance(followUpAfter)
				eventually(t, "ada chased", func() bool { return len(r.f.sent(ada)) > before })
				r.settle(t, c)
			}
		},
		"past the agent cap": func(_ *testing.T, r *rig, c api.Channel, _ string) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.agentPosts[r.waits[wakeKey(c.ID, "ada")].root] = maxAgentPosts + 1
		},
	}
	for name, spend := range spent {
		t.Run(name, func(t *testing.T) {
			r, c := waitRig(t, "claude")
			ada := r.seatOf(t, c, "ada")
			r.sayWaiting(t, ada, "need your ok", WaitPerson)
			spend(t, r, c, ada)
			r.staysLitAndQuiet(t, c, ada)
			r.post(t, c, "go ahead")
			r.wokeWith(t, c, "ada", "go ahead")
			if sent := r.f.sent(ada); !strings.Contains(sent[len(sent)-1], `topic="channel-task"`) {
				t.Fatalf("ada was not woken as addressed:\n%s", sent[len(sent)-1])
			}
			if listed, told := r.waitingOnPerson(t, c, "ada"); listed || told {
				t.Fatalf("after the answer listed %v, told %v", listed, told)
			}
		})
	}
}

// The quote runs well past what the window draws of it, two lines it ends with
// its own ellipsis, and past the sidebar's cut.
func TestQuoteOutrunsTwoDrawnLines(t *testing.T) {
	r, c := waitRig(t, "claude")
	ada := r.seatOf(t, c, "ada")
	r.say(t, ada, strings.Repeat("é", 900))
	asked := r.lastLine(t, c)
	r.reply(t, ada, asked.ID, "and more")
	page := r.lastLine(t, c).ReplyTo
	r.f.mu.Lock()
	sent := r.f.message.ReplyTo
	r.f.mu.Unlock()
	if want := strings.Repeat("é", 400); page.Text != want || sent.Text != want {
		t.Fatalf("quote of %d runes on the page, %d on the event; want 400", len([]rune(page.Text)), len([]rune(sent.Text)))
	}
}

// A wait on a member is not a wait on the person.
func TestWaitOnAMemberLightsNothing(t *testing.T) {
	r, c := waitRig(t, "claude")
	r.sayWaiting(t, r.seatOf(t, c, "ada"), "look at this", "linus")
	if listed, told := r.waitingOnPerson(t, c, "ada"); listed || told {
		t.Fatalf("listed %v, told %v", listed, told)
	}
}

// A member that leaves takes its wait with it: back in, it waits on nothing.
func TestLeavingEndsTheWaitOnThePerson(t *testing.T) {
	r, c := waitRig(t, "claude")
	r.sayWaiting(t, r.seatOf(t, c, "ada"), "need your ok", WaitPerson)
	for _, o := range []api.EditChannelMembersOptions{{ID: c.ID, Remove: []string{"ada"}}, {ID: c.ID, Add: []string{"ada"}}} {
		if _, err := r.EditChannelMembers(t.Context(), o); err != nil {
			t.Fatal(err)
		}
	}
	if listed, told := r.waitingOnPerson(t, c, "ada"); listed || told {
		t.Fatalf("listed %v, told %v", listed, told)
	}
}
