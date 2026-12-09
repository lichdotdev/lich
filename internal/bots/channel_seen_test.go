package bots

import (
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// A notice lich hands a seat between wakes (a merge, a worker's result)
// carries what its channel said since the seat last read, so the bot does not
// repeat news a member already posted. It is marked read once delivered, and
// a member's own session, which is no seat, gets nothing.
func TestSeatThreadCarriesUnreadToAnyNotice(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "ship #1323")
	seat := r.wokeWith(t, c, "ada", "ship #1323")
	r.turn(seat, "", stateDone)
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
}

// channel_post answers with what the author had not read, so a bot sees the
// messages it raced with; its own post is not among them, and they are read.
func TestSendReturnsWhatTheAuthorHadNotRead(t *testing.T) {
	r, c := channelRig(t, "ada")
	r.post(t, c, "status?")
	seat := r.wokeWith(t, c, "ada", "status?")
	linus := r.seatOf(t, c, "linus")
	if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: linus, Channel: "launch", Text: "#1323 merged"}); err != nil {
		t.Fatal(err)
	}
	got, err := r.Send(t.Context(), api.ChannelSendOptions{From: seat, Channel: "launch", Text: "#1323 was merged"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Text != "#1323 merged" {
		t.Fatalf("send returned %+v, want linus's post alone", got)
	}
	if unread, _ := r.db.Unread(c.ID, "ada", readLimit); len(unread) != 0 {
		t.Fatalf("unread after the post = %+v, want none", unread)
	}
	handed, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: seat, Channel: "launch", To: "grace", Task: "review it"})
	if err != nil || len(handed) != 0 {
		t.Fatalf("handoff returned %+v %v, want nothing new", handed, err)
	}
}

// A task the member handed on reads as its own message, never as a task for
// it: in its next wake it is already read, and where it is not (a thread past
// readLimit) it is drawn as the member's message to whom it went.
func TestOwnHandoffIsNoTaskInTheNextWake(t *testing.T) {
	r, c := channelRig(t, "ada")
	if _, err := r.Handoff(t.Context(), api.ChannelHandoffOptions{From: "ada", Channel: "launch", To: "linus", Task: "review #1325"}); err != nil {
		t.Fatal(err)
	}
	r.post(t, c, "@ada anything else?")
	seat := r.wokeWith(t, c, "ada", "anything else?")
	if text := r.f.sent(seat)[0]; strings.Contains(text, "<task>") {
		t.Fatalf("own handoff came back as a task:\n%s", text)
	}
	m := api.ChannelMessage{Author: "ada", AuthorLabel: "ada", Kind: api.MessageHandoff, To: "linus", Text: "review #1325"}
	if el := r.messageElement(m, "ada"); el.Tag != "message" || el.Text != "ada → linus: review #1325" {
		t.Fatalf("own handoff = %+v, want ada's message to linus", el)
	}
	if el := r.messageElement(m, "linus"); el.Tag != "task" {
		t.Fatalf("handoff to linus = %+v, want a task", el)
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
