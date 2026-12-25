package main

import (
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// addSessions puts sessions in the rig's project.
func addSessions(u *window, sessions ...backend.Session) {
	p := u.model.projects[0]
	p.Sessions = append(slices.Clone(p.Sessions), sessions...)
	u.model.projects = []backend.Project{p}
}

// Open conversation shows the member's seat, or its own session before it has
// one.
func TestOpenConversationOpensTheMembersSession(t *testing.T) {
	for face, want := range map[int]string{0: "atlas-seat", 2: "scout"} {
		u, r, _ := railFrames(t, image.Pt(1200, 700))
		r.queueClick(faceAt(1200, face))
		r.frames(3)
		r.queueClick(r.at(t, i18n.T("bots.channels.openConversation")))
		r.frames(3)
		if p, _ := u.model.project(); p.ActiveSessionID != want || u.channels.rail.card.Opened() {
			t.Errorf("face %d: active %q, card open %v; want %q and the card shut", face, p.ActiveSessionID, u.channels.rail.card.Opened(), want)
		}
	}
}

// A card with more sessions than the window holds scrolls their rows alone:
// its order line and Open conversation stay in reach.
func TestACardFullOfSessionsKeepsOpenConversationInReach(t *testing.T) {
	u, r, _ := railFrames(t, image.Pt(1200, 700))
	c, _ := u.model.channels.byID("c1")
	for i := 3; i < 8; i++ {
		id := "bot" + strconv.Itoa(i)
		addSessions(u, backend.Session{ID: id, Kind: "claude", Label: id}, backend.Session{ID: id + "-seat", Kind: "claude", Label: id + " #launch"})
		c.Members = append(c.Members, api.ChannelMember{SessionID: id, Label: id, Seat: id + "-seat"})
	}
	for i := range 20 {
		addSessions(u, backend.Session{ID: "kid" + strconv.Itoa(i), Kind: "claude", Label: "Kid " + strconv.Itoa(i), OriginSessionID: "bot7-seat"})
	}
	u.model.channels.set("", []api.Channel{c})
	r.frames(3)
	r.queueClick(faceAt(1200, 7))
	r.frames(5)
	writeShot(t, r, "channel-card-full.png")
	for _, label := range []string{i18n.T("bots.channels.dragOrder"), i18n.T("bots.channels.openConversation")} {
		if at := r.at(t, label); at.Y >= float32(r.size.Y) {
			t.Errorf("%q is drawn at y %v, past the window", label, at.Y)
		}
	}
	r.queueClick(r.at(t, i18n.T("bots.channels.openConversation")))
	r.frames(3)
	if p, _ := u.model.project(); p.ActiveSessionID != "bot7-seat" {
		t.Errorf("Open conversation opened %q", p.ActiveSessionID)
	}
}

// A tick in Add member is saved at once and moves the rail's plus: the popover
// stays where it opened, and the search keeps the keyboard.
func TestAddMemberStaysPutWhileItIsOpen(t *testing.T) {
	u, r, _ := railFrames(t, image.Pt(1200, 700))
	focused := false
	draw := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		draw(gtx, th)
		focused = gtx.Focused(&u.channels.search)
	}
	r.queueClick(faceAt(1200, 3))
	r.frames(3)
	r.focus(&u.channels.search)
	box := u.channels.addMember.Box()
	c, _ := u.model.channels.byID("c1")
	c.Members = append(c.Members, api.ChannelMember{SessionID: "atlas-other", Label: "Atlas"})
	u.model.channels.set("", []api.Channel{c})
	r.frames(3)
	if got := u.channels.addMember.Box(); got != box {
		t.Errorf("the popover moved from %v to %v", box, got)
	}
	if !focused {
		t.Error("the search lost the keyboard")
	}
}

// A window of another size places an open panel again.
func TestAResizedWindowHangsTheCardByTheRail(t *testing.T) {
	u, r, _ := railFrames(t, image.Pt(1200, 700))
	r.queueClick(faceAt(1200, 0))
	r.frames(3)
	before := u.channels.rail.card.Box()
	r.size = image.Pt(1000, 700)
	r.frames(3)
	if got := u.channels.rail.card.Box(); got != before.Sub(image.Pt(200, 0)) {
		t.Errorf("the card is at %v, was %v on a window 200 wider", got, before)
	}
}

// A drag let go is no click, and the next Enter on a face is one.
func TestEnterOpensACardAfterADrag(t *testing.T) {
	u, r, f := railFrames(t, image.Pt(1200, 700))
	r.dragAcross(faceAt(1200, 1), faceAt(1200, 0).Sub(f32.Pt(0, 6)))
	f.waitCall(t, "channels.Reorder")
	r.frames(3)
	if u.channels.rail.card.Opened() {
		t.Fatal("letting go of a drag opened a card")
	}
	r.focus(&clickable(u.channels.members, "scout").Clickable)
	r.press(key.NameReturn)
	r.frames(3)
	if !u.channels.rail.card.Opened() || u.channels.rail.cardOf != "scout" {
		t.Errorf("Enter on Scout's face: card open %v of %q", u.channels.rail.card.Opened(), u.channels.rail.cardOf)
	}
}

// A member waits on the sessions it opened that work or wait, not on the ones
// that are done.
func TestACardCountsOnlyTheSessionsStillRunning(t *testing.T) {
	u, r, _ := railFrames(t, image.Pt(1200, 700))
	addSessions(u, backend.Session{ID: "old", Kind: "claude", Label: "Old research", OriginSessionID: "atlas-seat"})
	for _, s := range []api.SessionStatus{{ID: "atlas-seat", State: statusBusy}, {ID: "old", State: statusDone}} {
		if err := u.model.applyStatus(t.Context(), statusEv(t, s)); err != nil {
			t.Fatal(err)
		}
	}
	r.queueClick(faceAt(1200, 0))
	r.frames(3)
	if want := i18n.T("bots.channels.waitingOn", i18n.Args{"count": 1}); !strings.Contains(r.drawn(), want) {
		t.Errorf("the card does not say %q:\n%s", want, r.drawn())
	}
}

// A face in the air lifts onto the popover's color with a hairline around it.
func TestADraggedFaceLiftsOffTheRail(t *testing.T) {
	u, r, _ := railFrames(t, image.Pt(1200, 700))
	from := faceAt(1200, 1)
	to := from.Sub(f32.Pt(0, 10))
	r.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from})
	r.frame()
	for k := 1; k <= 4; k++ {
		at := from.Add(to.Sub(from).Mul(float32(k) / 4))
		r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at})
		r.frame()
	}
	r.play(20)
	if u.channels.order.Dragging() != "forge" {
		t.Fatalf("Forge's face is not in the air")
	}
	writeShot(t, r, "channel-face-lifted.png")
	img := renderGrounded(t, r)
	th := u.theme.On(u.theme.Popover)
	// under the pointer it may take the ghost fill, over the popover
	hover := th.Over(ui.Alpha(th.Accent, ui.GhostHoverFill))
	if got := img.RGBAAt(int(to.X)-15, int(to.Y)); got != rgba(th.Popover) && got != rgba(hover) {
		t.Errorf("inside the lifted face is %v, want the popover %v or its hover %v", got, th.Popover, hover)
	}
	if got, want := img.RGBAAt(int(to.X)-18, int(to.Y)), rgba(th.Over(th.Border)); got != want {
		t.Errorf("the lifted face's edge is %v, want the hairline %v", got, want)
	}
}

func rgba(c color.NRGBA) color.RGBA { return color.RGBAModel.Convert(c).(color.RGBA) }

// A floating Work panel would cover the next channel, so it shuts with the one
// it was opened on; a docked one stays.
func TestAFloatingWorkShutsWithItsChannel(t *testing.T) {
	for width, floats := range map[int]bool{1200: false, 600: true} {
		u, r, _ := railFrames(t, image.Pt(width, 700))
		c, _ := u.model.channels.byID("c1")
		other := c
		other.ID, other.Name = "c2", "triage"
		u.model.channels.set("", []api.Channel{c, other})
		shown := "c1"
		r.draw = func(gtx C, th *ui.Theme) {
			u.theme = th
			u.root.Layout(gtx, func(gtx C) D {
				c, _ := u.model.channels.byID(shown)
				u.railActs(gtx, c)
				u.railAndPanels(gtx, c)
				return D{Size: gtx.Constraints.Max}
			})
		}
		r.frames(3)
		u.channels.rail.work.OpenAt(image.Point{})
		r.frames(3)
		shown = "c2"
		r.frames(3)
		if got := u.channels.rail.work.Opened(); got == floats {
			t.Errorf("at %d the next channel has Work open = %v", width, got)
		}
	}
}

// popoverShadow is how far under a popover its shadow still tints.
const popoverShadow = 16

// Add member keeps its search on top and scrolls a long list of bots inside
// the popover.
func TestAddMemberScrollsManyBotsUnderItsSearch(t *testing.T) {
	for _, height := range []int{560, 700} {
		u, r, _ := railFrames(t, image.Pt(1200, height))
		var bots []api.Bot
		for i := range 20 {
			id := "helper" + strconv.Itoa(i)
			label := "Helper " + strconv.Itoa(i)
			addSessions(u, backend.Session{ID: id, Kind: "claude", Label: label})
			bots = append(bots, api.Bot{SessionID: id, ProjectID: "p", Label: label, Role: "Helper", Look: "smith"})
		}
		u.model.bots.set("", bots)
		r.frames(3)
		r.queueClick(faceAt(1200, 3))
		r.frames(5)
		box := u.channels.addMember.Box()
		if !box.In(image.Rectangle{Max: r.size}) {
			t.Fatalf("at %d the popover is at %v, outside the window", height, box)
		}
		// The list cuts its rows, which the semantic bounds do not show, so what
		// counts is that nothing is painted under the popover, past its shadow.
		inside := func() {
			img := renderGrounded(t, r)
			ground := rgba(r.theme.Background)
			for y := box.Max.Y + popoverShadow; y < r.size.Y; y++ {
				for x := box.Min.X; x < box.Max.X; x++ {
					if got := img.RGBAAt(x, y); got != ground {
						t.Errorf("at %d something is painted at (%d,%d), under the popover %v", height, x, y, box)
						return
					}
				}
			}
		}
		inside()
		search := r.glyphAt(t, i18n.T("bots.channels.searchBots"))
		r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: centre(box), Scroll: f32.Pt(0, 10_000)})
		r.frames(3)
		inside()
		if !r.shows("Helper 19") {
			t.Errorf("at %d the last bot is out of reach:\n%s", height, r.drawn())
		}
		if got := r.glyphAt(t, i18n.T("bots.channels.searchBots")); got != search {
			t.Errorf("at %d the search moved from %v to %v", height, search, got)
		}
		writeShot(t, r, "channel-add-member-20-"+strconv.Itoa(height)+".png")
	}
}
