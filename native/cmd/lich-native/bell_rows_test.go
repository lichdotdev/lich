package main

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// bellKinds is every provider a bot may run on.
var bellKinds = []string{"claude", "codex", "antigravity", "opencode", "omp", "crush", "cursor", "kiro"}

// bellWindow is a window with channel c1 of project p: Atlas, seated in a chat,
// and Forge, seated in a terminal.
func bellWindow(t *testing.T, kind string) *window {
	t.Helper()
	u, _, _ := channelFrames(t)
	// opening a session reads its checkout, and its forge, through the model
	u.model.client, u.model.forges = u.client, newForgeStore(u.client, func() {})
	u.model.projects = []backend.Project{{ID: "p", Name: "lich", Path: "/wt", Sessions: []backend.Session{
		{ID: "atlas", Kind: kind, Label: "Atlas"}, {ID: "forge", Kind: kind, Label: "Forge"},
		{ID: "atlas-seat", Kind: kind, Label: "Atlas #launch", View: api.ViewChat},
		{ID: "forge-seat", Kind: kind, Label: "Forge #launch"},
	}}}
	u.model.channels.set("", bellChannel(false))
	u.model.bots.set("", []api.Bot{{SessionID: "atlas", Look: "rei"}, {SessionID: "forge", Look: "batedor"}})
	u.model.closeServices()
	u.model.mu.Lock()
	u.model.active = ""
	u.model.mu.Unlock()
	return u
}

// bellChannel is c1, with Forge's post waiting on the person when posted.
func bellChannel(posted bool) []api.Channel {
	forge := api.ChannelMember{SessionID: "forge", Label: "Forge", Seat: "forge-seat"}
	if posted {
		forge.WaitingOnPerson, forge.WaitPost, forge.WaitText = true, 7, "Do I close the old issues?"
	}
	return []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas", Seat: "atlas-seat"}, forge,
	}}}
}

func bellReport(t *testing.T, u *window, id, state, reason string) {
	t.Helper()
	if err := u.model.applyStatus(t.Context(), statusEv(t, statusEvent{ID: id, State: state, Reason: reason})); err != nil {
		t.Fatal(err)
	}
}

func bellTitles(items []notification) string {
	var out []string
	for _, n := range items {
		out = append(out, n.sessionLabel+" | "+n.ask)
	}
	return strings.Join(out, "; ")
}

// A seat's request and a bot's post both wait in the bell, saying what they
// ask; a seat's finished turn does not, and a bot's own conversation's does.
func TestTheBellListsWhatWaits(t *testing.T) {
	for _, kind := range bellKinds {
		for _, ask := range []string{"npm publish --tag launch", "Which branch?", "Plan the release", ""} {
			u := bellWindow(t, kind)
			bellReport(t, u, "atlas-seat", statusBusy, "")
			bellReport(t, u, "forge", statusDone, "")
			bellReport(t, u, "atlas-seat", statusWaiting, ask)
			bellReport(t, u, "forge-seat", statusDone, "")
			u.model.channels.set("", bellChannel(true))
			items := u.model.notifications()
			want := "tabs.notificationsButton.inChannel | " + ask + "; tabs.notificationsButton.inChannel | Do I close the old issues?; Forge | "
			got := bellTitles(items)
			for _, name := range []string{"Atlas in launch", "Forge in launch"} {
				got = strings.Replace(got, name, "tabs.notificationsButton.inChannel", 1)
			}
			if got != want {
				t.Fatalf("%s %q: the bell holds %q, want %q", kind, ask, got, want)
			}
			if items[0].look != "rei" || items[1].look != "batedor" || items[2].Status != statusDone {
				t.Fatalf("%s: faces and order: %+v", kind, items)
			}
		}
	}
}

func TestTheChannelOnScreenIsLeftOutOfTheBell(t *testing.T) {
	u := bellWindow(t, "claude")
	bellReport(t, u, "atlas-seat", statusWaiting, "go test")
	u.model.channels.set("", bellChannel(true))
	u.model.openChannel("c1")
	if items := u.model.notifications(); len(items) != 0 {
		t.Fatalf("the channel on screen is in the bell: %q", bellTitles(items))
	}
}

// The × takes the row alone: a new request or a new post brings a new one.
func TestADismissedRowComesBackWithANewWait(t *testing.T) {
	u := bellWindow(t, "claude")
	bellReport(t, u, "atlas-seat", statusWaiting, "go test")
	u.model.channels.set("", bellChannel(true))
	for _, n := range u.model.notifications() {
		u.model.dismiss(t.Context(), n.ID)
	}
	u.model.channels.set("", bellChannel(true))
	if items := u.model.notifications(); len(items) != 0 {
		t.Fatalf("dismissed rows are back: %q", bellTitles(items))
	}
	bellReport(t, u, "atlas-seat", statusBusy, "")
	bellReport(t, u, "atlas-seat", statusWaiting, "go test")
	next := bellChannel(true)
	next[0].Members[1].WaitPost = 9
	u.model.channels.set("", next)
	if items := u.model.notifications(); len(items) != 2 {
		t.Fatalf("new waits left %q", bellTitles(items))
	}
}

func TestABellRowOpensWhereItWaits(t *testing.T) {
	u := bellWindow(t, "claude")
	bellReport(t, u, "atlas-seat", statusWaiting, "go test")
	u.model.channels.set("", bellChannel(true))
	items := u.model.notifications()

	u.openNotification(items[0])
	if !u.model.channelsShown() || u.model.channelShown() != "c1" || u.channels.ask.shown["c1"] != "atlas-seat" {
		t.Fatalf("a request opens %q with %q over the composer", u.model.channelShown(), u.channels.ask.shown["c1"])
	}
	u.model.closeServices()
	u.openNotification(items[1])
	if u.model.channelShown() != "c1" || u.channels.quoted["c1"] != 7 {
		t.Fatalf("a post opens %q at message %d", u.model.channelShown(), u.channels.quoted["c1"])
	}
	u.model.closeServices()
	bellReport(t, u, "atlas-seat", statusBusy, "")
	bellReport(t, u, "forge-seat", statusWaiting, "Bash")
	for _, n := range u.model.notifications() {
		if n.ID == "forge-seat" {
			u.openNotification(n)
		}
	}
	if u.model.channelsShown() || u.model.active != "forge-seat" {
		t.Fatalf("a seat in a terminal opens %q, channel %v", u.model.active, u.model.channelsShown())
	}
}

// A server's bot gets in through the same store as a local one.
func TestAServersWaitingPostReachesTheBell(t *testing.T) {
	u := bellWindow(t, "claude")
	u.model.mu.Lock()
	u.model.projects = append(u.model.projects, backend.Project{ID: backend.Key("box", "p2"), Name: "api"})
	u.model.mu.Unlock()
	list := bellChannel(true)
	list[0].ID, list[0].ProjectID = backend.Key("box", "c2"), backend.Key("box", "p2")
	u.model.channels.set("box", list)
	items := u.model.notifications()
	if len(items) != 1 || items[0].projectName != "api" || items[0].host == "" || items[0].channelID != list[0].ID {
		t.Fatalf("the bell holds %+v", items)
	}
}

// Past the window's height the rows scroll and the title stays.
func TestTheBellScrollsUnderItsTitle(t *testing.T) {
	var items []notification
	for i := range 30 {
		items = append(items, notification{ID: fmt.Sprint(i), Status: statusWaiting,
			sessionLabel: strings.Repeat("a very long name ", 6) + fmt.Sprint(i), projectName: "lich", ask: strings.Repeat("ask ", 60)})
	}
	b := &bellMenu{rows: map[string]*ui.Clickable{}, dismiss: map[string]*ui.Clickable{}, tips: map[string]*ui.Tooltip{}}
	var size image.Point
	r := newFrameRig(image.Pt(320, 300), func(gtx C, th *ui.Theme) {
		gtx.Constraints.Min = image.Point{}
		size = b.content(gtx, th, new(ui.Root), items).Size
	})
	r.frames(2)
	if size.Y > 300 || !b.list.Position.BeforeEnd || b.list.Position.Count >= len(items) {
		t.Fatalf("height %d, %d rows drawn, more below %v", size.Y, b.list.Position.Count, b.list.Position.BeforeEnd)
	}
	b.list.ScrollTo(len(items) - 1)
	r.settle(t)
	r.frames(2)
	if b.list.Position.First == 0 || !r.shows("tabs.notificationsButton.title") && !r.shows("Notifications") {
		t.Fatalf("after scrolling: first %d, title shown %v", b.list.Position.First, r.shows("Notifications"))
	}
}

// A post's row wins over the line a channel with news opens at.
func TestABellPostBeatsTheLineOfNews(t *testing.T) {
	u, r, _ := newsFrames(t, 110, 30, newsThread(101, 40)...)
	// opening a session reads its checkout, and its forge, through the model
	u.model.client, u.model.forges = u.client, newForgeStore(u.client, func() {})
	u.model.projects = []backend.Project{{ID: "p", Sessions: []backend.Session{{ID: "s1", Label: "Atlas"}}}}
	u.openNotification(notification{projectID: "p", channelID: "c1", post: 130})
	r.settle(t)
	if got := r.boundsOf(t, "Line 130"); got.Min.Y < 0 || got.Min.Y > r.size.Y/3 {
		t.Errorf("the post stands at %v, not at the thread's top:\n%s", got, r.drawn())
	}
}

// A post's row says its first line and its tooltip the whole of it, neither
// with the marks its markdown is written with; a command keeps its own.
func TestABellPostReadsWithoutItsMarks(t *testing.T) {
	u := bellWindow(t, "claude")
	bellReport(t, u, "atlas-seat", statusWaiting, "ls **/*.go")
	list := bellChannel(true)
	list[0].Members[1].WaitText = "**Ana, which `branch`?**\nmain or dev"
	u.model.channels.set("", list)
	items := u.model.notifications()
	if items[0].ask != "ls **/*.go" || items[1].ask != "Ana, which branch?\nmain or dev" {
		t.Fatalf("asks %q and %q", items[0].ask, items[1].ask)
	}
	if got := items[1].under(); got != "lich · Ana, which branch?" {
		t.Errorf("the row says %q", got)
	}
}
