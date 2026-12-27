package main

import (
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

func TestBotAsleepNamesTheSoonestRoutine(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local)
	bot := api.Bot{Routines: []api.Routine{
		{Name: "Morning triage", Next: now.Add(23 * time.Hour).Unix()},
		{Name: "Never"},
		{Name: "Heartbeat", Next: now.Add(12 * time.Minute).Unix()},
	}}
	if got := botAsleep(bot, now); got != "Asleep · Heartbeat in 12m" {
		t.Errorf("asleep = %q", got)
	}
	if got := botAsleep(api.Bot{Routines: []api.Routine{{Name: "Never"}}}, now); got != "Asleep" {
		t.Errorf("a bot with nothing due says %q", got)
	}
}

// The header's one line says what the bot does now, a pause first and with its
// reason, since no banner says it anymore.
func TestBotStateSaysWhatItDoesNow(t *testing.T) {
	now := time.Now()
	later := now.Add(time.Hour).Unix()
	due := []api.Routine{{Name: "Heartbeat", Next: now.Add(12 * time.Minute).Unix()}}
	busy := sessionView{status: statusBusy, aged: true, age: 2 * time.Minute}
	th := testTheme()
	for _, c := range []struct {
		name  string
		bot   api.Bot
		sv    sessionView
		want  string
		amber bool
	}{
		{"a routine runs in the bot's chat", api.Bot{Running: "Heartbeat"}, busy, "Working on Heartbeat · 2m", false},
		{"a routine runs in its own session", api.Bot{Running: "Triage", Routines: []api.Routine{{Name: "Triage", Seat: "seat"}}}, sessionView{}, "Working on Triage · 5m", false},
		{"a turn of the person's", api.Bot{}, busy, "Working · 2m", false},
		{"it waits on the person", api.Bot{Running: "Heartbeat", RunState: api.RunWaiting}, sessionView{status: statusWaiting}, "Waiting for you", true},
		{"at rest", api.Bot{}, sessionView{status: statusDone}, "Asleep", false},
		{"the day's limit", api.Bot{PausedUntil: later, PausedReason: api.PausedLimit, DailyLimit: 3, Routines: due}, busy, "Paused until midnight · 3 of 3 runs today", true},
		{"the limit raised while paused", api.Bot{PausedUntil: later, PausedReason: api.PausedLimit, DailyLimit: 60}, busy, "Paused until midnight · 3 of 60 runs today", true},
		{"paused, its run waiting on the person", api.Bot{PausedUntil: later, PausedReason: api.PausedLimit, DailyLimit: 3, Running: "Heartbeat", RunState: api.RunWaiting}, sessionView{}, "Waiting for you", true},
		{"failures in a row", api.Bot{PausedUntil: later, PausedReason: api.PausedFailures, Failures: 5}, sessionView{}, "Paused after 5 failed runs: gh: not logged in", true},
	} {
		tab := &botTab{
			session: func(id string) (sessionView, bool) {
				return sessionView{status: statusBusy, aged: true, age: 5 * time.Minute}, id == "seat"
			},
			history: []api.RoutineRun{{Outcome: api.RunQuiet, Summary: "ok", Started: now.Unix()}, {Outcome: api.RunSkipped, Started: now.Unix()},
				{Outcome: api.RunFailed, Summary: "gh: not logged in\nrun gh auth login", Started: now.Unix()}, {Outcome: api.RunQuiet, Started: now.Unix()}},
		}
		got := tab.stateOf(th, c.bot, c.sv, now)
		if got.text != c.want || (got.ink == th.ToneWait) != c.amber {
			t.Errorf("%s: %q amber=%v, want %q amber=%v", c.name, got.text, got.ink == th.ToneWait, c.want, c.amber)
		}
	}
}

// pageRig draws the whole tab of bot over a backend that records its calls.
func pageRig(t *testing.T, size image.Point, bot api.Bot) (*botTab, *frameRig, func() []string) {
	t.Helper()
	c, calls := botCalls(t)
	bots := new(botsStore)
	bots.set("", []api.Bot{bot})
	tab := &botTab{
		bots: bots, artifacts: newArtifactsTab(new(artifactStore)), providers: newProviderBook(nil, func() {}),
		client: func(string) *backend.Client { return c }, ctx: t.Context(), fail: func(error) {}, invalidate: func() {},
		session: func(id string) (sessionView, bool) {
			return sessionView{ID: "s1", Label: "Atlas", Kind: "claude", projectID: "p1"}, id == "s1"
		},
		channels: func(string) []api.Channel { return nil }, seatOf: func(string) (api.Channel, api.ChannelMember, bool) {
			return api.Channel{}, api.ChannelMember{}, false
		},
		gitLab: func(string) bool { return false }, newBot: func() {}, nextLook: func() string { return "king" },
	}
	var root ui.Root
	rig := newFrameRig(size, func(gtx C, th *ui.Theme) { tab.layout(gtx, th, &root, "s1") })
	rig.frame()
	return tab, rig, calls
}

func noSession(string) (sessionView, bool) { return sessionView{}, false }

func waitCall(t *testing.T, calls func() []string, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if got := calls(); len(got) > 0 && strings.HasPrefix(got[len(got)-1], want) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("calls %q, want the last to be %s", calls(), want)
}

// One page holds what the tab is used for, with no sub-tabs; the gear opens
// what the bot is set to, and the way back returns.
func TestBotPageAndItsSettings(t *testing.T) {
	_, rig, calls := pageRig(t, image.Pt(484, 1000), api.Bot{SessionID: "s1", Role: "Team lead", Look: "king", DailyLimit: 48,
		Routines: []api.Routine{{ID: "r1", SessionID: "s1", Name: "Heartbeat", Every: 30, Prompt: "look"}}})
	for _, want := range []string{"Atlas", "Team lead", "Asleep", "Today", "No runs yet today.", "Routines", "Heartbeat", "Add routine"} {
		rig.at(t, want)
	}
	for _, gone := range []string{"Git", "Channels", "Remove bot role"} {
		if rig.shows(gone) {
			t.Errorf("the page shows %q", gone)
		}
	}
	gear := rig.smallestClickIn(t, image.Rect(440, 0, 484, 80))
	rig.click(t, gear)
	rig.frame()
	for _, want := range []string{"Atlas settings", "Name", "Role", "Runs on", "Daily limits", "Runs", "0 used today", "Git", "Push branches"} {
		rig.at(t, want)
	}
	rig.click(t, rig.at(t, "Remove bot role"))
	waitCall(t, calls, api.BotsSetRole.Name+` [{"sessionId":"s1","role":""}]`)
}

// The settings or a form left open when the role goes do not come back with
// the next role the session takes.
func TestBotTabForgetsItsPageWithTheRole(t *testing.T) {
	bot := api.Bot{SessionID: "s1", Role: "Team lead", DailyLimit: 48}
	for name, open := range map[string]func(*botTab){
		"settings": func(tab *botTab) { tab.openSettings() },
		"form":     func(tab *botTab) { tab.form.start(api.Routine{}) },
	} {
		tab, rig, _ := pageRig(t, image.Pt(484, 1000), bot)
		open(tab)
		rig.frame()
		if rig.shows("Add routine") {
			t.Fatalf("%s: did not open", name)
		}
		tab.bots.set("", nil)
		rig.frame()
		tab.bots.set("", []api.Bot{bot})
		rig.frame()
		if !rig.shows("Add routine") {
			t.Errorf("%s: open again for the new role", name)
		}
	}
}

// A paused bot whose run waits on the person says so first and keeps Resume,
// since the pause still holds; once answered, the line says the pause again.
func TestPausedBotWaitingKeepsResume(t *testing.T) {
	bot := api.Bot{SessionID: "s1", Role: "Team lead", DailyLimit: 48, Running: "Heartbeat", RunState: api.RunWaiting,
		PausedUntil: time.Now().Add(time.Hour).Unix(), PausedReason: api.PausedLimit}
	tab, rig, _ := pageRig(t, image.Pt(484, 1000), bot)
	const paused = "Paused until midnight · 0 of 48 runs today"
	if !rig.shows("Waiting for you") || !rig.shows("Resume") || rig.shows(paused) {
		t.Errorf("waiting: drew %q, want the wait beside Resume", rig.drawn())
	}
	bot.RunState = api.RunRunning
	tab.bots.set("", []api.Bot{bot})
	rig.frame()
	if rig.shows("Waiting for you") || !rig.shows("Resume") || !rig.shows(paused) {
		t.Errorf("answered: drew %q, want the pause and why beside Resume", rig.drawn())
	}
}

// A long name leaves the role its place in the narrowest dock.
func TestBotHeadKeepsTheRoleBesideALongName(t *testing.T) {
	tab := &botTab{}
	tab.session = func(string) (sessionView, bool) {
		return sessionView{Label: "Release notes and changelog keeper of every repository"}, true
	}
	var root ui.Root
	rig := newFrameRig(image.Pt(304, 100), func(gtx C, th *ui.Theme) {
		tab.head(gtx, th, &root, "s1", api.Bot{Role: "Team lead", Look: "king"})
	})
	rig.frame()
	for _, n := range rig.nodes() {
		if n.Desc.Label == "Team lead" && n.Desc.Bounds.Dx() > 40 {
			return
		}
	}
	t.Error("the role has no room beside a long name")
}

// A routine's row opens its form, which holds what the row's ▶ and ⋯ held:
// Run now, off while the form has changes it would not run, and Delete.
func TestRoutineOpensItsFormToRunOrDelete(t *testing.T) {
	tab, rig, calls := pageRig(t, image.Pt(484, 700), api.Bot{SessionID: "s1", DailyLimit: 48,
		Routines: []api.Routine{{ID: "r1", SessionID: "s1", Name: "Review PRs", Every: 45, Prompt: "look"}}})
	open := func() {
		rig.click(t, rig.at(t, "Review PRs"))
		rig.frame()
		if !tab.form.open || tab.form.value.Text() != "45m" {
			t.Fatalf("a click on the row: open=%v value=%q, want its form", tab.form.open, tab.form.value.Text())
		}
	}
	open()
	tab.form.prompt.SetText("look twice")
	rig.frame()
	rig.click(t, rig.at(t, "Run now"))
	if !tab.form.open || len(calls()) != 0 {
		t.Fatalf("Run now ran a routine other than the form's: open=%v calls=%q", tab.form.open, calls())
	}
	tab.form.prompt.SetText("look")
	rig.frame()
	rig.click(t, rig.at(t, "Run now"))
	waitCall(t, calls, api.BotsRunNow.Name)
	if !tab.form.open {
		t.Error("Run now left the page, whose last runs show the run")
	}
	rig.frame()
	rig.click(t, rig.at(t, "Delete"))
	waitCall(t, calls, api.BotsDeleteRoutine.Name)
}

// What the bot knows lists its notes, then its skills, each marked as one; a
// click on a skill opens its SKILL.md on the stage.
func TestBotFilesListNotesThenSkillsAndOpenOne(t *testing.T) {
	arts := newArtifactsTab(new(artifactStore))
	var staged []string
	arts.stage = func(_ string, f backend.Artifact) { staged = append(staged, f.Path) }
	tab := &botTab{artifacts: arts, id: "s1", home: api.BotFiles{
		Files:  []api.Artifact{{Name: "INSTRUCTIONS.md", Path: "/home/bot/INSTRUCTIONS.md", Modified: 1}},
		Skills: []api.BotSkill{{Name: "release", Description: "Cut a release", Path: "/home/bot/skills/release/SKILL.md"}},
	}}
	var root ui.Root
	rig := newFrameRig(image.Pt(400, 200), func(gtx C, th *ui.Theme) {
		rows := tab.homeRows(th, &root, "s1")
		children := make([]layout.FlexChild, len(rows))
		for i, r := range rows {
			children[i] = layout.Rigid(r)
		}
		layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	rig.frame()
	for _, want := range []string{"INSTRUCTIONS.md", "release", "Cut a release", "skill"} {
		rig.at(t, want)
	}
	rig.click(t, rig.at(t, "Cut a release"))
	if want := []string{"/home/bot/skills/release/SKILL.md"}; strings.Join(staged, ",") != strings.Join(want, ",") {
		t.Fatalf("staged %v, want %v", staged, want)
	}
}

// The role field follows the store: a role set elsewhere (set_bot_role, an
// agent) shows in it, unless the person is typing in the field.
func TestRoleFieldFollowsTheStoreUnlessEdited(t *testing.T) {
	tab := &botTab{}
	bot := api.Bot{SessionID: "s1", Role: "Release Spamer"}
	tab.follow("s1", bot)
	focus := false
	rig := newFrameRig(image.Pt(400, 44), func(gtx C, th *ui.Theme) {
		if focus {
			gtx.Execute(key.FocusCmd{Tag: &tab.role})
		}
		tab.syncRole(gtx, bot.Role)
		th.Input(&tab.role, "").Layout(gtx)
	})
	rig.frame()
	bot.Role = "Release manager"
	rig.frame()
	if got := tab.role.Text(); got != "Release manager" {
		t.Fatalf("role field %q after the store changed, want %q", got, "Release manager")
	}
	focus = true
	rig.frame()
	tab.role.SetText("Release ma")
	bot.Role = "Someone else"
	rig.frame()
	if got := tab.role.Text(); got != "Release ma" {
		t.Fatalf("role field %q while edited, want the person's text kept", got)
	}
}

// The daily limit field follows the store the same way: a limit set elsewhere
// shows in it, unless the person is typing in the field.
func TestLimitFieldFollowsTheStoreUnlessEdited(t *testing.T) {
	tab := &botTab{}
	bot := api.Bot{SessionID: "s1", DailyLimit: 50}
	tab.follow("s1", bot)
	focus := false
	rig := newFrameRig(image.Pt(400, 44), func(gtx C, th *ui.Theme) {
		if focus {
			gtx.Execute(key.FocusCmd{Tag: &tab.limit})
		}
		tab.syncLimit(gtx, bot.DailyLimit)
		th.Input(&tab.limit, "").Layout(gtx)
	})
	rig.frame()
	bot.DailyLimit = 80
	rig.frame()
	if got := tab.limit.Text(); got != "80" {
		t.Fatalf("limit field %q after the store changed, want %q", got, "80")
	}
	focus = true
	rig.frame()
	tab.limit.SetText("12")
	bot.DailyLimit = 30
	rig.frame()
	if got := tab.limit.Text(); got != "12" {
		t.Fatalf("limit field %q while edited, want the person's text kept", got)
	}
}

// botCalls is a backend that records the requests that change a bot.
func botCalls(t *testing.T) (*backend.Client, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var got []string
	changes := []string{api.BotsSetRole.Name, api.BotsSetLimit.Name, api.BotsSetSpendLimit.Name, api.BotsSetGit.Name, api.BotsRunNow.Name, api.BotsDeleteRoutine.Name}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if name := strings.TrimPrefix(r.URL.Path, "/rpc/"); slices.Contains(changes, name) {
			mu.Lock()
			got = append(got, name+" "+string(body))
			mu.Unlock()
		}
		_, _ = w.Write([]byte("null"))
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	return backend.New(backend.Runtime{Port: port, Token: "tok"}), func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), got...)
	}
}

// A field the person clicks into and leaves without typing sends nothing: a
// role or limit an agent set meanwhile stays, and the field then shows it.
// What the person does type is still sent.
func TestUntouchedFieldKeepsWhatTheAgentSet(t *testing.T) {
	c, calls := botCalls(t)
	tab := &botTab{client: func(string) *backend.Client { return c }, ctx: t.Context(), fail: func(error) {}, session: noSession}
	bot := api.Bot{SessionID: "s1", Role: "A", DailyLimit: 50}
	tab.follow("s1", bot)
	var focus *widget.Editor
	refocus := false
	rig := newFrameRig(image.Pt(400, 88), func(gtx C, th *ui.Theme) {
		if refocus {
			gtx.Execute(key.FocusCmd{Tag: focus})
			refocus = false
		}
		tab.handle(gtx, "s1", bot)
		layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(th.Input(&tab.role, "").Layout),
			layout.Rigid(th.Input(&tab.limit, "").Layout),
		)
	})
	move := func(to *widget.Editor) {
		focus, refocus = to, true
		rig.frame()
		rig.frame()
	}
	rig.frame()
	for _, field := range []*widget.Editor{&tab.role, &tab.limit} {
		move(field)
		bot.Role, bot.DailyLimit = bot.Role+"B", bot.DailyLimit+1
		move(nil)
	}
	if got, want := tab.role.Text(), bot.Role; got != want {
		t.Errorf("role field %q, want the agent's %q", got, want)
	}
	if got, want := tab.limit.Text(), strconv.Itoa(bot.DailyLimit); got != want {
		t.Errorf("limit field %q, want the agent's %q", got, want)
	}
	move(&tab.role)
	tab.role.SetText("Typed")
	move(nil)
	want := api.BotsSetRole.Name + ` [{"sessionId":"s1","role":"Typed"}]`
	deadline := time.Now().Add(5 * time.Second)
	for len(calls()) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := calls(); len(got) != 1 || strings.TrimSpace(got[0]) != want {
		t.Fatalf("sent %q, want only %q", got, want)
	}
}

// A channel on the Bot tab is named by its members' faces, as in the sidebar.
func TestASeatRowWearsItsChannelsFaces(t *testing.T) {
	tab, rig, _ := pageRig(t, image.Pt(484, 1000), api.Bot{SessionID: "s1", Role: "Team lead", Look: "king"})
	launch := api.Channel{ID: "c1", Name: "launch", Members: []api.ChannelMember{{SessionID: "s1"}, {SessionID: "s2"}}}
	tab.channels = func(string) []api.Channel { return []api.Channel{launch} }
	tab.thread = func(string) ([]api.ChannelMessage, bool) { return nil, true }
	var worn []string
	tab.looks = func(c api.Channel) []string { worn = append(worn, c.ID); return []string{"king", "smith"} }
	rig.frame()
	if !rig.shows("launch") || !slices.Contains(worn, "c1") {
		t.Errorf("the row asked the faces of %q:\n%s", worn, rig.drawn())
	}
}
