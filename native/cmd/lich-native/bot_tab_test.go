package main

import (
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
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
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

func TestBotNextTakesTheSoonestRoutine(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local)
	bot := api.Bot{Routines: []api.Routine{
		{Name: "Morning triage", Next: now.Add(23 * time.Hour).Unix()},
		{Name: "Never"},
		{Name: "Heartbeat", Next: now.Add(12 * time.Minute).Unix()},
	}}
	if got := botNext(bot, now); got != "Next: Heartbeat in 12m" {
		t.Errorf("next = %q", got)
	}
	bot.PausedUntil = now.Add(time.Hour).Unix()
	if got := botNext(bot, now); got != "" {
		t.Errorf("a paused bot says %q", got)
	}
	if got := botNext(api.Bot{Routines: []api.Routine{{Name: "Never"}}}, now); got != "" {
		t.Errorf("a bot with nothing due says %q", got)
	}
}

// The usage row cuts its sentence around the limit to put the field there, so
// every language must name the limit exactly once.
func TestUsageNamesTheLimitOnceInEveryLanguage(t *testing.T) {
	for _, l := range i18n.Locales {
		text := i18n.In(l, "bots.tab.usage", i18n.Args{"count": 14, "limit": "{limit}"})
		if strings.Count(text, "{limit}") != 1 || !strings.Contains(text, "14") {
			t.Errorf("%s: usage %q", l, text)
		}
	}
}

// A press on a routine's ▶ runs it and leaves the form shut: the row's own
// click, under the ▶, opened it for editing.
func TestRoutineRunButtonDoesNotEdit(t *testing.T) {
	tab := &botTab{session: func(string) (sessionView, bool) { return sessionView{}, false }}
	r := api.Routine{ID: "r1", Name: "Review PRs", Every: 30}
	bot := api.Bot{SessionID: "s1", Routines: []api.Routine{r}}
	var root ui.Root
	var edits, runs int
	rig := newFrameRig(image.Pt(400, 44), func(gtx C, th *ui.Theme) {
		row := tab.row(r.ID)
		if row.edits(gtx) {
			edits++
		}
		if row.run.Clicked(gtx) {
			runs++
		}
		tab.routineRow(gtx, th, &root, "s1", bot, r)
	})
	rig.frame()
	rig.click(t, rig.smallestClickIn(t, image.Rect(345, 0, 377, 44)))
	if runs != 1 || edits != 0 {
		t.Fatalf("a press on ▶: runs=%d edits=%d, want one run and no edit", runs, edits)
	}
	rig.click(t, rig.at(t, "Review PRs"))
	if edits != 1 {
		t.Fatalf("a press on the row: edits=%d, want one", edits)
	}
}

// The Files sub-tab lists the bot's notes, then its skills under a label;
// a click on a skill opens its SKILL.md on the stage.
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
	for _, want := range []string{"INSTRUCTIONS.md", "SKILLS", "release", "Cut a release"} {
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

// botCalls is a backend that records the bots.SetRole, bots.SetLimit and
// bots.SetGit requests it gets.
func botCalls(t *testing.T) (*backend.Client, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if name := strings.TrimPrefix(r.URL.Path, "/rpc/"); name == api.BotsSetRole.Name || name == api.BotsSetLimit.Name || name == api.BotsSetGit.Name {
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
	tab := &botTab{client: func(string) *backend.Client { return c }, ctx: t.Context(), fail: func(error) {}}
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
