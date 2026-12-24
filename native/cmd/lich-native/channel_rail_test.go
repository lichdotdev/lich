package main

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/icons"
)

// railFrames is a channel's stage with three members, Atlas and Forge with a
// seat that opened a session each, and a session of another channel's seat.
func railFrames(t *testing.T, size image.Point) (*window, *frameRig, *chatBackend) {
	t.Helper()
	u, r, f := channelFrames(t)
	u.model.client = u.client
	u.model.forges = newForgeStore(u.client, r.invalidate)
	u.model.projects = []backend.Project{{ID: "p", Path: "/wt", Sessions: []backend.Session{
		{ID: "atlas", Kind: "claude", Label: "Atlas"}, {ID: "forge", Kind: "codex", Label: "Forge"}, {ID: "scout", Kind: "opencode", Label: "Scout"},
		{ID: "atlas-seat", Kind: "claude", Label: "Atlas #launch"}, {ID: "forge-seat", Kind: "codex", Label: "Forge #launch"},
		{ID: "atlas-other", Kind: "claude", Label: "Atlas #triage"},
		{ID: "post", Kind: "claude", Label: "Write the launch post", OriginSessionID: "atlas-seat"},
		{ID: "banner", Kind: "codex", Label: "Launch banner", OriginSessionID: "forge-seat"},
		{ID: "slack", Kind: "crush", Label: "Post the brief", OriginSessionID: "forge-seat"},
		{ID: "elsewhere", Kind: "claude", Label: "Triage the queue", OriginSessionID: "atlas-other"},
		{ID: "own", Kind: "claude", Label: "Asked in private", OriginSessionID: "atlas"},
	}}}
	u.model.bots.set("", []api.Bot{{SessionID: "atlas", ProjectID: "p", Label: "Atlas", Role: "Team lead", Look: "king"}, {SessionID: "forge", ProjectID: "p", Label: "Forge", Role: "Builder", Look: "smith"}})
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", First: "atlas", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas", Seat: "atlas-seat"}, {SessionID: "forge", Label: "Forge", Seat: "forge-seat"}, {SessionID: "scout", Label: "Scout"},
	}}})
	for _, s := range []api.SessionStatus{{ID: "post", State: statusBusy}, {ID: "slack", State: statusWaiting}, {ID: "banner", State: statusDone}} {
		if err := u.model.applyStatus(t.Context(), statusEv(t, s)); err != nil {
			t.Fatal(err)
		}
	}
	r.size = size
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			c, _ := u.model.channels.byID("c1")
			u.railActs(gtx, c)
			u.railAndPanels(gtx, c)
			return D{Size: gtx.Constraints.Max}
		})
	}
	r.frames(3)
	return u, r, f
}

// faceAt is where the i-th face of the rail stands on a stage of width.
func faceAt(width, i int) f32.Point {
	return f32.Pt(float32(width-24), float32(8+32+16+16+38*i))
}

// Work lists what this channel's seats opened, by what each is at: a session
// of another channel's seat, or of a member's own conversation, stays out.
func TestChannelWorkHoldsThisChannelsSessions(t *testing.T) {
	u, _, _ := railFrames(t, image.Pt(1200, 700))
	c, _ := u.model.channels.byID("c1")
	groups := channelWork(c, func(id string) []sessionView { return u.model.childrenOf(id, time.Now()) })
	var got [workGroups][]string
	for g, list := range groups {
		for _, w := range list {
			got[g] = append(got[g], w.member.SessionID+":"+w.sv.ID)
		}
	}
	want := [workGroups][]string{workWaiting: {"forge:slack"}, workWorking: {"atlas:post"}, workDone: {"forge:banner"}}
	for g := range want {
		if !slices.Equal(got[g], want[g]) {
			t.Errorf("group %d = %v, want %v", g, got[g], want[g])
		}
	}
}

// Only the first member's card says it answers first, and one floating thing is
// open at a time.
func TestTheRailOpensOneFloatingThingAtATime(t *testing.T) {
	u, r, _ := railFrames(t, image.Pt(1200, 700))
	s := &u.channels
	first, rest := i18n.T("bots.channels.answersFirst"), i18n.T("bots.channels.dragOrder")

	r.queueClick(faceAt(1200, 0))
	r.frames(3)
	if !r.showsAll(first, "Write the launch post") || r.shows("Triage the queue") {
		t.Fatalf("the first member's card:\n%s", r.drawn())
	}
	r.press(key.NameEscape)
	r.frames(2)
	if s.rail.card.Opened() {
		t.Fatal("Escape left the card open")
	}

	r.queueClick(faceAt(1200, 1))
	r.frames(3)
	if !r.showsAll(rest, "Launch banner") || r.shows(first) {
		t.Fatalf("the second member's card:\n%s", r.drawn())
	}
	r.press(key.NameEscape)
	r.frames(2)

}

// A docked Work panel stays under a card and Add member, so the thread keeps its
// width, and Escape shuts what floats. A floating one gives way to them.
func TestOnlyAFloatingWorkGivesWayToACardOrAddMember(t *testing.T) {
	for width, floats := range map[int]bool{1200: false, 600: true} {
		for name, i := range map[string]int{"card": 0, "add": 3} {
			u, r, _ := railFrames(t, image.Pt(width, 700))
			s := &u.channels
			opened := func() bool { return s.rail.card.Opened() || s.addMember.Opened() }
			s.rail.work.OpenAt(image.Point{})
			r.frames(2)
			r.queueClick(faceAt(width, i))
			r.frames(3)
			if floats {
				// the first click outside a floating panel only shuts it
				r.queueClick(faceAt(width, i))
				r.frames(3)
			}
			if !opened() || s.rail.work.Opened() == floats {
				t.Fatalf("%s at %d: opened %v, work %v", name, width, opened(), s.rail.work.Opened())
			}
			r.press(key.NameEscape)
			r.frames(3)
			if opened() || s.rail.work.Opened() == floats {
				t.Errorf("%s at %d after Escape: opened %v, work %v", name, width, opened(), s.rail.work.Opened())
			}
		}
	}
}

// A window narrowed with a card over a docked Work panel keeps the card alone.
func TestANarrowedWindowKeepsOneFloatingThing(t *testing.T) {
	u, r, _ := railFrames(t, image.Pt(1200, 700))
	u.channels.rail.work.OpenAt(image.Point{})
	r.frames(2)
	r.queueClick(faceAt(1200, 0))
	r.frames(3)
	r.size = image.Pt(600, 700)
	r.frames(3)
	if u.channels.rail.work.Opened() || !u.channels.rail.card.Opened() {
		t.Errorf("work %v, card %v; want the card alone", u.channels.rail.work.Opened(), u.channels.rail.card.Opened())
	}
}

// Work floats once docking it would leave the thread under 480, and only then
// does a click outside shut it.
func TestWorkFloatsOverANarrowThread(t *testing.T) {
	const narrowest = 48 + 300 + 2*6 + 480
	gtx := layout.Context{}
	if workFloats(gtx, narrowest) || !workFloats(gtx, narrowest-1) {
		t.Fatalf("Work floats at %d, not under it", narrowest)
	}
	for width, floats := range map[int]bool{1200: false, 600: true} {
		u, r, _ := railFrames(t, image.Pt(width, 700))
		r.queueClick(f32.Pt(float32(width-24), 24))
		r.frames(3)
		if !u.channels.rail.work.Opened() || !r.showsAll("Post the brief", "Launch banner") {
			t.Fatalf("at %d Work is shut:\n%s", width, r.drawn())
		}
		r.queueClick(f32.Pt(20, 600))
		r.frames(3)
		if got := u.channels.rail.work.Opened(); got == floats {
			t.Errorf("at %d a click outside left Work open = %v", width, got)
		}
	}
}

// A face dragged over another is dropped there: the order goes to the backend
// whole, and letting go opens no card.
func TestDraggingAFaceSetsTheTurnOrder(t *testing.T) {
	u, r, f := railFrames(t, image.Pt(1200, 700))
	from, to := faceAt(1200, 1), faceAt(1200, 0).Sub(f32.Pt(0, 6))
	r.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from})
	r.frame()
	for k := 1; k <= 6; k++ {
		at := from.Add(to.Sub(from).Mul(float32(k) / 6))
		r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at})
		r.frame()
	}
	r.play(20)
	r.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: to})
	r.frame()
	if body := f.waitCall(t, "channels.Reorder"); !strings.Contains(body, `"members":["forge","atlas","scout"]`) {
		t.Fatalf("the drop sent %s", body)
	}
	// The rail shows the new order without waiting for the backend's answer.
	c, _ := u.model.channels.byID("c1")
	if got := memberIDs(u.channels.shownOrder(c)); !slices.Equal(got, []string{"forge", "atlas", "scout"}) {
		t.Fatalf("the rail shows %v after the drop", got)
	}
	r.frames(3)
	if u.channels.rail.card.Opened() {
		t.Error("letting go of a drag opened a card")
	}
}

// A drop the backend refuses puts the faces back in the order the channel
// holds.
func TestARefusedReorderPutsTheMembersBack(t *testing.T) {
	u, r, f := railFrames(t, image.Pt(1200, 700))
	f.fails = map[string]bool{"channels.Reorder": true}
	r.dragAcross(faceAt(1200, 1), faceAt(1200, 0).Sub(f32.Pt(0, 6)))
	f.waitCall(t, "channels.Reorder")
	c, _ := u.model.channels.byID("c1")
	deadline := time.Now().Add(5 * time.Second)
	for u.channels.shownOrder(c)[0].SessionID != "atlas" {
		if time.Now().After(deadline) {
			t.Fatal("the refused order stayed")
		}
		r.frames(1)
		time.Sleep(time.Millisecond)
	}
}

// Add member opens from the rail's plus, after the last face, with the
// project's bots checked while they are members.
func TestAddMemberOpensFromTheRail(t *testing.T) {
	u, r, _ := railFrames(t, image.Pt(1200, 700))
	r.queueClick(faceAt(1200, 3))
	r.frames(3)
	if !u.channels.addMember.Opened() || !r.showsAll("Team lead", "Builder") {
		t.Fatalf("Add member is shut:\n%s", r.drawn())
	}
}

// What a click outside shut opens again on the next click of its button, the
// press and the release arriving in frames of their own as a mouse sends them.
func TestTheRailReopensAfterAClickOutside(t *testing.T) {
	u, r, _ := railFrames(t, image.Pt(1200, 700))
	click := func(at f32.Point) {
		r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at})
		r.frame()
		r.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at})
		r.frame()
		r.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at})
		r.frames(3)
	}
	for i := range 3 {
		click(faceAt(1200, 3))
		if !u.channels.addMember.Opened() {
			t.Fatalf("round %d: Add member is shut", i)
		}
		click(f32.Pt(100, 500))
		if u.channels.addMember.Opened() {
			t.Fatalf("round %d: a click outside left it open", i)
		}
	}
}

// An open pull request's row shows its checks as Pulls does; with none, merged,
// closed or a draft, it keeps the badge's state glyph.
func TestWorkRowGlyphIsTheChecksOfAnOpenPullRequest(t *testing.T) {
	th := &ui.Theme{Palette: ui.Dark}
	passed := backend.ChecksRollup{Passed: 1, Total: 1}
	for name, tc := range map[string]struct {
		pr   backend.PullRequest
		want *icons.Icon
		tone color.NRGBA
	}{
		"running":     {backend.PullRequest{State: "OPEN", Checks: backend.ChecksRollup{Pending: 1, Total: 1}}, icChecksRunning, th.ToneWait},
		"failed":      {backend.PullRequest{State: "OPEN", Checks: backend.ChecksRollup{Failed: 1, Pending: 1, Total: 2}}, icPullX, th.Destructive},
		"passed":      {backend.PullRequest{State: "OPEN", Checks: passed}, icPullCheck, th.TonePass},
		"no checks":   {backend.PullRequest{State: "OPEN"}, icPROpen, th.TonePass},
		"merged":      {backend.PullRequest{State: "MERGED", Checks: passed}, icPRMerged, th.ToneMerged},
		"closed":      {backend.PullRequest{State: "CLOSED", Checks: passed}, icPRClosed, th.Destructive},
		"green draft": {backend.PullRequest{State: "OPEN", IsDraft: true, Checks: passed}, icPRDraft, th.MutedForeground},
	} {
		if ic, tone := workPRGlyph(th, &tc.pr, ""); ic != tc.want || tone != tc.tone {
			t.Errorf("%s: glyph %p tone %v, want %p %v", name, ic, tone, tc.want, tc.tone)
		}
	}
}
