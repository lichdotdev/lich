package main

import (
	"cmp"
	"encoding/json"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// narrowDock is the body of the narrowest dock.
const narrowDock = 304

func heartbeat() api.Routine {
	return api.Routine{ID: "r1", SessionID: "s1", Name: "Heartbeat", Every: 30, Days: []int{1, 2, 3, 4, 5},
		ActiveFrom: "09:00", ActiveTo: "18:00", Prompt: "look"}
}

// routineFrames is the tab over two bots, s1 with the heartbeat, on a backend
// that records what the tab changes and refuses it while refuse is on.
type routineFrames struct {
	*frameRig
	tab     *botTab
	bot     api.Bot
	shown   string
	refuse  atomic.Bool
	renamed string
	mu      sync.Mutex
	calls   []string
	// hold keeps a change from being answered until it is closed.
	hold chan struct{}
	runs []api.RoutineRun
}

func newRoutineFrames(t *testing.T, width int, runs ...api.RoutineRun) *routineFrames {
	t.Helper()
	f := &routineFrames{shown: "s1", runs: runs, bot: api.Bot{SessionID: "s1", Role: "Lead", Look: "king", DailyLimit: 48, Routines: []api.Routine{heartbeat()}}}
	srv := httptest.NewServer(http.HandlerFunc(f.answer))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	c := backend.New(backend.Runtime{Port: port, Token: "tok"})
	bots := new(botsStore)
	bots.set("", []api.Bot{f.bot, {SessionID: "s2", Role: "Scribe", Look: "king", DailyLimit: 48}})
	f.tab = &botTab{
		bots: bots, artifacts: newArtifactsTab(new(artifactStore)), providers: newProviderBook(nil, func() {}),
		client: func(string) *backend.Client { return c }, ctx: t.Context(), fail: func(error) {}, invalidate: func() {},
		session: func(id string) (sessionView, bool) {
			return sessionView{ID: id, Label: map[string]string{"s1": "Atlas", "s2": "Quill"}[id], Kind: "claude", projectID: "p1"}, id != ""
		},
		channels: func(string) []api.Channel { return nil }, seatOf: func(string) (api.Channel, api.ChannelMember, bool) {
			return api.Channel{}, api.ChannelMember{}, false
		},
		rename: func(_, name string) { f.renamed = name }, newBot: func() {}, nextLook: func() string { return "king" },
	}
	var root ui.Root
	f.frameRig = newFrameRig(image.Pt(width, 1000), func(gtx C, th *ui.Theme) { f.tab.layout(gtx, th, &root, f.shown) })
	f.frame()
	return f
}

func (f *routineFrames) answer(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/rpc/")
	body, _ := io.ReadAll(r.Body)
	switch name {
	case api.BotsRuns.Name:
		_ = json.NewEncoder(w).Encode(f.runs)
		return
	case api.BotsSaveRoutine.Name, api.BotsSwitchRoutine.Name, api.BotsResume.Name:
		f.mu.Lock()
		f.calls = append(f.calls, name+" "+strings.TrimSpace(string(body)))
		hold := f.hold
		f.mu.Unlock()
		if hold != nil {
			<-hold
		}
		if f.refuse.Load() {
			http.Error(w, "no", http.StatusInternalServerError)
			return
		}
		var saved []api.SaveRoutineOptions
		if name == api.BotsSaveRoutine.Name && json.Unmarshal(body, &saved) == nil {
			saved[0].Routine.ID = cmp.Or(saved[0].Routine.ID, "made")
			_ = json.NewEncoder(w).Encode(saved[0].Routine)
			return
		}
	}
	_, _ = w.Write([]byte("null"))
}

// holdAnswers keeps the tab's changes unanswered until release, which the end
// of the test calls too, or its server would wait for them for good.
func (f *routineFrames) holdAnswers(t *testing.T) (release func()) {
	hold := make(chan struct{})
	f.mu.Lock()
	f.hold = hold
	f.mu.Unlock()
	release = sync.OnceFunc(func() { close(hold) })
	t.Cleanup(release)
	return release
}

func (f *routineFrames) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// edit opens the heartbeat and changes what it does.
func (f *routineFrames) edit(t *testing.T) {
	t.Helper()
	f.click(t, f.at(t, "Heartbeat"))
	f.frame()
	f.tab.form.prompt.SetText("look twice")
	f.frame()
}

func (f *routineFrames) await(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s never came:\n%s", what, f.drawn())
		}
		f.frame()
	}
}

// smallestRowUnder is the row drawn under a section's label.
func (r *frameRig) smallestRowUnder(t *testing.T, section string) f32.Point {
	t.Helper()
	at := r.glyph(t, section)
	return r.smallestClickIn(t, image.Rect(0, at.Y+10, r.size.X, at.Y+80))
}

const askSave = "Save your changes?"

// Every way out of a routine that would lose its edit asks first, and goes on
// to where it was headed once the edit is dropped or saved; with nothing
// changed it just leaves.
func TestLeavingARoutineAsksOnlyForAnEdit(t *testing.T) {
	left := false
	exits := map[string]struct {
		leave func(*testing.T, *routineFrames)
		gone  func(*routineFrames) bool
	}{
		"back": {func(t *testing.T, f *routineFrames) {
			f.click(t, f.smallestClickIn(t, image.Rect(0, 0, 44, 50)))
			f.frame()
		},
			func(f *routineFrames) bool { return f.shows("Add routine") }},
		"escape": {func(_ *testing.T, f *routineFrames) { f.focus(&f.tab.form.prompt); f.press(key.NameEscape); f.frame() },
			func(f *routineFrames) bool { return f.shows("Add routine") }},
		"another dock tab": {func(_ *testing.T, f *routineFrames) {
			if !f.tab.holds(func() { left = true }) {
				left = true
			}
			f.frame()
		}, func(*routineFrames) bool { return left }},
		"another session": {func(_ *testing.T, f *routineFrames) { f.shown = "s2"; f.frame(); f.frame() },
			func(f *routineFrames) bool { return f.shows("Quill") && !f.shows(askSave) }},
	}
	for name, exit := range exits {
		t.Run(name, func(t *testing.T) {
			left = false
			f := newRoutineFrames(t, 484)
			f.click(t, f.at(t, "Heartbeat"))
			f.frame()
			exit.leave(t, f)
			if !exit.gone(f) {
				t.Fatalf("a routine nobody changed kept the person:\n%s", f.drawn())
			}
			for _, answer := range []string{"Discard", "Save"} {
				left = false
				f := newRoutineFrames(t, 484)
				f.edit(t)
				exit.leave(t, f)
				if !f.shows(askSave) || left || f.tab.form.prompt.Text() != "look twice" {
					t.Fatalf("%s: left with the edit unasked:\n%s", answer, f.drawn())
				}
				f.click(t, f.at(t, answer))
				f.await(t, "the way out", func() bool { return exit.gone(f) })
				if saved := len(f.called()); saved != map[string]int{"Discard": 0, "Save": 1}[answer] {
					t.Errorf("%s made %d saves", answer, saved)
				}
			}
		})
	}
}

// The dock's own tabs are held by the Bot tab's edit, and the one clicked opens
// once it is dropped.
func TestADockTabWaitsForTheRoutinesEdit(t *testing.T) {
	f := newRoutineFrames(t, 484)
	f.edit(t)
	d := &dock{tab: dockBot, bot: f.tab}
	for range 3 {
		d.tabButtons = append(d.tabButtons, new(dockTabButton))
	}
	draw := f.draw
	f.draw = func(gtx C, th *ui.Theme) {
		d.actTabs(gtx)
		draw(gtx, th)
	}
	d.tabButtons[int(dockArtifacts)-1].click.Click()
	f.frame()
	if d.tab != dockBot || !f.shows(askSave) {
		t.Fatalf("on tab %v, want the Bot tab asking:\n%s", d.tab, f.drawn())
	}
	f.click(t, f.at(t, "Discard"))
	f.frame()
	if d.tab != dockArtifacts {
		t.Errorf("on tab %v once the edit was dropped, want the one clicked", d.tab)
	}
}

// Coming back to the edited routine's session drops the question the other
// session raised, and Escape the one the person raised.
func TestStayingKeepsTheEdit(t *testing.T) {
	f := newRoutineFrames(t, 484)
	f.edit(t)
	f.shown = "s2"
	f.frame()
	f.frame()
	f.shown = "s1"
	f.frame()
	f.frame()
	if f.shows(askSave) || f.tab.form.prompt.Text() != "look twice" {
		t.Fatalf("back on its session the routine still asks, or lost the edit:\n%s", f.drawn())
	}
	f.focus(&f.tab.form.prompt)
	f.press(key.NameEscape)
	f.frame()
	if !f.shows(askSave) {
		t.Fatal("Escape did not ask")
	}
	f.press(key.NameEscape)
	f.frame()
	if f.shows(askSave) || !f.tab.form.open || f.tab.form.prompt.Text() != "look twice" {
		t.Errorf("a second Escape did not go back to the edit:\n%s", f.drawn())
	}
}

// Cancel and Save are there only with something to save, and a save the backend
// refuses leaves the page and the edit as they were.
func TestARefusedSaveLosesNothing(t *testing.T) {
	f := newRoutineFrames(t, 484)
	f.click(t, f.at(t, "Heartbeat"))
	f.frame()
	if f.shows("Save") || f.shows("Cancel") {
		t.Fatalf("an unchanged routine offers to save:\n%s", f.drawn())
	}
	f.tab.form.prompt.SetText("look twice")
	f.frame()
	f.refuse.Store(true)
	f.click(t, f.at(t, "Save"))
	f.await(t, "the refusal", func() bool { return len(f.called()) == 1 && f.tab.form.saving == nil })
	if !f.tab.form.open || f.tab.form.prompt.Text() != "look twice" || !f.shows("Save") {
		t.Fatalf("a refused save lost the edit:\n%s", f.drawn())
	}
	f.refuse.Store(false)
	f.click(t, f.at(t, "Save"))
	f.await(t, "the tab", func() bool { return !f.tab.form.open })
}

// What was typed while a save was on its way stays, on a page that now edits
// what was saved: a new routine is made once.
func TestTypingDuringASaveIsKept(t *testing.T) {
	for name, open := range map[string]func(*routineFrames){
		"r1": func(f *routineFrames) { f.tab.openForm(heartbeat()) },
		"made": func(f *routineFrames) {
			f.tab.openForm(api.Routine{})
			f.tab.form.name.SetText("Fresh")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newRoutineFrames(t, 484)
			release := f.holdAnswers(t)
			open(f)
			f.tab.form.prompt.SetText("look twice")
			f.frame()
			save := map[bool]string{true: "Add", false: "Save"}[name == "made"]
			f.click(t, f.at(t, save))
			f.await(t, "the call", func() bool { return len(f.called()) == 1 })
			f.tab.form.prompt.SetText("look three times")
			f.frame()
			release()
			f.await(t, "the answer", func() bool { return f.tab.form.saving == nil })
			if !f.tab.form.open || f.tab.form.prompt.Text() != "look three times" || !f.shows("Save") {
				t.Fatalf("the save dropped what was typed after it:\n%s", f.drawn())
			}
			f.click(t, f.at(t, "Save"))
			f.await(t, "the tab", func() bool { return !f.tab.form.open })
			if got := f.called(); len(got) != 2 || !strings.Contains(got[1], `"id":"`+name+`"`) || !strings.Contains(got[1], "look three times") {
				t.Errorf("saved %q, want the second into %s", got, name)
			}
		})
	}
}

// Any field changed is an edit, a new routine's before it has a name included.
func TestAnUnfinishedRoutineIsAnEdit(t *testing.T) {
	for name, edit := range map[string]func(*routineForm){
		"interval":              func(f *routineForm) { f.value.SetText("2h") },
		"no longer an interval": func(f *routineForm) { f.value.SetText("soon") },
		"hours":                 func(f *routineForm) { f.from.SetText("") },
		"model":                 func(f *routineForm) { f.model = "opus" },
	} {
		f := newRoutineFrames(t, 484)
		f.tab.openForm(api.Routine{})
		f.frame()
		edit(&f.tab.form)
		f.focus(&f.tab.form.value)
		f.press(key.NameEscape)
		f.frame()
		if !f.shows(askSave) {
			t.Errorf("%s: left without asking", name)
		}
	}
	f := newRoutineFrames(t, 484)
	f.tab.openForm(api.Routine{})
	f.frame()
	f.focus(&f.tab.form.value)
	f.press(key.NameEscape)
	f.frame()
	if f.tab.form.open {
		t.Error("an untouched new routine asked before leaving")
	}
}

// Escape calls the way out off with the question: a later save goes nowhere.
func TestEscapeForgetsWhereLeavingWasHeaded(t *testing.T) {
	f := newRoutineFrames(t, 484)
	f.edit(t)
	left := false
	f.tab.holds(func() { left = true })
	f.focus(&f.tab.form.prompt)
	f.press(key.NameEscape)
	f.frame()
	f.click(t, f.at(t, "Save"))
	f.await(t, "the save", func() bool { return !f.tab.form.open })
	if left {
		t.Error("the save went on to the dock tab the person had called off")
	}
}

// A dock tab clicked while the tab asks about another session's switch opens
// once the edit is dropped, and coming back to the routine calls it off.
func TestADockTabClickedWhileAwayOpens(t *testing.T) {
	for _, back := range []bool{false, true} {
		f := newRoutineFrames(t, 484)
		f.edit(t)
		f.shown = "s2"
		f.frame()
		left := false
		f.tab.holds(func() { left = true })
		f.frame()
		f.frame()
		answer := "Discard"
		if back {
			f.shown, answer = "s1", "Save"
			f.frame()
			f.frame()
		}
		f.click(t, f.at(t, answer))
		f.await(t, "the page to close", func() bool { return !f.tab.form.open || f.shown != "s1" })
		if left == back {
			t.Errorf("back on the routine %v: the dock tab opened %v", back, left)
		}
	}
}

// Two quick clicks on the switch reach the backend in the order they were made.
func TestSwitchClicksArriveInOrder(t *testing.T) {
	f := newRoutineFrames(t, 484)
	f.tab.openForm(heartbeat())
	f.frame()
	release := f.holdAnswers(t)
	for range 2 {
		f.click(t, f.smallestClickIn(t, image.Rect(0, 36, 80, 76)))
		f.frame()
	}
	f.await(t, "the first call", func() bool { return len(f.called()) > 0 })
	time.Sleep(50 * time.Millisecond)
	if got := f.called(); len(got) != 1 || !strings.Contains(got[0], `"on":false`) {
		t.Fatalf("sent %q while the first waits, want it alone", got)
	}
	release()
	f.await(t, "the second call", func() bool { return len(f.called()) == 2 })
	if got := f.called()[1]; !strings.Contains(got, `"on":true`) {
		t.Errorf("last sent %q, want the last click", got)
	}
}

// The switch acts at once, without Save, and a refusal puts it back.
func TestRoutineSwitchActsAtOnce(t *testing.T) {
	f := newRoutineFrames(t, 484)
	f.click(t, f.at(t, "Heartbeat"))
	f.frame()
	sw := func() { f.click(t, f.smallestClickIn(t, image.Rect(0, 36, 80, 76))); f.frame() }
	f.refuse.Store(true)
	sw()
	f.await(t, "the refusal", func() bool { return len(f.called()) == 1 && f.shows("On") })
	f.refuse.Store(false)
	sw()
	f.await(t, "the call", func() bool { return len(f.called()) == 2 })
	if want := api.BotsSwitchRoutine.Name + ` [{"id":"r1","on":false}]`; f.called()[1] != want {
		t.Errorf("sent %q, want %q", f.called()[1], want)
	}
	if !f.shows("Off") || f.shows("Save") {
		t.Errorf("the switch waits on the backend, or on Save:\n%s", f.drawn())
	}
}

// A routine that is off says so on its row and claims no next run.
func TestARoutineSwitchedOffSaysSoOnItsRow(t *testing.T) {
	now := time.Now()
	r := heartbeat()
	r.Off, r.Next = true, now.Add(time.Minute).Unix()
	bot := api.Bot{Routines: []api.Routine{r}}
	if got := routineStands(bot, r, now); got != "off" {
		t.Errorf("an off routine stands %q", got)
	}
	bot.PausedUntil = now.Add(time.Hour).Unix()
	if got := routineStands(bot, r, now); got != "off" {
		t.Errorf("an off routine of a paused bot stands %q, want what stays once it resumes", got)
	}
	bot.Running, bot.RunState = r.Name, api.RunRunning
	if got := routineStands(bot, r, now); got != "running" {
		t.Errorf("an off routine run by hand stands %q", got)
	}
}

// Last runs are the routine's alone, a failed one saying why.
func TestLastRunsAreTheRoutinesOwn(t *testing.T) {
	now := time.Now().Unix()
	f := newRoutineFrames(t, 484,
		api.RoutineRun{ID: 9, RoutineID: "r2", RoutineName: "Heartbeat", Outcome: api.RunReported, Summary: "of a namesake", Started: now},
		api.RoutineRun{ID: 8, RoutineID: "r1", Outcome: api.RunFailed, Summary: "gh: not logged in\nrun gh auth login", Started: now},
		api.RoutineRun{ID: 7, RoutineID: "r1", Outcome: api.RunQuiet, Started: now},
		api.RoutineRun{ID: 6, RoutineID: "r1", Outcome: api.RunReported, Summary: "third", Started: now},
		api.RoutineRun{ID: 5, RoutineID: "r1", Outcome: api.RunReported, Summary: "fourth", Started: now})
	f.await(t, "the history", func() bool { return f.shows("of a namesake") })
	f.click(t, f.smallestRowUnder(t, "ROUTINES"))
	f.frame()
	if !f.showsAll("LAST RUNS", "Failed: gh: not logged in", "Nothing new", "third", "Show 1 more run") || f.shows("fourth") || f.shows("of a namesake") {
		t.Fatalf("last runs:\n%s", f.drawn())
	}
	f.click(t, f.at(t, "Show 1 more run"))
	f.frame()
	if !f.shows("fourth") {
		t.Error("the rest stayed hidden")
	}
}

// A new routine saved as it opens runs on weekdays from 09:00 to 18:00; emptied
// hours are none.
func TestANewRoutineStartsWithItsHours(t *testing.T) {
	var f routineForm
	f.start(api.Routine{})
	f.name.SetText("Heartbeat")
	f.prompt.SetText("look")
	want := heartbeat()
	want.ID = ""
	if r, ok := f.routine("s1"); !ok || !reflect.DeepEqual(r, want) {
		t.Errorf("saved as it opens: %+v, %v, want %+v", r, ok, want)
	}
	f.from.SetText("")
	f.to.SetText("")
	if r, ok := f.routine("s1"); !ok || r.ActiveFrom != "" || r.ActiveTo != "" {
		t.Errorf("with the hours emptied: %+v, %v", r, ok)
	}
}

// At has no hours: a clock time outside them would never run. They come back
// with Every, as they were.
func TestAClockTimeIsSavedWithoutHours(t *testing.T) {
	var f routineForm
	f.start(api.Routine{})
	f.name.SetText("Heartbeat")
	f.prompt.SetText("look")
	for _, hours := range [][2]string{{"09:00", "18:00"}, {"10:00", "11:30"}, {"10:00", ""}, {"", ""}} {
		f.pick(routineEvery)
		f.from.SetText(hours[0])
		f.to.SetText(hours[1])
		f.pick(routineAt)
		f.value.SetText("20:00")
		if r, ok := f.routine("s1"); !ok || r.Clock != "20:00" || r.ActiveFrom != "" || r.ActiveTo != "" {
			t.Errorf("at 20:00 after %q: %+v, %v", hours, r, ok)
		}
		f.pick(routineEvery)
		if f.from.Text() != hours[0] || f.to.Text() != hours[1] {
			t.Errorf("back on Every: %q to %q, want %q", f.from.Text(), f.to.Text(), hours)
		}
	}
	var root ui.Root
	rig := newFrameRig(image.Pt(484, 900), func(gtx C, th *ui.Theme) { ui.Stack(4, f.fields(th, &root)...)(gtx) })
	for mode, want := range map[string]bool{routineEvery: true, routineAt: false} {
		f.pick(mode)
		rig.frame()
		if rig.shows("Hours") != want || !rig.showsAll("Days", "Only when a command exits 0") {
			t.Errorf("%s: drew\n%s", mode, rig.drawn())
		}
	}
}

// A clock routine saved with hours opens unchanged, claims no next run when
// they keep it from running, and loses them with the first change saved.
func TestAClockRoutineWithHoursOpensUnchanged(t *testing.T) {
	f := newRoutineFrames(t, 484)
	r := heartbeat()
	r.Every, r.Clock = 0, "20:00"
	f.bot.Routines = []api.Routine{r}
	f.tab.bots.set("", []api.Bot{f.bot})
	f.frame()
	f.click(t, f.at(t, "Heartbeat"))
	f.frame()
	if f.tab.form.changed() || f.shows("Save") || !f.showsAll("On", "At 20:00, weekdays, 09:00 to 18:00") {
		t.Fatalf("opened untouched: drew\n%s", f.drawn())
	}
	for _, n := range f.nodes() {
		if strings.HasPrefix(n.Desc.Label, "next run") {
			t.Errorf("it claims %q", n.Desc.Label)
		}
	}
	f.tab.form.prompt.SetText("look twice")
	f.frame()
	f.click(t, f.at(t, "Save"))
	f.await(t, "the save", func() bool { return len(f.called()) == 1 })
	if got := f.called()[0]; !strings.Contains(got, `"clock":"20:00"`) || !strings.Contains(got, `"activeFrom":"","activeTo":""`) {
		t.Errorf("saved %s, want the time with no hours", got)
	}
}

func TestRoutineSentence(t *testing.T) {
	r := heartbeat()
	for want, change := range map[string]func(*api.Routine){
		"Every 30m, weekdays, 09:00 to 18:00": func(*api.Routine) {},
		"At 17:00, Fridays":                   func(r *api.Routine) { r.Every, r.Clock, r.Days, r.ActiveFrom = 0, "17:00", []int{5}, "" },
		"Every 1h, weekends, 09:00 to 18:00":  func(r *api.Routine) { r.Every, r.Days = 60, []int{0, 6} },
	} {
		changed := r
		change(&changed)
		if got := routineSentence(changed); got != want {
			t.Errorf("reads %q, want %q", got, want)
		}
	}
}

// Every day of the week stands whole inside the schedule of the narrowest dock,
// in every language, and Only stands on the line of its first filter.
func TestTheScheduleFitsTheNarrowDock(t *testing.T) {
	t.Cleanup(func() { i18n.SetCurrent(i18n.EN) })
	for _, l := range i18n.Locales {
		i18n.SetCurrent(l)
		var form routineForm
		form.start(api.Routine{})
		var root ui.Root
		rig := newFrameRig(image.Pt(narrowDock, 900), func(gtx C, th *ui.Theme) {
			form.update(gtx)
			gtx.Constraints.Min = image.Point{}
			ui.Stack(4, form.fields(th, &root)...)(gtx)
		})
		rig.frame()
		days, right := 0, narrowDock-int(botRowPad+whenPad)
		row := rig.glyph(t, strings.Split(i18n.T("bots.tab.dayLetters"), ",")[0])
		for x := 0; x < narrowDock; {
			b, ok := rig.smallestClickAt(image.Pt(x, row.Y))
			if !ok || b.Dx() > 40 {
				x++
				continue
			}
			if days++; b.Max.X > right || b.Dx() < 20 {
				t.Errorf("%s: day %d is %v, past %d or too thin", l, days, b, right)
			}
			x = b.Max.X
		}
		if days != 7 {
			t.Errorf("%s: %d days drawn whole", l, days)
		}
		form.pick(api.EventChecksFailed)
		rig.frame()
		only, base := rig.glyph(t, i18n.T("bots.kind.only")), rig.glyph(t, i18n.T("bots.kind.base"))
		if d := only.Y - base.Y; d < -2 || d > 2 {
			t.Errorf("%s: Only at %v, its first field at %v", l, only, base)
		}
	}
}

// Name renames the bot's session, once, and follows a name given elsewhere.
func TestSettingsNameRenamesTheSession(t *testing.T) {
	f := newRoutineFrames(t, 484)
	f.tab.openSettings()
	f.frame()
	if got := f.tab.name.Text(); got != "Atlas" {
		t.Fatalf("name field %q", got)
	}
	f.focus(&f.tab.name)
	f.tab.name.SetText("  ")
	f.press(key.NameReturn)
	f.focus(nil)
	if f.renamed != "" || f.tab.name.Text() != "Atlas" {
		t.Errorf("a blank name renamed to %q, field %q", f.renamed, f.tab.name.Text())
	}
	f.focus(&f.tab.name)
	f.tab.name.SetText(" Hera ")
	f.press(key.NameReturn)
	if f.renamed != "Hera" {
		t.Errorf("renamed to %q", f.renamed)
	}
}

// Whatever daily spend limit paused the bot, the settings say so under it, and
// Resume, once through, leaves the limit off with the way to turn it on.
func TestSettingsResumeABotPausedByItsLimit(t *testing.T) {
	for want, spend := range map[string]api.BotSpend{
		"Paused until midnight · 50M tokens today": {Unit: api.SpendTokens, Used: 50.2e6, Limit: 5e7, LimitUnit: api.SpendTokens},
		"Paused until midnight · $5 today":         {Unit: api.SpendUSD, Used: 5.1, Limit: 5, LimitUnit: api.SpendUSD},
		// The limit's own row is gone with the cost hidden; the pause is not.
		"Paused until midnight · $12 today": {Off: api.SpendOffCostHidden, Limit: 12, LimitUnit: api.SpendUSD},
	} {
		f := newRoutineFrames(t, 484)
		f.bot.Spend, f.bot.PausedReason, f.bot.PausedUntil = spend, api.PausedSpend, time.Now().Add(time.Hour).Unix()
		f.tab.bots.set("", []api.Bot{f.bot})
		f.tab.openSettings()
		f.frame()
		if !f.showsAll(want, "Resume") {
			t.Fatalf("paused: drew\n%s\nwant %q", f.drawn(), want)
		}
		f.click(t, f.at(t, "Resume"))
		f.await(t, "the call", func() bool { return len(f.called()) == 1 })
		if spend.Off != "" {
			continue
		}
		f.bot.PausedUntil, f.bot.PausedReason, f.bot.Spend.Off = 0, "", api.SpendOffResumed
		f.tab.bots.set("", []api.Bot{f.bot})
		f.frame()
		if !f.showsAll("Off until midnight: you resumed this bot", "Turn on") || f.shows("Resume") {
			t.Errorf("resumed: drew\n%s", f.drawn())
		}
	}
}

// A bot whose spend cannot be counted says only its runs hold it, but not while
// a spend limit is what pauses it.
func TestAPauseHidesThatOnlyRunsHoldTheBot(t *testing.T) {
	for off, why := range map[string]string{
		api.SpendOffCostHidden:  "Cost is hidden, and claude reports no tokens: only runs a day holds this bot",
		api.SpendOffNotRecorded: "claude reports no tokens or cost: only runs a day holds this bot",
	} {
		for _, paused := range []bool{false, true} {
			f := newRoutineFrames(t, 484)
			f.bot.Spend = api.BotSpend{Off: off, Limit: 12, LimitUnit: api.SpendUSD}
			if paused {
				f.bot.PausedReason, f.bot.PausedUntil = api.PausedSpend, time.Now().Add(time.Hour).Unix()
			}
			f.tab.bots.set("", []api.Bot{f.bot})
			f.tab.openSettings()
			f.frame()
			if f.shows(why) == paused || f.shows("Paused until midnight · $12 today") != paused {
				t.Errorf("%s, paused %v: drew\n%s", off, paused, f.drawn())
			}
		}
	}
}

// The chip of a narrow dock drops the provider's name, which its mark says,
// before the model or the effort.
func TestTheBotsChipKeepsModelAndEffort(t *testing.T) {
	f := newRoutineFrames(t, 484)
	sv := sessionView{ID: "s1", Kind: "claude", Model: "claude-opus-5-5", Effort: "high"}
	var root ui.Root
	at := func(width int) *frameRig {
		rig := newFrameRig(image.Pt(width, 40), func(gtx C, th *ui.Theme) {
			gtx.Constraints.Min = image.Point{}
			f.tab.botChip(gtx, th, &root, sv)
		})
		rig.frame()
		return rig
	}
	if rig := at(300); !rig.shows("claude · Opus 5.5 · high") {
		t.Errorf("with room: drew\n%s", rig.drawn())
	}
	if rig := at(170); !rig.shows("Opus 5.5 · high") {
		t.Errorf("without: drew\n%s", rig.drawn())
	}
}

// An empty library's link goes under its line instead of being cut, and the
// next section stands 24 under it, as under a row of switches.
func TestTheEmptyLibrarysLinkIsWhole(t *testing.T) {
	t.Cleanup(func() { i18n.SetCurrent(i18n.EN) })
	for _, l := range i18n.Locales {
		i18n.SetCurrent(l)
		tab := &botTab{}
		var height int
		rig := newFrameRig(image.Pt(narrowDock, 200), func(gtx C, th *ui.Theme) {
			gtx.Constraints.Min = image.Point{}
			height = layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(func(gtx C) D { return tab.mcpNone(gtx, th) })).Size.Y
		})
		rig.frame()
		whole := textWidth(rowGtx(1000, 100), rig.theme.Text(ui.TextXS, i18n.T("bots.tab.mcpAddInSettings")))
		b, ok := rig.smallestClickAt(rig.glyph(t, i18n.T("bots.tab.mcpAddInSettings")).Add(image.Pt(2, 6)))
		if !ok || b.Dx() < whole || b.Max.X > narrowDock-int(botRowPad) || height-b.Max.Y != 8 {
			t.Errorf("%s: the link is %v of %d wide in %d, %d tall", l, b, whole, narrowDock, height)
		}
	}
}
