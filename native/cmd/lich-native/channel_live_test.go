package main

import (
	"encoding/json"
	"image"
	"strconv"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// A member works in a channel while its seat is busy on a turn that acted:
// one block each, the earliest woken first, with the sessions it opened still
// running.
func TestLiveMembersReadTheirSeats(t *testing.T) {
	now := time.Unix(10_000, 0)
	c := api.Channel{ID: "c1", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas", Seat: "atlas-seat"},
		{SessionID: "forge", Label: "Forge", Seat: "forge-seat"},
		{SessionID: "scout", Label: "Scout", Seat: "scout-seat"},
		{SessionID: "quill", Label: "Quill", Seat: "reader"},
		{SessionID: "idle", Label: "Idle"},
	}}
	seats := map[string]sessionView{
		"atlas-seat": {Session: backend.Session{ID: "atlas-seat"}, status: statusBusy, acted: true, age: time.Minute, aged: true},
		"forge-seat": {Session: backend.Session{ID: "forge-seat"}, status: statusBusy, acted: true, age: 2 * time.Minute, aged: true},
		"scout-seat": {Session: backend.Session{ID: "scout-seat"}, status: statusDone},
		"reader":     {Session: backend.Session{ID: "reader"}, status: statusBusy, age: 3 * time.Minute, aged: true},
		"idle":       {Session: backend.Session{ID: "idle"}, status: statusBusy, acted: true, age: time.Hour, aged: true},
	}
	kids := map[string][]sessionView{"atlas-seat": {
		{ID: "w1", status: statusBusy},
		{ID: "w2", status: statusWaiting},
		{ID: "w3", status: statusDone, unread: true},
		{ID: "w4"},
	}}
	view := func(id string) (sessionView, bool) { sv, ok := seats[id]; return sv, ok }
	got := liveMembers(c, view, func(id string) []sessionView { return kids[id] }, now)
	if len(got) != 2 || got[0].member.SessionID != "forge" || got[1].member.SessionID != "atlas" {
		t.Fatalf("live = %+v, want forge then atlas, the seats busy on a turn that acted, earliest woken first", got)
	}
	atlas := got[1]
	if len(atlas.workers) != 2 || atlas.workers[0].ID != "w1" || atlas.workers[1].ID != "w2" {
		t.Errorf("workers = %+v, want w1 and w2, the ones still running or waiting", atlas.workers)
	}
}

// The step is the tool the seat runs, as every provider names it, on the
// path the seat works in; a seat waiting on the sessions it opened says so.
func TestLiveStepReadsEveryProvidersTool(t *testing.T) {
	cases := []struct {
		kind, tool, detail string
		workers            int
		want               string
	}{
		{"claude", "Read", "/wt/site/launch-banner.png", 0, "Reading site/launch-banner.png"},
		{"codex", "apply_patch", "/wt/site/blog/launch.md", 0, "Editing site/blog/launch.md"},
		{"opencode", "read", "/wt/research/pricing.md", 0, "Reading research/pricing.md"},
		{"omp", "bash", "go test ./...", 0, "Running go test ./..."},
		{"crush", "bash", "ls", 0, "Running ls"},
		{"cursor", "Grep", "banner", 0, "Searching banner"},
		{"kiro", "fs_read", "/wt/a.go", 0, "Reading a.go"},
		{"antigravity", "", "", 0, "Working"},
		{"claude", "mcp__lich__wait_for_answer", "", 2, "Waiting on 2 sessions"},
		{"claude", "", "", 1, "Waiting on 1 session"},
	}
	for _, tc := range cases {
		seat := sessionView{path: "/wt",
			Kind: tc.kind}
		if tc.tool != "" {
			seat.tool = sessionTool{Name: tc.tool, Detail: tc.detail}
		}
		if got := liveStep(seat, tc.workers); got != tc.want {
			t.Errorf("%s %q %q with %d workers = %q, want %q", tc.kind, tc.tool, tc.detail, tc.workers, got, tc.want)
		}
	}
}

// Two members at work in a channel draw a block each, at the end of the
// thread: the step their seat is on and the sessions one opened. Drawn for a look (LICH_SHOT_DIR).
func TestChannelBotsWorkingLive(t *testing.T) {
	now := time.Now()
	u, r, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: "Plan Friday's launch with the team: the banner, the launch post and the socials.", At: now.Add(-3 * time.Minute).Unix()},
		api.ChannelMessage{ID: 2, Kind: api.MessageHandoff, Author: "atlas", AuthorLabel: "Atlas", To: "forge", Text: "Fix the banner", At: now.Unix()},
	)
	u.model.projects = []backend.Project{{ID: "p", Path: "/wt", Sessions: []backend.Session{
		{ID: "atlas", Kind: "claude", Label: "Atlas"}, {ID: "atlas-seat", Kind: "claude", Label: "Atlas in #launch"},
		{ID: "forge", Kind: "codex", Label: "Forge"}, {ID: "forge-seat", Kind: "codex", Label: "Forge in #launch"},
		{ID: "w1", Kind: "claude", Label: "Launch post draft", OriginSessionID: "atlas-seat"},
		{ID: "w2", Kind: "claude", Label: "Socials schedule", OriginSessionID: "atlas-seat"},
	}}}
	u.model.bots.set("", []api.Bot{{SessionID: "atlas", Role: "Team lead", Look: "king"}, {SessionID: "forge", Role: "Builder", Look: "smith"}})
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas", Seat: "atlas-seat"}, {SessionID: "forge", Label: "Forge", Seat: "forge-seat"},
	}}})
	for _, s := range []api.SessionStatus{
		{ID: "atlas-seat", State: statusBusy, Tool: "mcp__lich__wait_for_answer"},
		{ID: "forge-seat", State: statusBusy, Tool: "apply_patch", Detail: "/wt/site/banner.svg"},
		{ID: "forge-seat", State: statusBusy, Tool: "Read", Detail: "/wt/site/launch-banner.png"},
		{ID: "w1", State: statusBusy, Tool: "Edit", Detail: "/wt/site/blog/launch.md"},
		{ID: "w2", State: statusBusy, Tool: "Read", Detail: "/wt/research/pricing.md"},
	} {
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := u.model.applyStatus(t.Context(), backend.Event{Name: api.SessionStatusEvent.Name, Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	// The step shimmers while it runs: the screen never goes still.
	for range 3 {
		r.frame()
	}
	for _, want := range []string{"Waiting on 2 sessions", "Launch post draft", "Editing site/blog/launch.md", "Reading site/launch-banner.png"} {
		if !r.shows(want) {
			t.Errorf("the thread lacks %q:\n%s", want, r.drawn())
		}
	}
	writeShot(t, r, "channel-bots-live.png")
}

// A woken member's turn ends in a worked line under its face, still; a member
// that is no bot keeps its provider's mark. Drawn for a look (LICH_SHOT_DIR).
func TestChannelWorkedLineShowsTheFace(t *testing.T) {
	now := time.Now()
	u, r, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: "Fix the launch banner.", At: now.Add(-3 * time.Minute).Unix()},
		api.ChannelMessage{ID: 2, Kind: api.MessageHandoff, Author: "atlas", AuthorLabel: "Atlas", To: "forge", Text: "Fix the banner", At: now.Add(-2 * time.Minute).Unix()},
		api.ChannelMessage{ID: 3, Kind: api.MessageWorked, Author: "forge", AuthorLabel: "Forge", Seconds: 96, At: now.Add(-time.Minute).Unix()},
		api.ChannelMessage{ID: 4, Kind: api.MessageWorked, Author: "scout", AuthorLabel: "Scout", Seconds: 6, At: now.Unix()},
	)
	u.model.projects = []backend.Project{{ID: "p", Path: "/wt", Sessions: []backend.Session{
		{ID: "atlas", Kind: "claude", Label: "Atlas"}, {ID: "forge", Kind: "codex", Label: "Forge"}, {ID: "scout", Kind: "opencode", Label: "Scout"},
	}}}
	u.model.bots.set("", []api.Bot{{SessionID: "atlas", Role: "Team lead", Look: "king"}, {SessionID: "forge", Role: "Builder", Look: "smith"}})
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas"}, {SessionID: "forge", Label: "Forge"}, {SessionID: "scout", Label: "Scout"},
	}}})
	r.settle(t)
	for _, want := range []string{"Forge worked 1m in its session", "Scout worked 6s in its session"} {
		if !r.shows(want) {
			t.Errorf("the thread lacks %q:\n%s", want, r.drawn())
		}
	}
	writeShot(t, r, "channel-worked-face.png")
}

// A member joining or leaving is a line under its face, by the name it had,
// a bot deleted since included. Drawn for a look (LICH_SHOT_DIR).
func TestChannelSaysWhoJoinedAndLeft(t *testing.T) {
	now := time.Now().Unix()
	u, r, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: "Fix the launch banner.", At: now},
		api.ChannelMessage{ID: 2, Kind: api.MessageJoined, Author: "forge", AuthorLabel: "Forge", At: now},
		api.ChannelMessage{ID: 3, Kind: api.MessageLeft, Author: "deleted", AuthorLabel: "Cleber", At: now},
	)
	u.model.projects = []backend.Project{{ID: "p", Path: "/wt", Sessions: []backend.Session{{ID: "forge", Kind: "codex", Label: "Forge"}}}}
	u.model.bots.set("", []api.Bot{{SessionID: "forge", Role: "Builder", Look: "smith"}})
	r.settle(t)
	if !r.showsAll("Forge joined", "Cleber left") {
		t.Errorf("the thread lacks who joined or left:\n%s", r.drawn())
	}
	writeShot(t, r, "channel-joined-left.png")
}

// A member's row in the members panel is its face, name, role and status:
// a bot's look already names it, so no provider mark rides beside it. Drawn
// for a look (LICH_SHOT_DIR).
func TestMemberRowsCarryNoProviderMark(t *testing.T) {
	u, r, _ := channelFrames(t)
	u.model.projects = []backend.Project{{ID: "p", Path: "/wt", Sessions: []backend.Session{
		{ID: "atlas", Kind: "claude", Label: "Atlas"}, {ID: "forge", Kind: "codex", Label: "Forge"}, {ID: "scout", Kind: "opencode", Label: "Scout"},
	}}}
	u.model.bots.set("", []api.Bot{{SessionID: "atlas", Role: "Team lead", Look: "king"}, {SessionID: "forge", Role: "Builder", Look: "smith"}})
	c := api.Channel{ID: "c1", ProjectID: "p", Name: "launch", First: "atlas", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas"}, {SessionID: "forge", Label: "Forge"}, {SessionID: "scout", Label: "Scout"},
	}}
	r.size = image.Pt(280, 360)
	r.draw = func(gtx C, th *ui.Theme) { u.channelMembers(gtx, th, c) }
	r.settle(t)
	if !r.showsAll("Atlas", "Forge", "Scout") {
		t.Fatalf("the panel lacks a member:\n%s", r.drawn())
	}
	writeShot(t, r, "channel-members-no-provider.png")
}

// A long thread takes a column for its scrollbar instead of laying it over
// the messages, whose time stamps end at the right. Drawn for a look
// (LICH_SHOT_DIR).
func TestChannelThreadBarLeavesTheTimesVisible(t *testing.T) {
	at := time.Date(2026, 12, 9, 14, 23, 0, 0, time.Local).Unix()
	stampEdge := func(n int) (int, *frameRig) {
		t.Helper()
		msgs := make([]api.ChannelMessage, n)
		for i := range msgs {
			msgs[i] = api.ChannelMessage{ID: int64(i + 1), Kind: api.MessagePost, Text: "Is the banner done? " + strconv.Itoa(i), At: at}
		}
		_, r, _ := channelFrames(t, msgs...)
		r.settle(t)
		edge := 0
		for _, node := range r.nodes() {
			if node.Desc.Label == "14:23" {
				edge = max(edge, node.Desc.Bounds.Max.X)
			}
		}
		if edge == 0 {
			t.Fatalf("no time stamp drawn:\n%s", r.drawn())
		}
		return edge, r
	}
	short, _ := stampEdge(1)
	long, r := stampEdge(60)
	if long >= short {
		t.Fatalf("a long thread's stamps end at %d, want left of %d, where a short one's do: the bar covers them", long, short)
	}
	writeShot(t, r, "channel-thread-bar.png")
}
