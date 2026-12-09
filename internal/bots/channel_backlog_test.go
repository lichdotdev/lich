package bots

import (
	"strconv"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

// backlog leaves ada n of linus's messages unread: the wakes they start fail.
func backlog(t *testing.T, r *rig, c api.Channel, n int) {
	t.Helper()
	r.f.mu.Lock()
	r.f.failSend = true
	r.f.mu.Unlock()
	for i := range n {
		if _, err := r.Send(t.Context(), api.ChannelSendOptions{From: "linus", Channel: "launch", Text: "note " + strconv.Itoa(i)}); err != nil {
			t.Fatal(err)
		}
	}
	r.settle(t, c)
	r.f.mu.Lock()
	r.f.failSend = false
	r.f.mu.Unlock()
}

// A member with more unread than one read holds still catches up by posting:
// the post answers with the newest of them and how many older ones it left
// out, and the next post answers with nothing from before the first.
func TestPostMovesTheMarkerPastABacklog(t *testing.T) {
	r, c := channelRig(t, "")
	backlog(t, r, c, readLimit+10)
	all, err := r.db.Unread(c.ID, "ada", 10*readLimit)
	if err != nil {
		t.Fatal(err)
	}
	seat := r.seatOf(t, c, "ada")
	first, err := r.Send(t.Context(), api.ChannelSendOptions{From: seat, Channel: "launch", Text: "caught up"})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Missed) != readLimit || first.Older != len(all)-readLimit || first.Missed[readLimit-1].ID != all[len(all)-1].ID {
		t.Fatalf("first post returned %d messages, %d older; want the newest %d and %d older", len(first.Missed), first.Older, readLimit, len(all)-readLimit)
	}
	second, err := r.Send(t.Context(), api.ChannelSendOptions{From: seat, Channel: "launch", Text: "still here"})
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Missed) != 0 || second.Older != 0 {
		t.Fatalf("second post returned %d messages, %d older; want nothing from before the first", len(second.Missed), second.Older)
	}
}

// Two wakes in a row over a backlog: the second carries nothing the first
// already did.
func TestWakesMoveTheMarkerPastABacklog(t *testing.T) {
	r, c := channelRig(t, "")
	backlog(t, r, c, readLimit+10)
	r.post(t, c, "@ada zebra")
	seat := r.wokeWith(t, c, "ada", "zebra")
	if sent := r.f.sent(seat); !strings.Contains(sent[len(sent)-1], ToolChannelRead) {
		t.Fatalf("the wake does not say older messages were left out:\n%s", sent[len(sent)-1])
	}
	r.settle(t, c)
	r.post(t, c, "@ada quokka")
	r.wokeWith(t, c, "ada", "quokka")
	sent := r.f.sent(seat)
	if last := sent[len(sent)-1]; strings.Contains(last, "zebra") || strings.Contains(last, "note ") {
		t.Fatalf("the second wake carries what the first did:\n%s", last)
	}
}

// A notice over a backlog carries the newest and marks them read, so the
// next one has nothing to add.
func TestSeatThreadMovesTheMarkerPastABacklog(t *testing.T) {
	r, c := channelRig(t, "")
	backlog(t, r, c, readLimit+10)
	seat := r.seatOf(t, c, "ada")
	text, commit := r.SeatThread(seat)
	if !strings.Contains(text, "note "+strconv.Itoa(readLimit+9)) {
		t.Fatalf("the notice lacks the newest message:\n%s", text)
	}
	commit()
	if again, _ := r.SeatThread(seat); again != "" {
		t.Fatalf("a second notice carries the backlog again:\n%s", again)
	}
}
