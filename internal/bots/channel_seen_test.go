package bots

import (
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
)

// A notice lich hands a seat between wakes (a merge, a worker's result)
// carries what its channel said since the seat last read, so the bot does not
// repeat news a member already posted. It is marked read once delivered, and
// a member's own session, which is no seat, gets nothing.
func TestSeatThreadCarriesUnreadToAnyNotice(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "@ada ship #1323")
	seat := r.wokeWith(t, c, "ada", "ship #1323")
	r.Observe(seat, stateBusy)
	linus := r.seatOf(t, c, "linus")
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: linus, Channel: "launch", Text: "#1323 merged"}); err != nil {
		t.Fatal(err)
	}
	text, commit := r.SeatThread(seat)
	if !strings.Contains(text, "linus: #1323 merged") || !strings.Contains(text, `topic="channel"`) {
		t.Fatalf("seat thread lacks linus's post:\n%s", text)
	}
	commit()
	if again, _ := r.SeatThread(seat); again != "" {
		t.Fatalf("a delivered thread came again:\n%s", again)
	}
	if own, _ := r.SeatThread("ada"); own != "" {
		t.Fatalf("the member's own session got a seat thread:\n%s", own)
	}
	// The wake held behind ada's turn finds the thread read and is not sent.
	r.Observe(seat, stateDone)
	time.Sleep(20 * time.Millisecond)
	if n := len(r.f.sent(seat)); n != 1 {
		t.Fatalf("ada got %d wakes, want the first alone", n)
	}
}

// channel_post answers with what the author had not read, so a bot sees the
// messages it raced with; its own post is not among them, and they are read.
func TestSendReturnsWhatTheAuthorHadNotRead(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "@ada status?")
	seat := r.wokeWith(t, c, "ada", "status?")
	r.Observe(seat, stateBusy)
	linus := r.seatOf(t, c, "linus")
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: linus, Channel: "launch", Text: "#1323 merged"}); err != nil {
		t.Fatal(err)
	}
	got, err := r.Send(t.Context(), api.ChannelSendOptions{From: seat, Channel: "launch", Text: "#1323 was merged"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Missed) != 1 || got.Missed[0].Text != "#1323 merged" {
		t.Fatalf("send returned %+v, want linus's post alone", got)
	}
	if unread, _ := r.db.Unread(c.ID, "ada", readLimit); len(unread) != 0 {
		t.Fatalf("unread after the post = %+v, want none", unread)
	}
	handed, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: seat, Channel: "launch", To: "grace", Task: "review it"})
	if err != nil || len(handed.Missed) != 0 {
		t.Fatalf("handoff returned %+v %v, want nothing new", handed, err)
	}
}

// A task handed on reads as its author's message to whom it went, for every
// member: the wake says whether it is addressed to the reader, so the author
// never gets its own handoff back as a task. Contract change: the handoff
// wakes its target alone, so the others read it in their next wake; and its
// text opens with the target's @, which the thread shows in place of a line.
func TestHandoffReadsAsItsAuthorsMessage(t *testing.T) {
	r, c := channelRig(t, "ada")
	if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: "ada", Channel: "launch", To: "linus", Task: "review #1325"}); err != nil {
		t.Fatal(err)
	}
	seat := r.wokeWith(t, c, "linus", "ada → linus: @linus review #1325")
	if text := r.f.sent(seat)[0]; strings.Contains(text, "<task>") {
		t.Fatalf("linus got the handoff as a task:\n%s", text)
	}
	r.settle(t, c)
	r.post(t, c, "@grace anything?")
	// Contract change: the person's message wakes members in turn, not at once.
	r.settle(t, c, "grace")
	text := r.f.sent(r.wokeWith(t, c, "grace", "anything?"))[0]
	if !strings.Contains(text, "ada → linus: @linus review #1325") {
		t.Fatalf("grace's wake = %s, want the handoff read as ada's message", text)
	}
}

// seatOf opens member's seat in c the way a wake does, without waking it.
func (r *rig) seatOf(t *testing.T, c api.Channel, member string) string {
	t.Helper()
	seat, err := r.seatFor(c, member)
	if err != nil {
		t.Fatal(err)
	}
	return seat
}

// A task held for a member in its turn reaches it once, in the wake after
// that turn: a notice landing first does not carry it and mark it read.
func TestSeatThreadLeavesAHeldTaskToItsWake(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "@ada ship #1323")
	seat := r.wokeWith(t, c, "ada", "ship #1323")
	r.Observe(seat, stateBusy)
	r.settle(t, c, "ada")
	if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: "linus", Channel: "launch", To: "ada", Task: "review #1325"}); err != nil {
		t.Fatal(err)
	}
	if text, _ := r.SeatThread(seat); text != "" {
		t.Fatalf("a notice carried the held task:\n%s", text)
	}
	r.Observe(seat, stateDone)
	r.wokeWith(t, c, "ada", "review #1325")
	if text := r.f.sent(seat)[1]; !strings.Contains(text, `topic="channel-task"`) {
		t.Fatalf("the task's wake does not say it is ada's to answer:\n%s", text)
	}
}

// The final message lich posts for a member is not unread for it, so its
// next post does not answer with its own words.
func TestOwnFinalMessageIsNotUnread(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "@ada status?")
	seat := r.wokeWith(t, c, "ada", "status?")
	r.turn(seat, "#1323 merged", stateDone)
	if got, _ := r.db.Unread(c.ID, "ada", readLimit); len(got) != 0 {
		t.Fatalf("ada's unread = %+v, want its own final message left out", got)
	}
}
