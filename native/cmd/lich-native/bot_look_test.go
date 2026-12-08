package main

import (
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
)

func TestEveryLookHasEveryPose(t *testing.T) {
	for _, look := range api.Looks {
		s, err := readSheet(look)
		if err != nil {
			t.Fatalf("%s: %v", look, err)
		}
		for _, pose := range []string{poseIdle, poseWorking, poseWaiting, poseQuiet, posePaused, poseDone} {
			if p, ok := s.States[pose]; !ok || p.Frames == 0 || p.MS <= 0 {
				t.Errorf("%s: pose %s = %+v", look, pose, p)
			}
		}
		if s.Frame.W != 32 || s.Frame.H != 32 {
			t.Errorf("%s: frame %dx%d, want 32x32", look, s.Frame.W, s.Frame.H)
		}
	}
}

func TestPoseOf(t *testing.T) {
	now := time.Unix(1000, 0)
	cases := []struct {
		name    string
		status  string
		paused  bool
		idle    time.Duration
		idled   bool
		quietAt time.Time
		want    string
		still   bool
	}{
		{"busy works", statusBusy, false, 0, false, time.Time{}, poseWorking, false},
		{"waiting beats a pause", statusWaiting, true, 0, false, time.Time{}, poseWaiting, false},
		{"a pause holds still", "", true, 0, false, time.Time{}, posePaused, true},
		{"a quiet run plays once", statusDone, false, time.Second, true, now.Add(-time.Second), poseQuiet, false},
		{"a turn just done", statusDone, false, time.Second, true, time.Time{}, poseDone, false},
		{"a turn long done rests", statusDone, false, time.Minute, true, time.Time{}, poseIdle, true},
		{"a done turn never seen ending rests", statusDone, false, 0, false, time.Time{}, poseIdle, true},
	}
	for _, c := range cases {
		p := poseOf(c.status, 0, c.paused, c.idle, c.idled, c.quietAt, now)
		if p.name != c.want || p.still != c.still {
			t.Errorf("%s: pose = %+v, want %s still=%v", c.name, p, c.want, c.still)
		}
	}
}

func TestLookFrame(t *testing.T) {
	start := time.Unix(1000, 0)
	loop := lookPose{Frames: 4, MS: 100, Loop: true}
	if f, next := lookFrame(loop, botPose{name: poseWorking, since: start}, start.Add(450*time.Millisecond)); f != 0 || !next.Equal(start.Add(500*time.Millisecond)) {
		t.Fatalf("loop at 450ms = %d, next %v; want frame 0 (4 %% 4), next at 500ms", f, next)
	}
	once := lookPose{Frames: 4, MS: 100}
	if f, next := lookFrame(once, botPose{name: poseDone, since: start}, start.Add(time.Second)); f != 0 || !next.IsZero() {
		t.Fatalf("a one-shot past its end = %d, next %v; want frame 0 held", f, next)
	}
	if f, next := lookFrame(loop, botPose{name: poseIdle, still: true}, start); f != 0 || !next.IsZero() {
		t.Fatalf("a still pose = %d, next %v; want frame 0 and no next frame", f, next)
	}
}

func TestSeatsLeaveTheList(t *testing.T) {
	var s channelsStore
	s.set("", []api.Channel{{ID: "c1", Name: "launch", Members: []api.ChannelMember{{SessionID: "a", Seat: "sa"}, {SessionID: "b"}}}})
	if seats := s.seats(); !seats["sa"] || len(seats) != 1 {
		t.Fatalf("seats = %v, want only sa", seats)
	}
	if c, m, ok := s.seatOf("sa"); !ok || c.ID != "c1" || m.SessionID != "a" {
		t.Fatalf("seatOf(sa) = %v %v %v", c.ID, m.SessionID, ok)
	}
	if got := seatOf(api.Channel{Members: []api.ChannelMember{{SessionID: "b"}}}, "b"); got != "b" {
		t.Fatalf("seatOf before a seat = %q, want the member's own session", got)
	}
	sessions := []backend.Session{{ID: "a", Kind: "claude"}, {ID: "sa", Kind: "claude"}, {ID: "sh", Kind: "shell"}}
	if got := channelCandidates(sessions, s.seats()); len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("candidates = %+v, want a alone: no seat, no shell", got)
	}
}

func TestPickedPoseHopsThenRests(t *testing.T) {
	at := time.Unix(1000, 0)
	rest := botPose{name: poseIdle, still: true}
	if p := pickedPose(at, at.Add(time.Second), rest); p.name != poseDone || !p.since.Equal(at) {
		t.Fatalf("a fresh pick = %+v, want the done hop from the pick", p)
	}
	if p := pickedPose(at, at.Add(posePlay), rest); p != rest {
		t.Fatalf("after the hop = %+v, want the rest pose", p)
	}
	if p := pickedPose(time.Time{}, at, rest); p != rest {
		t.Fatalf("no pick = %+v, want the rest pose", p)
	}
}
