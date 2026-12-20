package main

import (
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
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
		for _, g := range gazes {
			if p, ok := s.Variants[g.row]; !ok || g.held >= p.Frames || g.back >= p.Frames {
				t.Errorf("%s: gaze %+v on %s = %+v", look, g, g.row, p)
			}
		}
		for _, v := range []string{poseBlink, poseWink} {
			if p, ok := s.Variants[v]; !ok || p.Frames == 0 || p.MS <= 0 {
				t.Errorf("%s: variant %s = %+v", look, v, p)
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
	if f, _ := lookFrame(once, botPose{name: poseLookLeft, still: true, from: 2}, start); f != 2 {
		t.Fatalf("a still pose from 2 = %d, want frame 2", f)
	}
	if f, next := lookFrame(once, botPose{name: poseLookLeft, since: start, from: 2}, start.Add(150*time.Millisecond)); f != 3 || !next.Equal(start.Add(200*time.Millisecond)) {
		t.Fatalf("a one-shot from 2 at 150ms = %d, next %v; want frame 3, next at 200ms", f, next)
	}
	if f, next := lookFrame(once, botPose{name: poseLookLeft, since: start, from: 2}, start.Add(200*time.Millisecond)); f != 0 || !next.IsZero() {
		t.Fatalf("a one-shot from 2 past its end = %d, next %v; want frame 0 held", f, next)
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
	// Contract change: a channel holds bots only, open or closed.
	bots := botsStore{list: []api.Bot{
		{SessionID: "a", Label: "A", ProjectID: "p1", Role: "Lead"},
		{SessionID: "closed", Label: "C", ProjectID: "p1", Role: "Lead"},
		{SessionID: "other", Label: "O", ProjectID: "p2", Role: "Lead"},
	}}
	got := bots.among("p1")
	if len(got) != 2 || got[0].ID != "a" || got[0].Label != "A" || got[1].ID != "closed" {
		t.Fatalf("candidates = %+v, want the project's bots a and closed, no other project's", got)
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

func TestGazeCentresUnderThePointer(t *testing.T) {
	sheet := &lookSheet{Variants: map[string]lookPose{
		poseLookLeft: {Frames: 6, MS: 100},
		poseBlink:    {Frames: 3, MS: 100},
		poseWink:     {Frames: 5, MS: 100},
	}}
	g := gaze{row: poseLookLeft, held: 2, back: 3}
	at := time.Unix(1000, 0)
	centre := botPose{name: poseIdle, still: true}
	held := botPose{name: poseLookLeft, still: true, from: 2}
	cases := []struct {
		name  string
		hover lookHover
		after time.Duration
		want  botPose
	}{
		{"never hovered rests on its gaze", lookHover{}, 0, held},
		{"a slide plays the glance back", lookHover{on: true, at: at, settle: settleSlide}, 250 * time.Millisecond, botPose{name: poseLookLeft, since: at, from: 3}},
		{"a slide ends centred", lookHover{on: true, at: at, settle: settleSlide}, 300 * time.Millisecond, centre},
		{"a blink plays", lookHover{on: true, at: at, settle: settleBlink}, 250 * time.Millisecond, botPose{name: poseBlink, since: at}},
		{"a blink ends centred", lookHover{on: true, at: at, settle: settleBlink}, 300 * time.Millisecond, centre},
		{"a wink plays", lookHover{on: true, at: at, settle: settleWink}, 450 * time.Millisecond, botPose{name: poseWink, since: at}},
		{"a wink ends centred", lookHover{on: true, at: at, settle: settleWink}, 500 * time.Millisecond, centre},
		{"leaving glances out again", lookHover{at: at}, 250 * time.Millisecond, botPose{name: poseLookLeft, since: at}},
		{"left, it rests on its gaze", lookHover{at: at}, 300 * time.Millisecond, held},
	}
	for _, c := range cases {
		if got := gazePose(sheet, g, c.hover, at.Add(c.after)); got != c.want {
			t.Errorf("%s: pose = %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestHoverDrawsAWayOnlyWhenThePointerComes(t *testing.T) {
	at := time.Unix(1000, 0)
	var h lookHover
	h.track(false, at)
	if !h.at.IsZero() {
		t.Fatalf("no pointer yet: at = %v, want zero", h.at)
	}
	h.track(true, at)
	if !h.on || !h.at.Equal(at) || h.settle < 0 || h.settle >= settleWays {
		t.Fatalf("pointer in = %+v", h)
	}
	h.track(true, at.Add(time.Second))
	if !h.at.Equal(at) {
		t.Fatalf("pointer still in moved at to %v", h.at)
	}
	h.track(false, at.Add(2*time.Second))
	if h.on || !h.at.Equal(at.Add(2*time.Second)) {
		t.Fatalf("pointer out = %+v", h)
	}
}

func TestGazeOfIsStable(t *testing.T) {
	if gazeOf("s1") != gazeOf("s1") {
		t.Fatal("one bot drew two gazes")
	}
	seen := map[gaze]bool{}
	for i := range 64 {
		seen[gazeOf(string(rune('a'+i%26))+string(rune('0'+i/26)))] = true
	}
	if len(seen) != len(gazes) {
		t.Fatalf("64 bots drew %d gazes of %d", len(seen), len(gazes))
	}
}

func TestRowPoseGazesOnlyAtRest(t *testing.T) {
	s := newSidebar(&ui.Root{})
	now := time.Unix(1000, 0)
	idle := sessionView{ID: "s1", look: "king"}
	if p := s.rowPose(&idle, false, now); p.name != gazeOf("s1").row || !p.still {
		t.Fatalf("a resting bot = %+v, want its gaze held", p)
	}
	if p := s.rowPose(&idle, true, now.Add(time.Minute)); p.name == poseIdle {
		t.Fatalf("a bot just hovered = %+v, want its eyes on their way in", p)
	}
	busy := sessionView{ID: "s2", look: "king", status: statusBusy}
	if p := s.rowPose(&busy, true, now); p.name != poseWorking {
		t.Fatalf("a working bot under the pointer = %+v, want its working pose", p)
	}
}

// A face never paints past its box: a bot folder's 22dp face on a 1x screen
// is smaller than a 32px frame and drew it whole, past the header's line.
func TestLookFitsItsBox(t *testing.T) {
	for _, c := range []struct {
		box, frame int
		want       float32
	}{
		{box: 22, frame: 32, want: 22.0 / 32},
		{box: 28, frame: 32, want: 28.0 / 32},
		{box: 32, frame: 32, want: 1},
		{box: 44, frame: 32, want: 1},
		{box: 64, frame: 32, want: 2},
		{box: 100, frame: 32, want: 3},
	} {
		k := lookScale(c.box, c.frame)
		if k != c.want {
			t.Errorf("lookScale(%d, %d) = %v, want %v", c.box, c.frame, k, c.want)
		}
		if side := int(float32(c.frame) * k); side > c.box {
			t.Errorf("a %dpx frame in a %dpx box paints %dpx", c.frame, c.box, side)
		}
	}
}
