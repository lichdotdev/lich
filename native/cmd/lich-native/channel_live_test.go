package main

import (
	"encoding/json"
	"image"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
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

// A member's own line names a terminal command and keeps it apart for the
// tooltip, under every provider's name for it; any other step reads as it did.
func TestMemberStepOnlyNamesACommand(t *testing.T) {
	command := "cd /wt/assets &&\n\tnpx svgo banner.svg --multipass --pretty --output dist/newsletter-600x200.svg"
	spelled := "cd /wt/assets &&\n" + hunkTab + "npx svgo banner.svg --multipass --pretty --output dist/newsletter-600x200.svg"
	for kind, tool := range map[string]string{
		"claude": "Bash", "codex": "Bash", "antigravity": "run_command", "opencode": "bash",
		"omp": "bash", "crush": "bash", "cursor": "Shell", "kiro": "execute_bash", "acp": "execute",
	} {
		seat := sessionView{Kind: kind, path: "/wt", tool: sessionTool{Name: tool, Detail: command}}
		if words, got := memberStep(seat, 0); words != "Running a command" || got != spelled {
			t.Errorf("%s %q = %q with %q, want the command named and kept whole", kind, tool, words, got)
		}
		if got := liveStep(seat, 0); !strings.HasPrefix(got, "Running cd /wt/assets") {
			t.Errorf("%s %q: liveStep = %q, want the command itself, as a worker's line and the rail say it", kind, tool, got)
		}
	}
	edit := sessionView{path: "/wt", tool: sessionTool{Name: "apply_patch", Detail: "/wt/launch.md"}}
	if words, got := memberStep(edit, 0); words != "Editing launch.md" || got != "" {
		t.Errorf("an edit = %q with %q, want it unchanged and no tooltip", words, got)
	}
}

// liveFrames is a channel whose Atlas is at work on a command right under its
// own message, with a session it opened on another.
func liveFrames(t *testing.T, command string) (*window, *frameRig) {
	t.Helper()
	now := time.Now()
	u, r, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: "Export the banner for the newsletter too.", At: now.Unix()},
		api.ChannelMessage{ID: 2, Kind: api.MessagePost, Author: "atlas", AuthorLabel: "Atlas", Text: "On it.", At: now.Unix()},
	)
	u.model.projects = []backend.Project{{ID: "p", Path: "/wt", Sessions: []backend.Session{
		{ID: "atlas", Kind: "claude", Label: "Atlas"}, {ID: "atlas-seat", Kind: "claude", Label: "Atlas in #launch"},
		{ID: "w1", Kind: "claude", Label: "Socials schedule", OriginSessionID: "atlas-seat"},
	}}}
	u.model.bots.set("", []api.Bot{{SessionID: "atlas", Role: "Team lead", Look: "king"}})
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas", Seat: "atlas-seat"},
	}}})
	for _, s := range []api.SessionStatus{
		{ID: "atlas-seat", State: statusBusy, Tool: "Bash", Detail: command},
		{ID: "w1", State: statusBusy, Tool: "Bash", Detail: "go test ./..."},
	} {
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := u.model.applyStatus(t.Context(), backend.Event{Name: api.SessionStatusEvent.Name, Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		r.frame()
	}
	return u, r
}

// A member on a command says only that it runs one, with the whole command in a
// tooltip over the words; the session under it still spells its own. Drawn for
// a look (LICH_SHOT_DIR).
func TestChannelMemberLine(t *testing.T) {
	command := "cd /home/ana/projects/launch/assets && npx svgo banner.svg --multipass -o dist/newsletter.svg"
	_, r := liveFrames(t, command)
	if !r.shows("Running go test ./...") {
		t.Errorf("the session under the member no longer says its command:\n%s", r.drawn())
	}
	writeShot(t, r, "channel-step.png")
	if r.shows(command) {
		t.Fatalf("the command is drawn before the pointer is over the step:\n%s", r.drawn())
	}
	r.hover(r.at(t, "Running a command"))
	r.now = r.now.Add(time.Second)
	r.frame()
	r.now = r.now.Add(time.Second)
	r.frame()
	if !r.shows(command) {
		t.Errorf("the tooltip lacks the whole command:\n%s", r.drawn())
	}
	writeShot(t, r, "channel-step-tooltip.png")
}

// A narrow window cuts the step and keeps the name and the time whole. Drawn
// for a look (LICH_SHOT_DIR).
func TestChannelMemberLineCutsOnlyTheStep(t *testing.T) {
	u, r := liveFrames(t, "")
	data, err := json.Marshal(api.SessionStatus{ID: "atlas-seat", State: statusBusy, Tool: "Edit", Detail: "/wt/site/blog/2026/friday-launch-announcement-final.md"})
	if err != nil {
		t.Fatal(err)
	}
	if err := u.model.applyStatus(t.Context(), backend.Event{Name: api.SessionStatusEvent.Name, Data: data}); err != nil {
		t.Fatal(err)
	}
	const step = "Editing site/blog/2026/friday-launch-announcement-final.md"
	// A label's semantic bounds are the room it was given, not its glyphs:
	// widths are read between where one starts and the next.
	line := func() (name, words, since int) {
		t.Helper()
		for range 3 {
			r.frame()
		}
		at := r.boundsOf(t, step).Min
		for _, n := range r.nodes() {
			b := n.Desc.Bounds.Min
			switch {
			case n.Desc.Label == "Atlas" && b.Y == at.Y:
				name = b.X
			case n.Desc.Label != "" && b.X > at.X && b.Y == at.Y+2:
				since = b.X
			}
		}
		return name, at.X, since
	}
	wideName, wideWords, wideSince := line()
	r.size.X = 340
	name, words, since := line()
	if words-name != wideWords-wideName {
		t.Errorf("the name takes %d in a narrow column, want %d, whole", words-name, wideWords-wideName)
	}
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	if since-words >= wideSince-wideWords {
		t.Errorf("the step takes %d in a narrow column, want it cut under %d", since-words, wideSince-wideWords)
	}
	if end := since + labelWidth(gtx, r.theme, "0s"); since == 0 || end > r.size.X {
		t.Errorf("the time runs from %d to %d, want it whole inside %d:\n%s", since, end, r.size.X, r.drawn())
	}
	writeShot(t, r, "channel-step-narrow.png")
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

// spanOf is the first and last column, past the margin at each end, where the
// few rows from the top of box are painted over the panel's ground.
func spanOf(img *image.RGBA, box image.Rectangle) (left, right int) {
	const margin, rows = 12, 12
	left, right = img.Rect.Max.X, 0
	for y := box.Min.Y; y < box.Min.Y+rows; y++ {
		ground := img.RGBAAt(margin, y)
		for x := margin; x < img.Rect.Max.X-margin; x++ {
			if img.RGBAAt(x, y) != ground {
				left, right = min(left, x), max(right, x+1)
			}
		}
	}
	return left, right
}

// The talk and the field under it are one column, with a few messages or with
// enough to scroll, in a wide window and a narrow one. The line over the unread
// spans the talk's column. Drawn for a look (LICH_SHOT_DIR).
func TestAChannelsTalkAndItsFieldShareTheirEdges(t *testing.T) {
	for _, width := range []int{rigWindow.X, 600} {
		for _, n := range []int{1, 60} {
			msgs := newsThread(101, n)
			_, r, _ := newsFrames(t, 100, n, msgs...)
			r.size.X = width
			r.settle(t)
			img := renderRig(t, r)
			talkLeft, talkRight := spanOf(img, r.boundsOf(t, i18n.T("bots.channels.newSince")))
			field := r.boundsOf(t, i18n.T("bots.channels.composer", i18n.Args{"name": "launch"}))
			left, right := spanOf(img, field)
			if talkLeft != left || talkRight != right {
				t.Errorf("width %d, %d messages: talk %d..%d, field %d..%d", width, n, talkLeft, talkRight, left, right)
			}
			writeShot(t, r, "channel-edges-"+strconv.Itoa(width)+"-"+strconv.Itoa(n)+".png")
		}
	}
}

// The person's balloons, which end at the right, are never under a thread's
// scrollbar, in a wide window or a narrow one, and stay where they were when
// the talk outgrows the screen. Drawn for a look (LICH_SHOT_DIR).
func TestChannelThreadBarLeavesTheBalloonsVisible(t *testing.T) {
	at := time.Date(2026, 12, 9, 14, 23, 0, 0, time.Local).Unix()
	edgeOf := func(width, n int) int {
		msgs := make([]api.ChannelMessage, n)
		for i := range msgs {
			msgs[i] = api.ChannelMessage{ID: int64(i + 1), ChannelID: "c1", Kind: api.MessagePost, Text: "Is the banner done?", At: at}
		}
		// looked for by its own words: the first of a long thread is off screen
		msgs[n-1].Text = "And the last one?"
		u, r, _ := channelFrames(t, msgs...)
		r.size.X = width
		r.settle(t)
		_, right := spanOf(renderRig(t, r), r.boundsOf(t, "And the last one?"))
		p := u.channels.pane("c1")
		// the frame is 1px to the dp
		bar, margin := int(u.theme.ThinScrollbar(&p.list.Scrollbar).Width()), int(chatPadX)
		if bar > margin || right > r.size.X-margin {
			t.Errorf("width %d, %d messages: a balloon ends at %d, the %dpx margin the %dpx bar lies in starts at %d", width, n, right, margin, bar, r.size.X-margin)
		}
		writeShot(t, r, "channel-thread-bar-"+strconv.Itoa(width)+".png")
		return right
	}
	for _, width := range []int{rigWindow.X, 600} {
		if short, long := edgeOf(width, 1), edgeOf(width, 60); long != short {
			t.Fatalf("width %d: the balloons end at %d in a long thread and at %d in a short one", width, long, short)
		}
	}
}
