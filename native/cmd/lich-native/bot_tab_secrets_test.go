package main

import (
	"encoding/json"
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

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// envBackend answers bots.Env with vars and records the writes, which it
// refuses with refuse when that is set, and holds while gate is open.
type envBackend struct {
	mu     sync.Mutex
	env    api.BotEnv
	writes []string
	refuse string
	gate   chan struct{}
}

func (b *envBackend) client(t *testing.T) *backend.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		name := strings.TrimPrefix(r.URL.Path, "/rpc/")
		b.mu.Lock()
		env, refuse, gate := b.env, b.refuse, b.gate
		write := name == api.BotsSetEnv.Name || name == api.BotsDeleteEnv.Name
		if write {
			b.writes = append(b.writes, name+" "+string(body))
		}
		b.mu.Unlock()
		switch {
		case name == api.BotsEnv.Name:
			_ = json.NewEncoder(w).Encode(env)
		case write && gate != nil:
			<-gate
			fallthrough
		case write && refuse != "":
			if refuse != "" {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(refuse))
				return
			}
			_, _ = w.Write([]byte("null"))
		default:
			_, _ = w.Write([]byte("null"))
		}
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	return backend.New(backend.Runtime{Port: port, Token: "tok"})
}

func (b *envBackend) sent() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.writes...)
}

var twoSecrets = []api.BotEnvVar{
	{Name: "SENTRY_TOKEN", Description: "Reads the open errors"},
	{Name: "STATUS_PAGE_KEY", Description: "Posts to the status page"},
}

// secretsRig is the settings page of bot s1 over be.
func secretsRig(t *testing.T, be *envBackend) (*botTab, *frameRig) {
	t.Helper()
	return secretsRigAt(t, be, image.Pt(484, 1400))
}

// dockAt1440x900 is the Bot tab's room in a 1440x900 window.
var dockAt1440x900 = image.Pt(448, 812)

func secretsRigAt(t *testing.T, be *envBackend, size image.Point) (*botTab, *frameRig) {
	t.Helper()
	be.env.SessionID = "s1"
	c := be.client(t)
	bots := new(botsStore)
	bots.set("", []api.Bot{{SessionID: "s1", Role: "Team lead", DailyLimit: 48}, {SessionID: "s2", Role: "Scout", DailyLimit: 48}})
	tab := &botTab{
		gitLab: func(string) bool { return false },
		bots:   bots, artifacts: newArtifactsTab(new(artifactStore)), providers: newProviderBook(nil, func() {}),
		client: func(string) *backend.Client { return c }, ctx: t.Context(), fail: func(err error) { t.Error(err) },
		session: func(id string) (sessionView, bool) {
			return sessionView{ID: id, Label: "Atlas", Kind: "claude", projectID: "p1"}, true
		},
		channels: func(string) []api.Channel { return nil }, seatOf: func(string) (api.Channel, api.ChannelMember, bool) {
			return api.Channel{}, api.ChannelMember{}, false
		},
		newBot: func() {}, nextLook: func() string { return "king" },
	}
	var root ui.Root
	id := "s1"
	rig := newFrameRig(size, func(gtx C, th *ui.Theme) {
		tab.layout(gtx, th, &root, id)
		tab.endFrame()
	})
	tab.invalidate = rig.invalidate
	rig.frame()
	tab.openSettings()
	rig.waitFor(t, "Atlas settings")
	return tab, rig
}

func (r *frameRig) typed(s string) {
	// The router gives an edit to whatever field has the keys, at its caret.
	r.router.Queue(key.EditEvent{Range: key.Range{Start: 1 << 20, End: 1 << 20}, Text: s})
	r.frame()
}

func (r *frameRig) tab() {
	r.router.MoveFocus(key.FocusForward)
	r.frame()
}

func waitWrites(t *testing.T, be *envBackend, n int) []string {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if got := be.sent(); len(got) >= n {
			return got
		}
	}
	t.Fatalf("writes %q, want %d", be.sent(), n)
	return nil
}

func addSecret(t *testing.T, rig *frameRig, name, description, value string) {
	t.Helper()
	rig.click(t, rig.at(t, "Add secret"))
	rig.frame()
	rig.typed(name)
	rig.tab()
	rig.typed(description)
	rig.tab()
	rig.typed(value)
}

func TestBotSecretsNoneYet(t *testing.T) {
	_, rig := secretsRig(t, &envBackend{})
	rig.waitFor(t, "Atlas reads them as environment variables.")
	rig.at(t, "Add secret")
	if rig.shows("Atlas gets the change the next time it starts.") {
		t.Error("pending line with nothing pending")
	}
}

func TestBotSecretsAddSendsAndForgetsTheValue(t *testing.T) {
	be := &envBackend{}
	tab, rig := secretsRig(t, be)
	rig.waitFor(t, "Add secret")
	addSecret(t, rig, "SENTRY_TOKEN", "Reads the open errors", "s3cr3t")
	rig.at(t, "Atlas can read this value. Prefer a token with few permissions.")
	rig.press(key.NameReturn)
	want := api.BotsSetEnv.Name + ` [{"sessionId":"s1","name":"SENTRY_TOKEN","description":"Reads the open errors","value":"s3cr3t"}]`
	if got := waitWrites(t, be, 1); strings.TrimSpace(got[0]) != want {
		t.Fatalf("sent %q, want %q", got, want)
	}
	rig.waitFor(t, "Add secret")
	if tab.secrets.form != nil {
		t.Error("the form and its value outlived the save")
	}
}

func TestBotSecretsRefusesAName(t *testing.T) {
	for typed, why := range map[string]string{
		"PATH":         "PATH is reserved. Pick another name.",
		"1X":           "Use up to 64 letters, digits and _, not starting with a digit.",
		"sentry_token": "Atlas already has sentry_token.",
	} {
		be := &envBackend{env: api.BotEnv{Vars: twoSecrets}}
		_, rig := secretsRig(t, be)
		rig.waitFor(t, "SENTRY_TOKEN")
		addSecret(t, rig, typed, "", "v")
		rig.at(t, why)
		rig.press(key.NameReturn)
		rig.click(t, rig.at(t, "Save"))
		time.Sleep(20 * time.Millisecond)
		if got := be.sent(); len(got) != 0 {
			t.Errorf("%s: sent %q", typed, got)
		}
	}
}

func TestBotSecretsChange(t *testing.T) {
	for name, c := range map[string]struct{ value, sent string }{
		"only the description": {"", `""`},
		"the value too":        {"n3w", `"n3w"`},
	} {
		be := &envBackend{env: api.BotEnv{Vars: twoSecrets}}
		_, rig := secretsRig(t, be)
		rig.waitFor(t, "SENTRY_TOKEN")
		rig.click(t, rig.at(t, "Reads the open errors"))
		rig.frame()
		rig.at(t, "New value")
		rig.typed("!")
		rig.tab()
		rig.typed(c.value)
		rig.click(t, rig.at(t, "Save"))
		want := api.BotsSetEnv.Name + ` [{"sessionId":"s1","name":"SENTRY_TOKEN","description":"Reads the open errors!","value":` + c.sent + `}]`
		if got := waitWrites(t, be, 1); strings.TrimSpace(got[0]) != want {
			t.Errorf("%s: sent %q, want %q", name, got, want)
		}
	}
}

func TestBotSecretsRemoveAsksFirst(t *testing.T) {
	be := &envBackend{env: api.BotEnv{Vars: twoSecrets}}
	tab, rig := secretsRig(t, be)
	rig.waitFor(t, "SENTRY_TOKEN")
	rig.click(t, rig.at(t, "Reads the open errors"))
	rig.click(t, rig.at(t, "Remove"))
	rig.at(t, "The value cannot be recovered.")
	rig.press(key.NameEscape)
	if rig.shows("The value cannot be recovered.") || tab.secrets.form == nil {
		t.Fatal("Esc should drop the question and keep the form")
	}
	if len(be.sent()) != 0 {
		t.Fatalf("removed unasked: %q", be.sent())
	}
	rig.click(t, rig.at(t, "Remove"))
	rig.click(t, rig.at(t, "Remove"))
	want := api.BotsDeleteEnv.Name + ` [{"sessionId":"s1","name":"SENTRY_TOKEN"}]`
	if got := waitWrites(t, be, 1); strings.TrimSpace(got[0]) != want {
		t.Fatalf("sent %q, want %q", got, want)
	}
}

func TestBotSecretsFailedSaveKeepsWhatWasTyped(t *testing.T) {
	be := &envBackend{refuse: "the disk is full"}
	tab, rig := secretsRig(t, be)
	rig.waitFor(t, "Add secret")
	addSecret(t, rig, "API_KEY", "d", "s3cr3t")
	rig.click(t, rig.at(t, "Save"))
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(rig.drawn(), "the disk is full"); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no reason drawn:\n%s", rig.drawn())
		}
		rig.frame()
	}
	f := tab.secrets.form
	if f == nil || f.name.Text() != "API_KEY" || f.value.Text() != "s3cr3t" {
		t.Fatal("the failed save lost what was typed")
	}
	if strings.Contains(rig.drawn(), "s3cr3t") {
		t.Error("the value is drawn")
	}
}

// Another client's change reaches the screen through the bot.env event.
func TestBotSecretsFollowTheStore(t *testing.T) {
	tab, rig := secretsRig(t, &envBackend{env: api.BotEnv{Vars: twoSecrets}})
	rig.waitFor(t, "SENTRY_TOKEN")
	rig.click(t, rig.at(t, "Reads the open errors"))
	tab.bots.setEnv(api.BotEnv{SessionID: "s1", Vars: twoSecrets[1:], Pending: true})
	rig.frame()
	rig.frame()
	if rig.shows("SENTRY_TOKEN") || tab.secrets.form != nil {
		t.Error("a removed secret is still on screen")
	}
	rig.at(t, "Atlas gets the change the next time it starts.")
}

func TestBotSecretsEscClosesTheFormAndStays(t *testing.T) {
	tab, rig := secretsRig(t, &envBackend{})
	rig.waitFor(t, "Add secret")
	addSecret(t, rig, "API_KEY", "", "s3cr3t")
	rig.press(key.NameEscape)
	rig.frame()
	if tab.secrets.form != nil || !tab.settings.open {
		t.Fatalf("form=%v settings=%v, want the page without the form", tab.secrets.form != nil, tab.settings.open)
	}
}

// A draft belongs to the bot it was opened on and to the page it is on.
func TestBotSecretsDraftIsDropped(t *testing.T) {
	for name, leave := range map[string]func(*botTab){
		"another bot":        func(tab *botTab) { tab.follow("s2", api.Bot{SessionID: "s2"}) },
		"the settings close": func(tab *botTab) { tab.settings.open = false },
		"the role removed":   func(tab *botTab) { tab.bots.set("", nil) },
		"the tab not drawn":  func(tab *botTab) { tab.endFrame(); tab.endFrame() },
	} {
		tab, rig := secretsRig(t, &envBackend{})
		rig.waitFor(t, "Add secret")
		addSecret(t, rig, "API_KEY", "", "s3cr3t")
		leave(tab)
		if name != "another bot" && name != "the tab not drawn" {
			rig.frame()
		}
		if tab.secrets.form != nil {
			t.Errorf("%s: the draft stayed", name)
		}
	}
}

// A reply that arrives after the form was left changes nothing, and a server
// that is gone takes no write.
func TestBotSecretsLateReplyAndGoneServer(t *testing.T) {
	gate := make(chan struct{})
	be := &envBackend{gate: gate, refuse: "late"}
	tab, rig := secretsRig(t, be)
	rig.waitFor(t, "Add secret")
	addSecret(t, rig, "API_KEY", "", "v")
	rig.click(t, rig.at(t, "Save"))
	waitWrites(t, be, 1)
	rig.press(key.NameEscape)
	rig.click(t, rig.at(t, "Add secret"))
	close(gate)
	time.Sleep(20 * time.Millisecond)
	rig.frame()
	rig.frame()
	if f := tab.secrets.form; f == nil || f.err != "" || f.busy {
		t.Fatal("the late reply reached the new form")
	}

	tab.client = func(string) *backend.Client { return backend.Gone("box") }
	rig.typed("API_KEY")
	rig.tab()
	rig.tab()
	rig.typed("v")
	rig.press(key.NameReturn)
	for deadline := time.Now().Add(5 * time.Second); tab.secrets.form.err == ""; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no reason for the refused save")
		}
		rig.frame()
	}
	if len(be.sent()) != 1 || tab.secrets.form.value.Text() != "v" {
		t.Fatalf("writes %q, value kept %v", be.sent(), tab.secrets.form.value.Text() == "v")
	}
}

// The value is masked and cannot be copied out, and a pasted key keeps its lines.
func TestBotSecretsValueNeverLeavesTheField(t *testing.T) {
	be := &envBackend{}
	tab, rig := secretsRig(t, be)
	rig.waitFor(t, "Add secret")
	rig.click(t, rig.at(t, "Add secret"))
	rig.frame()
	rig.typed("PEM_KEY")
	rig.tab()
	rig.tab()
	rig.pasteChord()
	rig.clipboardText(t, "-----BEGIN-----\r\nabc\r\n-----END-----\n")
	for _, k := range []key.Name{"A", "C", "X"} {
		rig.router.Queue(key.Event{Name: k, Modifiers: key.ModShortcut, State: key.Press})
		rig.frame()
		if _, data, ok := rig.router.WriteClipboard(); ok {
			t.Fatalf("Ctrl+%s wrote %q to the clipboard", k, data)
		}
	}
	rig.press(key.NameReturn)
	got := waitWrites(t, be, 1)
	var sent []api.SetBotEnvOptions
	if err := json.Unmarshal([]byte(strings.TrimPrefix(got[0], api.BotsSetEnv.Name+" ")), &sent); err != nil {
		t.Fatal(err)
	}
	if want := "-----BEGIN-----\nabc\n-----END-----\n"; sent[0].Value != want {
		t.Fatalf("value %q, want %q", sent[0].Value, want)
	}

	// Two values of one length paint alike only while the field masks them.
	rig.waitFor(t, "Add secret")
	rig.click(t, rig.at(t, "Add secret"))
	rig.frame()
	rig.tab()
	rig.tab()
	rig.typed("iiiiii")
	f := tab.secrets.form
	if f.value.Mask == 0 {
		t.Error("the value's field has no mask") // judged where there is no GPU
	}
	paint := func(value string) *image.RGBA {
		f.value.SetText(value)
		rig.frame()
		rig.frame()
		return renderRig(t, rig)
	}
	if narrow, wide := paint("iiiiii"), paint("WWWWWW"); inkShift(narrow, wide, narrow.Bounds()) != 0 {
		t.Error("the value shows in what the screen paints")
	}
}

func TestABotEnvEventReachesTheStore(t *testing.T) {
	m := newTestModel(nil)
	events := make(chan backend.Event, 1)
	events <- chatEventOf(t, api.BotEnvEvent, api.BotEnv{SessionID: "s1", Vars: twoSecrets, Pending: true})
	close(events)
	m.follow(t.Context(), events)
	if env, ok := m.bots.envOf("s1"); !ok || !env.Pending || len(env.Vars) != 2 {
		t.Errorf("env %+v %v", env, ok)
	}
}

// inView is whether what is drawn as label stands whole in the settings'
// list, between the page's title and its foot. The semantic tree keeps what the
// list clips, so it is told by where it starts.
func (r *frameRig) inView(label string) bool {
	const title, row = 32, 24
	foot := r.size.Y
	for _, n := range r.nodes() {
		if n.Desc.Label == "Remove bot role" {
			foot = n.Desc.Bounds.Min.Y
		}
	}
	for _, n := range r.nodes() {
		if n.Desc.Label == label && n.Desc.Bounds.Min.Y >= title && n.Desc.Bounds.Min.Y+row <= foot {
			return true
		}
	}
	return false
}

// manySecrets put Add secret at the foot of a 1440x900 window's dock.
var manySecrets = []api.BotEnvVar{{Name: "A"}, {Name: "B"}, {Name: "C"}, {Name: "D"}, {Name: "E"}, {Name: "F"}, {Name: "G"}, {Name: "H"}, {Name: "I"}, {Name: "J"}}

func scrollToFoot(rig *frameRig, tab *botTab) {
	tab.settings.list.Position.First, tab.settings.list.Position.BeforeEnd = 1000, true
	rig.frame()
	rig.frame()
}

// Opening the form, and each time it grows, brings it whole into view.
func TestBotSecretsFormIsRevealed(t *testing.T) {
	be := &envBackend{env: api.BotEnv{Vars: manySecrets[:8]}, refuse: "the disk is full"}
	tab, rig := secretsRigAt(t, be, dockAt1440x900)
	rig.waitFor(t, "Add secret")
	rig.click(t, rig.at(t, "Add secret"))
	rig.frame()
	if !rig.inView("Save") {
		t.Fatalf("Save is below the fold after Add secret:\n%s", rig.drawn())
	}
	rig.typed("PATH")
	rig.frame()
	if !rig.inView("Save") {
		t.Errorf("Save is below the fold once the name is refused")
	}
	tab.secrets.form.name.SetText("API_KEY")
	rig.tab()
	rig.tab()
	rig.typed("v")
	rig.press(key.NameReturn)
	for deadline := time.Now().Add(5 * time.Second); !rig.shows("the disk is full"); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no reason drawn")
		}
		rig.frame()
	}
	rig.frame()
	if !rig.inView("Save") {
		t.Errorf("Save is below the fold under the reason of a failed save")
	}
}

// Editing the last secret reveals its card and Remove's question; after that
// the person's own scroll stands.
func TestBotSecretsRevealLeavesTheScrollAlone(t *testing.T) {
	tab, rig := secretsRigAt(t, &envBackend{env: api.BotEnv{Vars: manySecrets}}, dockAt1440x900)
	rig.waitFor(t, "J")
	rig.click(t, rig.at(t, "J"))
	rig.frame()
	if !rig.inView("Save") {
		t.Fatalf("Save is below the fold after opening the last row:\n%s", rig.drawn())
	}
	tab.settings.list.Position.First, tab.settings.list.Position.Offset = 0, 0
	for range 3 {
		rig.frame()
	}
	if at := tab.settings.list.Position; at.First != 0 || at.Offset != 0 {
		t.Errorf("the list scrolled back to %d+%d", at.First, at.Offset)
	}
}

// A form taller than the view shows its start.
func TestBotSecretsTallFormShowsItsStart(t *testing.T) {
	_, rig := secretsRigAt(t, &envBackend{env: api.BotEnv{Vars: manySecrets[:6]}}, image.Pt(448, 260))
	scroll := func(label string) {
		for range 40 {
			if rig.inView(label) {
				return
			}
			rig.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(200, 120), Scroll: f32.Pt(0, 60)})
			rig.frame()
		}
		t.Fatalf("%s never scrolled into view", label)
	}
	scroll("Add secret")
	rig.click(t, rig.at(t, "Add secret"))
	rig.frame()
	if !rig.inView("Name") {
		t.Errorf("the start of the form is out of view:\n%s", rig.drawn())
	}
}

// Every page of the tab that scrolls has its bar in the tab's margin, right of
// the rows, never over them.
func TestBotTabBarStandsInTheMargin(t *testing.T) {
	routines := make([]api.Routine, 12)
	for i := range routines {
		routines[i] = api.Routine{ID: "r" + strconv.Itoa(i), SessionID: "s1", Name: "Heartbeat", Every: 30, Prompt: "look"}
	}
	for name, page := range map[string]func(*botTab) *widget.List{
		"main": func(tab *botTab) *widget.List { tab.settings.open = false; return &tab.list },
		"routine": func(tab *botTab) *widget.List {
			tab.settings.open = false
			tab.openForm(routines[0])
			return &tab.form.list
		},
		"settings": func(tab *botTab) *widget.List { return &tab.settings.list },
	} {
		tab, rig := secretsRigAt(t, &envBackend{env: api.BotEnv{Vars: manySecrets}}, image.Pt(448, 380)) // short enough for every page to scroll
		tab.bots.set("", []api.Bot{{SessionID: "s1", Role: "Team lead", DailyLimit: 48, Routines: routines}})
		list := page(tab)
		margin := 8 // the tab's inset, ui.Space(2)
		drag := func(x int) bool {
			list.Position.First, list.Position.Offset = 0, 0
			rig.settle(t)
			rig.dragAcross(f32.Pt(float32(x), 190), f32.Pt(float32(x), 300))
			rig.frame()
			return list.Position.First != 0 || list.Position.Offset != 0
		}
		if !drag(rig.size.X - margin/2) {
			t.Errorf("%s: a drag in the margin moved nothing: the bar is not there", name)
		}
		if drag(rig.size.X - margin - margin/2) {
			t.Errorf("%s: a drag on the rows' right edge scrolled: the bar lies over them", name)
		}
	}
}
