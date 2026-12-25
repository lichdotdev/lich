package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// A turn has acted from its first step that is not reading until it ends: a
// read after it keeps it acted, a permission prompt does not end it, and the
// next turn starts unacted again.
func TestStatusLatchesActedPerTurn(t *testing.T) {
	s := newStatusStore()
	now := time.Unix(10_000, 0)
	steps := []struct {
		state, tool, detail string
		want                bool
	}{
		{statusBusy, "", "", false},
		{statusBusy, "Read", "/wt/INSTRUCTIONS.md", false},
		{statusBusy, "Grep", "banner", false},
		{statusBusy, "mcp__lich__channel_read", "", false},
		{statusBusy, "Bash", "go test ./...", true},
		{statusBusy, "Read", "/wt/a.go", true},
		{statusWaiting, "", "", true},
		{statusBusy, "Read", "/wt/b.go", true},
		{statusDone, "", "", false},
		{statusBusy, "Read", "/wt/a.go", false},
		{statusBusy, "mcp__lich__channel_post", "", true},
		{"idle", "", "", false},
	}
	for i, st := range steps {
		if _, err := s.apply(statusEv(t, api.SessionStatus{ID: "seat", State: st.state, Tool: st.tool, Detail: st.detail}), now); err != nil {
			t.Fatal(err)
		}
		if got := s.acted("seat"); got != st.want {
			t.Errorf("step %d (%s %s): acted = %v, want %v", i, st.state, st.tool, got, st.want)
		}
	}
	// A process that dies after acting leaves its next turn unacted.
	for _, st := range []api.SessionStatus{{ID: "seat", State: statusBusy, Tool: "Bash"}, {ID: "seat", State: statusBusy, Tool: "Read"}} {
		if _, err := s.apply(statusEv(t, st), now); err != nil {
			t.Fatal(err)
		}
	}
	s.exited("seat")
	if _, err := s.apply(statusEv(t, api.SessionStatus{ID: "seat", State: statusBusy, Tool: "Read"}), now); err != nil {
		t.Fatal(err)
	}
	if s.acted("seat") {
		t.Error("the turn after an exit starts acted")
	}
}

// A turn restored from the backend's snapshot after a reconnect is shown: the
// steps it ran before are unknown, and a repeat of its tool is no news.
func TestHydratedTurnHasActed(t *testing.T) {
	s := newStatusStore()
	s.hydrate([]backend.TurnState{
		{ID: "waiting-on-sessions", State: statusBusy, Tool: "mcp__lich__wait_for_answer"},
		{ID: "reading", State: statusBusy, Tool: "Read", Detail: "/wt/a.go"},
		{ID: "asking", State: statusWaiting, Reason: "Bash"},
	})
	for _, id := range []string{"waiting-on-sessions", "reading", "asking"} {
		if !s.acted(id) {
			t.Errorf("%s restored mid-turn: acted = false, want true", id)
		}
	}
	if _, err := s.apply(statusEv(t, api.SessionStatus{ID: "reading", State: statusBusy, Tool: "Read", Detail: "/wt/a.go"}), time.Now()); err != nil {
		t.Fatal(err)
	}
	if !s.acted("reading") {
		t.Error("a repeat report cleared the restored turn")
	}
}

// Reading is a file read, a search or one of lich's read-only tools, in
// every provider's words; anything else acts.
func TestReadsEveryProvidersTools(t *testing.T) {
	cases := []struct {
		kind, tool, detail string
		want               bool
	}{
		{"claude", "Read", "/wt/a.go", true},
		{"claude", "Grep", "banner", true},
		{"claude", "Glob", "**/*.go", true},
		{"claude", "ToolSearch", "select:mcp__lich__channel_post", true},
		{"claude", "mcp__lich__channel_read", "", true},
		{"claude", "mcp__lich__list_sessions", "", true},
		{"claude", "mcp__lich__channel_post", "", false},
		{"claude", "mcp__lich__channel_handoff", "", false},
		{"claude", "mcp__lich__channel_reply", "", false},
		{"claude", "mcp__lich__open_session", "", false},
		{"claude", "Edit", "/wt/a.go", false},
		{"claude", "Write", "/wt/a.go", false},
		{"claude", "Bash", "ls", false},
		{"codex", "apply_patch", "/wt/a.go", false},
		{"codex", "mcp__lich__channel_read", "", true},
		{"opencode", "read", "/wt/a.go", true},
		{"opencode", "grep", "banner", true},
		{"opencode", "glob", "*.go", true},
		{"opencode", "lich_channel_read", "", true},
		{"opencode", "lich_channel_post", "", false},
		{"omp", "read", "/wt/a.go", true},
		{"omp", "mcp__lich_channel_read", "", true},
		{"cursor", "Grep", "banner", true},
		{"kiro", "fs_read", "/wt/a.go", true},
		{"kiro", "fs_write", "/wt/a.go", false},
		{"antigravity", "view_file", "/wt/a.go", true},
		{"antigravity", "list_dir", "/wt", true},
		{"antigravity", "call_mcp_tool", "lich/channel_read", true},
		{"antigravity", "call_mcp_tool", "lich/channel_post", false},
		{"antigravity", "call_mcp_tool", "other/channel_read", false},
		{"claude", "TodoWrite", "", true},
		// An ACP chat seat names a call by its kind and the tool in its title.
		{"opencode chat", "read", "Read a.txt", true},
		{"opencode chat", "search", "banner", true},
		{"opencode chat", "think", "", true},
		{"opencode chat", "edit", "a.go", false},
		{"opencode chat", "execute", "ls", false},
		{"opencode chat", "other", "lich_channel_read", true},
		{"opencode chat", "other", "lich_channel_post", false},
		{"omp chat", "other", "mcp__lich_channel_read", true},
		{"cursor chat", "other", "mcp__lich__channel_read", true},
		{"cursor chat", "other", "mcp__lich__channel_handoff", false},
		{"antigravity chat", "call_mcp_tool", "lich/channel_read", true},
		{"kiro chat", "other", "lich/list_sessions", true},
		{"kiro chat", "other", "Spawning agent crew", false},
	}
	for _, tc := range cases {
		if got := reads(sessionTool{Name: tc.tool, Detail: tc.detail}); got != tc.want {
			t.Errorf("%s %q %q reads = %v, want %v", tc.kind, tc.tool, tc.detail, got, tc.want)
		}
	}
}

// A member that only reads shows in the thread nowhere; its first post brings
// its live block in; a member that reads and ends its turn quiet never
// appears. Drawn for a look (LICH_SHOT_DIR), a frame each.
func TestChannelReadingStaysOffTheThread(t *testing.T) {
	now := time.Now()
	u, r, _ := channelFrames(t,
		api.ChannelMessage{ID: 1, Kind: api.MessagePost, Text: "Plan Friday's launch with the team: the banner, the launch post and the socials.", At: now.Add(-time.Minute).Unix()},
	)
	u.model.projects = []backend.Project{{ID: "p", Path: "/wt", Sessions: []backend.Session{
		{ID: "atlas", Kind: "claude", Label: "Atlas"}, {ID: "atlas-seat", Kind: "claude", Label: "Atlas in #launch"},
		{ID: "forge", Kind: "opencode", Label: "Forge"}, {ID: "forge-seat", Kind: "opencode", Label: "Forge in #launch"},
	}}}
	u.model.bots.set("", []api.Bot{{SessionID: "atlas", Role: "Team lead", Look: "king"}, {SessionID: "forge", Role: "Builder", Look: "smith"}})
	u.model.channels.set("", []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: []api.ChannelMember{
		{SessionID: "atlas", Label: "Atlas", Seat: "atlas-seat"}, {SessionID: "forge", Label: "Forge", Seat: "forge-seat"},
	}}})
	report := func(s api.SessionStatus) {
		t.Helper()
		if err := u.model.applyStatus(t.Context(), statusEv(t, s)); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			r.frame()
		}
	}

	report(api.SessionStatus{ID: "atlas-seat", State: statusBusy, Tool: "mcp__lich__channel_read"})
	report(api.SessionStatus{ID: "atlas-seat", State: statusBusy, Tool: "Read", Detail: "/wt/INSTRUCTIONS.md"})
	if r.shows("Reading INSTRUCTIONS.md") {
		t.Errorf("a member only reading shows in the thread:\n%s", r.drawn())
	}
	writeShot(t, r, "channel-reading-1-reading.png")
	// Its face on the rail is then the one sign of its turn.
	if seat, _ := u.model.sessionViewOf("atlas-seat"); seat.acted {
		t.Errorf("a seat that only read has acted")
	} else if mode, ok := cornerWant(&seat); !ok || mode != cornerWork {
		t.Errorf("the reading seat's rail pose = %v %v, want it working", mode, ok)
	}
	thread := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		layout.Flex{}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D { thread(gtx, th); return D{Size: gtx.Constraints.Max} }),
			layout.Rigid(func(gtx C) D {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(channelRailWidth), gtx.Constraints.Max.Y))
				c, _ := u.model.channels.byID("c1")
				u.channelRailBody(gtx, th, c)
				return D{Size: gtx.Constraints.Max}
			}),
		)
	}
	for range 3 {
		r.frame()
	}
	writeShot(t, r, "channel-reading-1-rail.png")
	r.draw = thread

	report(api.SessionStatus{ID: "atlas-seat", State: statusBusy, Tool: "mcp__lich__open_session"})
	report(api.SessionStatus{ID: "atlas-seat", State: statusBusy, Tool: "Read", Detail: "/wt/site/brief.md"})
	if !r.shows("Reading site/brief.md") {
		t.Errorf("a member that acted lacks its live block, read after it included:\n%s", r.drawn())
	}
	writeShot(t, r, "channel-reading-2-acted.png")

	report(api.SessionStatus{ID: "atlas-seat", State: statusDone})
	report(api.SessionStatus{ID: "forge-seat", State: statusBusy, Tool: "read", Detail: "/wt/site/launch-banner.png"})
	if r.shows("Reading site/launch-banner.png") {
		t.Errorf("a member only reading shows in the thread:\n%s", r.drawn())
	}
	report(api.SessionStatus{ID: "forge-seat", State: statusDone})
	writeShot(t, r, "channel-reading-3-quiet.png")
}
