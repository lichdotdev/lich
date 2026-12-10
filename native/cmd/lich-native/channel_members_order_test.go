package main

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// The members panel lists the members in the order they answer, First on the
// top row, and a row dragged over another is dropped there: the panel shows
// the new order at once and sends it whole. Drawn at rest, in the air and
// dropped for a look (LICH_SHOT_DIR).
func TestMembersPanelDragsTheTurnOrder(t *testing.T) {
	u, r, f := channelFrames(t)
	u.model.projects = []backend.Project{{ID: "p", Path: "/wt", Sessions: []backend.Session{
		{ID: "gerson", Kind: "claude", Label: "Gerson"}, {ID: "cleber", Kind: "claude", Label: "Cleber"},
		{ID: "davinci", Kind: "claude", Label: "Da Vinci"}, {ID: "edvaldo", Kind: "codex", Label: "Edvaldo"},
	}}}
	u.model.bots.set("", []api.Bot{
		{SessionID: "gerson", Role: "Builds lich", Look: "smith"},
		{SessionID: "cleber", Role: "Reviews lich PRs through review sessions", Look: "king"},
		{SessionID: "davinci", Role: "Draws lich's UI in gockup", Look: "king"},
		{SessionID: "edvaldo", Role: "Releases", Look: "smith"},
	})
	if _, err := u.model.status.apply(backendEvent(api.SessionStatusEvent.Name, api.SessionStatus{ID: "cleber", State: statusBusy}), time.Now()); err != nil {
		t.Fatal(err)
	}
	c := api.Channel{ID: "c1", ProjectID: "p", Name: "launch", First: "gerson", Members: []api.ChannelMember{
		{SessionID: "gerson", Label: "Gerson"}, {SessionID: "cleber", Label: "Cleber"},
		{SessionID: "davinci", Label: "Da Vinci"}, {SessionID: "edvaldo", Label: "Edvaldo"},
	}}
	r.size = image.Pt(300, 420)
	r.draw = func(gtx C, th *ui.Theme) { u.channelMembers(gtx, th, c) }
	// Cleber works, so its status never goes still.
	r.frames(3)
	if !r.showsAll("Builds lich", " · First") {
		t.Fatalf("the top row is not marked First:\n%s", r.drawn())
	}
	writeShot(t, r, "channel-members-order-rest.png")

	from, to := r.at(t, "Cleber"), r.at(t, "Gerson").Sub(f32.Pt(0, 6))
	r.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: from})
	r.frame()
	for k := 1; k <= 6; k++ {
		at := from.Add(to.Sub(from).Mul(float32(k) / 6))
		r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at})
		r.frame()
	}
	r.play(20)
	if u.channels.order.Dragging() != "cleber" {
		t.Fatalf("Cleber's row is not in the air")
	}
	if r.shows(" · First") {
		t.Fatalf("a row is marked First while another is in the air:\n%s", r.drawn())
	}
	writeShot(t, r, "channel-members-order-dragging.png")

	r.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: to})
	r.frame()
	body := f.waitCall(t, "channels.Reorder")
	if !strings.Contains(body, `"members":["cleber","gerson","davinci","edvaldo"]`) {
		t.Fatalf("the drop sent %s", body)
	}
	r.frames(3)
	if r.at(t, " · First").Y > r.at(t, "Gerson").Y {
		t.Fatalf("the panel does not show the dropped order:\n%s", r.drawn())
	}
	writeShot(t, r, "channel-members-order-dropped.png")
}

// A drop the backend refuses puts the rows back in the order the channel
// holds.
func TestARefusedReorderPutsTheMembersBack(t *testing.T) {
	u, r, f := channelFrames(t)
	f.fails = map[string]bool{"channels.Reorder": true}
	u.model.projects = []backend.Project{{ID: "p", Path: "/wt", Sessions: []backend.Session{
		{ID: "atlas", Kind: "claude", Label: "Atlas"}, {ID: "forge", Kind: "codex", Label: "Forge"},
	}}}
	c := api.Channel{ID: "c1", ProjectID: "p", Name: "launch", First: "atlas", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas"}, {SessionID: "forge", Label: "Forge"},
	}}
	r.size = image.Pt(300, 300)
	r.draw = func(gtx C, th *ui.Theme) { u.channelMembers(gtx, th, c) }
	r.settle(t)
	r.dragAcross(r.at(t, "Forge"), r.at(t, "Atlas").Sub(f32.Pt(0, 6)))
	f.waitCall(t, "channels.Reorder")
	deadline := time.Now().Add(5 * time.Second)
	for r.at(t, "Forge").Y < r.at(t, "Atlas").Y {
		if time.Now().After(deadline) {
			t.Fatalf("the refused order stayed:\n%s", r.drawn())
		}
		r.frames(1)
		time.Sleep(time.Millisecond)
	}
}
