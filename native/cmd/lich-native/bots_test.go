package main

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

func TestParseRoutineWhen(t *testing.T) {
	cases := []struct {
		in    string
		every int
		clock string
		ok    bool
	}{
		{"30m", 30, "", true},
		{"2h", 120, "", true},
		{"1h30", 90, "", true},
		{" 1H30M ", 90, "", true},
		{"09:00", 0, "09:00", true},
		{"9:05", 0, "09:05", true},
		{"30", 0, "", false},
		{"30s", 0, "", false},
		{"25:00", 0, "", false},
		{"", 0, "", false},
	}
	for _, c := range cases {
		every, clock, ok := parseRoutineWhen(c.in)
		if every != c.every || clock != c.clock || ok != c.ok {
			t.Errorf("parseRoutineWhen(%q) = %d, %q, %v; want %d, %q, %v", c.in, every, clock, ok, c.every, c.clock, c.ok)
		}
	}
}

func TestRoutineFromForm(t *testing.T) {
	full := routineFields{name: " Triage ", mode: routineEvery, value: "1h", days: []int{1, 3}, from: "09:00", to: " 18:00", prompt: " look at issues "}
	r, ok := routineFromForm("s1", "r1", full)
	if !ok {
		t.Fatal("a complete form must make a routine")
	}
	want := api.Routine{ID: "r1", SessionID: "s1", Name: "Triage", Every: 60, Days: []int{1, 3}, ActiveFrom: "09:00", ActiveTo: "18:00", Prompt: "look at issues"}
	if r.ID != want.ID || r.SessionID != want.SessionID || r.Name != want.Name || r.Every != want.Every ||
		!slices.Equal(r.Days, want.Days) || r.ActiveFrom != want.ActiveFrom || r.ActiveTo != want.ActiveTo || r.Prompt != want.Prompt {
		t.Fatalf("routine = %+v, want %+v", r, want)
	}
	at := full
	at.mode, at.value = routineAt, "9:30"
	if r, ok := routineFromForm("s1", "", at); !ok || r.Clock != "09:30" || r.Every != 0 {
		t.Fatalf("At 9:30 = %+v, %v", r, ok)
	}
	for name, change := range map[string]func(*routineFields){
		"no name":        func(f *routineFields) { f.name = "" },
		"no prompt":      func(f *routineFields) { f.prompt = " " },
		"bad interval":   func(f *routineFields) { f.value = "soon" },
		"clock in Every": func(f *routineFields) { f.value = "09:00" },
		"interval in At": func(f *routineFields) { f.mode = routineAt },
		"no day":         func(f *routineFields) { f.days = []int{} },
		"half hours":     func(f *routineFields) { f.to = "" },
		"bad hour":       func(f *routineFields) { f.from = "9am" },
	} {
		f := full
		change(&f)
		if _, ok := routineFromForm("s1", "", f); ok {
			t.Errorf("%s: form made a routine", name)
		}
	}
}

func TestEventRoutineFromForm(t *testing.T) {
	ev := routineFields{name: "A pull request opens", mode: api.EventPROpened, value: " 5 ", days: []int{1}, from: "09:00", to: "18:00",
		prompt: " review it ", check: "true", base: " main ", label: "bug"}
	r, ok := routineFromForm("s1", "", ev)
	want := api.RoutineFilter{Base: "main", Label: "bug"}
	if !ok || r.Event != api.EventPROpened || r.Every != 5 || r.Filter != want || r.Prompt != "review it" {
		t.Fatalf("event routine = %+v, %v", r, ok)
	}
	if r.Days != nil || r.ActiveFrom != "" || r.Check != "" {
		t.Fatalf("an event routine carried schedule fields: %+v", r)
	}
	for name, value := range map[string]string{"zero": "0", "words": "soon", "duration": "2m"} {
		f := ev
		f.value = value
		if _, ok := routineFromForm("s1", "", f); ok {
			t.Errorf("%s interval %q made an event routine", name, value)
		}
	}
	var form routineForm
	form.start(api.Routine{ID: "r1", Name: "x", Event: api.EventIssueOpened, Every: 3, Filter: api.RoutineFilter{Drafts: true}})
	if form.mode != api.EventIssueOpened || form.value.Text() != "3" || form.skipDrafts.Value {
		t.Fatalf("editing opened on mode %q, value %q, skip drafts %v", form.mode, form.value.Text(), form.skipDrafts.Value)
	}
	form.start(api.Routine{})
	if form.mode != routineEvery || form.value.Text() != "30m" {
		t.Fatalf("a new routine opened on %q, %q, want every 30m", form.mode, form.value.Text())
	}
	form.pick(api.EventPRComment)
	if form.value.Text() != strconv.Itoa(api.EventEveryDefault) || !form.skipDrafts.Value {
		t.Fatalf("a new event suggests %q, skip drafts %v", form.value.Text(), form.skipDrafts.Value)
	}
}

// Trying another way to wake the routine keeps what was typed for the first,
// and an event left without a name takes the event's.
func TestRoutineWakesKeepWhatWasTyped(t *testing.T) {
	var form routineForm
	form.start(api.Routine{ID: "r1", Name: "Heartbeat", Every: 45, Prompt: "look"})
	form.pick(routineAt)
	if form.value.Text() != "09:00" {
		t.Errorf("At suggests %q", form.value.Text())
	}
	form.pick(api.EventChecksFailed)
	form.value.SetText("7")
	form.pick(api.EventIssueOpened)
	if form.value.Text() != "7" || form.wakes.Value != routineOnEvent {
		t.Errorf("another event: looks every %q, wakes %q; want the 7 kept", form.value.Text(), form.wakes.Value)
	}
	if r, ok := form.routine("s1"); !ok || r.Name != "Heartbeat" || r.Event != api.EventIssueOpened {
		t.Errorf("event routine = %+v, %v, want its own name kept", r, ok)
	}
	form.name.SetText("")
	if r, _ := form.routine("s1"); r.Name != "An issue opens" {
		t.Errorf("an event with no name is called %q", r.Name)
	}
	form.pick(routineEvery)
	if form.value.Text() != "45m" {
		t.Errorf("back on Every: %q, want the 45m it had", form.value.Text())
	}
}

// A filter the picked event does not take is not saved: the form hides it, and
// nothing that event finds would ever pass it.
func TestRoutineDropsTheFilterItsEventDoesNotTake(t *testing.T) {
	filter := api.RoutineFilter{Base: "main", Label: "bug", Drafts: true}
	for _, event := range api.RoutineEvents {
		want := filter
		switch event {
		case api.EventIssueOpened:
			want = api.RoutineFilter{Label: "bug"}
		case api.EventRunFinished:
			want = api.RoutineFilter{Base: "main", Label: "bug"}
		}
		var form routineForm
		form.start(api.Routine{ID: "r1", Name: "Triage", Prompt: "look", Every: 5, Event: api.EventPROpened, Filter: filter})
		form.pick(event)
		if r, ok := form.routine("s1"); !ok || r.Filter != want {
			t.Errorf("%s saves %+v, %v, want %+v", event, r.Filter, ok, want)
		}
	}
}

// An event's form asks only what that event can be narrowed by, and never the
// days and hours of a schedule.
func TestEventFormAsksWhatTheEventTakes(t *testing.T) {
	for _, event := range api.RoutineEvents {
		want := []string{"Only", "Base branch, any", "Label, any", "Skip drafts"}
		switch event {
		case api.EventIssueOpened:
			want = []string{"Only", "Label, any"}
		case api.EventRunFinished:
			want = []string{"Only", "Branch, any", "Workflow, any"}
		}
		var form routineForm
		form.start(api.Routine{})
		form.pick(event)
		var root ui.Root
		rig := newFrameRig(image.Pt(484, 900), func(gtx C, th *ui.Theme) { ui.Stack(4, form.fields(th, &root)...)(gtx) })
		rig.frame()
		var got []string
		for _, l := range []string{"Only", "Base branch, any", "Branch, any", "Label, any", "Workflow, any", "Skip drafts", "Days", "Hours"} {
			if rig.shows(l) {
				got = append(got, l)
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s asks %q, want %q", event, got, want)
		}
	}
}

// The page opens on the day's newest runs, down to one the person unfolded,
// and shows the rest when asked.
func TestTodayOpensOnItsNewestRuns(t *testing.T) {
	runs := make([]api.RoutineRun, 14)
	for i := range runs {
		runs[i].ID = int64(100 - i)
	}
	tab := &botTab{}
	if got := tab.shownRuns(runs); got != runsShown {
		t.Errorf("opens on %d runs, want %d", got, runsShown)
	}
	tab.opened = runs[8].ID
	if got := tab.shownRuns(runs); got != 9 {
		t.Errorf("shows %d runs with the ninth unfolded, want it kept", got)
	}
	tab.allRuns = true
	if got := tab.shownRuns(runs); got != len(runs) {
		t.Errorf("shows %d runs once asked for the rest, want %d", got, len(runs))
	}
}

func TestRunWords(t *testing.T) {
	for _, c := range []struct{ outcome, said, want string }{
		{api.RunReported, "CI is red", "CI is red"},
		{api.RunReported, "", "It said nothing."},
		{api.RunQuiet, "", "Nothing new"},
		{api.RunSkipped, "", "Skipped"},
		{api.RunFailed, "gh: not logged in", "Failed: gh: not logged in"},
		{api.RunWaiting, "", "Waiting for you"},
		{api.RunRunning, "", "Working"},
		{api.RunStopped, "half", "Stopped · half"},
	} {
		if got := runWords(api.RoutineRun{Outcome: c.outcome}, c.said); got != c.want {
			t.Errorf("%s %q reads %q, want %q", c.outcome, c.said, got, c.want)
		}
	}
}

func TestRoutineFormDaysRoundTrip(t *testing.T) {
	var f routineForm
	f.start(api.Routine{})
	if got := f.picked(); !slices.Equal(got, []int{1, 2, 3, 4, 5}) {
		t.Fatalf("a new routine runs %v, want the weekdays", got)
	}
	f.start(api.Routine{ID: "r1", Every: 30})
	if got := f.picked(); got != nil {
		t.Fatalf("a routine with no days opens on every day, picked %v", got)
	}
	f.start(api.Routine{ID: "r1", Clock: "08:00", Days: []int{0, 6}})
	if got := f.picked(); !slices.Equal(got, []int{0, 6}) || f.mode != routineAt || f.value.Text() != "08:00" {
		t.Fatalf("weekend at 8: picked %v, mode %q, value %q", got, f.mode, f.value.Text())
	}
}

func TestDaysLabel(t *testing.T) {
	names := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	for _, c := range []struct {
		days []int
		want string
	}{
		{[]int{1, 2, 3, 4, 5}, "Mon–Fri"},
		{[]int{1, 3}, "Mon, Wed"},
		{[]int{6, 0}, "Sat, Sun"},
		{[]int{5, 6, 0}, "Fri–Sun"},
		{[]int{1, 2, 4}, "Mon, Tue, Thu"},
	} {
		if got := daysLabel(c.days, names); got != c.want {
			t.Errorf("daysLabel(%v) = %q, want %q", c.days, got, c.want)
		}
	}
}

func TestRoutineNext(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local)
	for _, c := range []struct {
		at   time.Time
		want string
	}{
		{now.Add(12 * time.Minute), "in 12m"},
		{now.Add(20 * time.Second), "in 1m"},
		{now.Add(4 * time.Hour), "14:00"},
		{now.Add(23 * time.Hour), "tomorrow 09:00"},
	} {
		if got := routineNext(api.Routine{Next: c.at.Unix()}, now); got != c.want {
			t.Errorf("next at %v = %q, want %q", c.at, got, c.want)
		}
	}
	if got := routineNext(api.Routine{}, now); got != "" {
		t.Errorf("a routine that cannot run says %q", got)
	}
}

func TestRoutineStands(t *testing.T) {
	now := time.Now()
	r := api.Routine{Name: "Heartbeat", Next: now.Add(12*time.Minute + time.Second).Unix()}
	paused := now.Add(time.Hour).Unix()
	for _, c := range []struct {
		bot  api.Bot
		want string
	}{
		{api.Bot{}, "in 12m"},
		{api.Bot{Running: "Triage", RunState: api.RunWaiting}, "in 12m"},
		{api.Bot{Running: "Heartbeat", RunState: api.RunRunning}, "running"},
		{api.Bot{Running: "Heartbeat", RunState: api.RunWaiting, PausedUntil: paused}, "Waiting for you"},
		{api.Bot{PausedUntil: paused}, "paused"},
	} {
		if got := routineStands(c.bot, r, now); got != c.want {
			t.Errorf("%+v: the row ends with %q, want %q", c.bot, got, c.want)
		}
	}
}

func TestCountedRunsLeaveSkippedOut(t *testing.T) {
	runs := []api.RoutineRun{{Outcome: api.RunQuiet}, {Outcome: api.RunSkipped}, {Outcome: api.RunReported}}
	if got := countedRuns(runs); got != 2 {
		t.Fatalf("counted %d runs, want 2", got)
	}
}

func TestChannelNameAndTaken(t *testing.T) {
	if got := api.ChannelName("  #Melhorias   UI "); got != "Melhorias UI" {
		t.Fatalf("ChannelName = %q", got)
	}
	list := []api.Channel{{Name: "Launch"}}
	if !nameTaken(list, "launch") || nameTaken(list, "triage") {
		t.Fatal("a name is taken by a channel of the same name, whatever its case")
	}
	if !nameTaken([]api.Channel{{Name: "Front/Back"}}, "front-back") {
		t.Fatal("a name is taken by a channel that shares its notes file")
	}
}

func TestChannelsLeaveTheBlocks(t *testing.T) {
	b := blockView{sessions: []sessionView{{ID: "a"}}}
	for _, r := range blockRows(b, b.sessions) {
		if r.kind == rowChannel {
			t.Fatalf("rows = %+v, want no channel among a block's sessions", r)
		}
	}
}

func TestRoutineNoticeIsOneLine(t *testing.T) {
	envs, ok := parseEnvelopes("<lich-notification version=\"1\" kind=\"notice\" topic=\"routine\" title=\"Heartbeat\">\n<summary>Routine came due.</summary>\n<prompt>look</prompt>\n</lich-notification>")
	if !ok || len(envs) != 1 || !isRoutineNotice(envs[0]) || envs[0].attrs["title"] != "Heartbeat" {
		t.Fatalf("envelopes = %+v, %v", envs, ok)
	}
	envs, _ = parseEnvelopes("<lich-notification version=\"1\" kind=\"notice\" topic=\"bot\">\n<summary>You are a bot.</summary>\n</lich-notification>")
	if isRoutineNotice(envs[0]) {
		t.Fatal("a bot notice is no routine")
	}
}

func TestBotsStoreHoldsTurnUntilOutcome(t *testing.T) {
	var s botsStore
	if hold, _ := s.holdTurn("a", false); hold {
		t.Fatal("a turn with no run is not held")
	}
	if hold, quiet := s.holdTurn("a", true); !hold || quiet {
		t.Fatalf("running turn: hold=%v quiet=%v, want held and undecided", hold, quiet)
	}
	if !s.runEnded("a", api.RunQuiet) {
		t.Fatal("the outcome must find the held turn")
	}
	if s.runEnded("a", api.RunReported) {
		t.Fatal("a turn is released once")
	}
}

func TestBotsStoreOutcomeBeforeReport(t *testing.T) {
	for outcome, wantQuiet := range map[string]bool{api.RunQuiet: true, api.RunStopped: true, api.RunReported: false, api.RunFailed: false} {
		var s botsStore
		s.runEnded("a", outcome)
		if hold, quiet := s.holdTurn("a", false); !hold || quiet != wantQuiet {
			t.Errorf("%s: hold=%v quiet=%v, want held, quiet=%v", outcome, hold, quiet, wantQuiet)
		}
		if hold, _ := s.holdTurn("a", false); hold {
			t.Errorf("%s: an outcome is read once", outcome)
		}
	}
	var s botsStore
	s.runEnded("a", api.RunQuiet)
	s.ended["a"] = endedRun{api.RunQuiet, time.Now().Add(-endedRecently)}
	if hold, _ := s.holdTurn("a", false); hold {
		t.Fatal("a stale outcome must not hold a later turn")
	}
}

func TestDefaultLookTakesTheLeastUsed(t *testing.T) {
	for _, c := range []struct {
		taken []string
		want  string
	}{
		{nil, "king"},
		{[]string{"king", "smith"}, "mage"},
		{[]string{"king", "smith", "mage", "scout", "rogue", "cleric", "bard", "druid", "king"}, "smith"},
	} {
		if got := defaultLook(c.taken); got != c.want {
			t.Errorf("defaultLook(%v) = %q, want %q", c.taken, got, c.want)
		}
	}
}

func TestNewBotNeedsANameARoleAndAnAgent(t *testing.T) {
	if !botReady("Atlas", "Team lead", "claude") {
		t.Fatal("a bot with a name, a role and an agent could not be created")
	}
	long := strings.Repeat("r", botRoleLimit+1)
	for _, c := range [][3]string{{" ", "Team lead", "claude"}, {"Atlas", "", "claude"}, {"Atlas", "Team lead", ""}, {"Atlas", long, "claude"}, {"Atlas", "Team\nlead", "claude"}} {
		if botReady(c[0], c[1], c[2]) {
			t.Errorf("botReady%v = true, want false", c)
		}
	}
}

// A dialog over the stage takes the keys: the chat's composer refocused itself
// every frame and swallowed what New channel or New bot was given.
func TestBotDialogsKeepTheKeysFromTheTerminal(t *testing.T) {
	for _, open := range []func(u *window){
		func(u *window) { u.channels.newChannel.open = true },
		func(u *window) { u.newBot.open = true },
	} {
		u := window{sidebar: newSidebar(nil), footer: &footer{}, dock: &dock{tab: dockClosed}, git: &gitPanel{},
			topbar: &topbar{}, settings: &settingsScreen{}, palette: &commandPalette{}, worktree: &worktreeDialog{}, theme: &ui.Theme{}}
		open(&u)
		rig := newFrameRig(image.Pt(400, 300), func(gtx C, th *ui.Theme) {
			if u.terminalTakesKeys(gtx) {
				t.Error("the terminal took the keys under an open dialog")
			}
		})
		rig.frame()
	}
}

func TestClockTypedFormatsAsItIsTyped(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "0": "0", "09": "09", "090": "09:0", "0900": "09:00", "09000": "09:00",
		"09:00": "09:00", "9:00": "9:00", "9:0": "9:0", "18h30": "18:30", "ab12": "12",
	} {
		if got := clockTyped(in); got != want {
			t.Errorf("clockTyped(%q) = %q, want %q", in, got, want)
		}
	}
}
