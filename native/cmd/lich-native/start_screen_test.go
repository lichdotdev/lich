package main

import (
	"encoding/json"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// startBackend is the backend behind a project with no session: it keeps the
// sessions born on it and every call made of it.
type startBackend struct {
	mu       sync.Mutex
	projects []backend.Project
	calls    []string
	bodies   map[string][]string
	settings map[string]string
	recent   []api.ChatRecentConversation
	// fail answers a method with this error, block holds it until closed.
	fail  map[string]string
	block map[string]chan struct{}
}

func (b *startBackend) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	method := strings.TrimPrefix(r.URL.Path, "/rpc/")
	b.mu.Lock()
	b.calls = append(b.calls, method)
	b.bodies[method] = append(b.bodies[method], string(body))
	fail, block := b.fail[method], b.block[method]
	b.mu.Unlock()
	if block != nil {
		<-block
	}
	if fail != "" {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": fail})
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	var reply any
	switch method {
	case api.StoreAddSessionInFolder.Name:
		var args []api.AddSessionInFolderOptions
		_ = json.Unmarshal(body, &args)
		for i := range b.projects {
			if len(args) == 1 && b.projects[i].ID == args[0].ProjectID {
				a := args[0]
				b.projects[i].Sessions = append(b.projects[i].Sessions, backend.Session{ID: a.SessionID, Label: a.Label, Kind: a.Kind, View: api.ViewChat})
				b.projects[i].ActiveSessionID = a.SessionID
				b.projects[i].NextSeq++
			}
		}
	case api.StoreLoadState.Name:
		reply = b.projects
	case api.StoreGetSetting.Name:
		var args []api.GetSettingOptions
		_ = json.Unmarshal(body, &args)
		if len(args) == 1 {
			reply = b.settings[args[0].ProjectID+"|"+args[0].Key]
		}
	case api.ChatRecent.Name:
		reply = b.recent
	}
	_ = json.NewEncoder(w).Encode(reply)
}

func (b *startBackend) called(method string) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.bodies[method])
}

// writes are the calls that change something.
func (b *startBackend) writes() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	reads := []string{api.StoreLoadState.Name, api.StoreGetSetting.Name, api.ChatRecent.Name, api.ProjectTree.Name}
	return slices.DeleteFunc(slices.Clone(b.calls), func(m string) bool { return slices.Contains(reads, m) })
}

func (b *startBackend) waitCalls(t *testing.T, method string, n int) []string {
	t.Helper()
	for deadline := time.Now().Add(chatSendHold + 5*time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if got := b.called(method); len(got) >= n {
			return got
		}
	}
	t.Fatalf("%s called %d times, want %d", method, len(b.called(method)), n)
	return nil
}

// startRig is a window on two projects with no session, drawing the start
// screen of the one on screen, with every provider of kinds installed.
func startRig(t *testing.T, kinds ...string) (*window, *frameRig, *startBackend) {
	t.Helper()
	if len(kinds) == 0 {
		kinds = []string{"claude"}
	}
	b := &startBackend{
		projects: []backend.Project{{ID: "p", Name: "lichtrack", Path: t.TempDir()}, {ID: "q", Name: "other", Path: t.TempDir()}},
		bodies:   map[string][]string{}, settings: map[string]string{}, fail: map[string]string{}, block: map[string]chan struct{}{},
	}
	srv := httptest.NewServer(http.HandlerFunc(b.serve))
	t.Cleanup(srv.Close)
	at, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(at.Port())
	client := backend.New(backend.Runtime{Port: port, Token: "tok"})

	r := newFrameRig(rigWindow, nil)
	foot := newFooterRig(t, nil).f
	foot.dock, foot.git = new(dock), new(gitPanel)
	u := &window{ctx: t.Context(), client: client, footer: foot, git: foot.git,
		terms:   &terminals{byID: map[string]*termView{}, invalidate: r.invalidate},
		editors: stageEditors{family: fonts.SystemMono, size: 13}}
	u.sidebar = newSidebar(&u.root)
	u.model = newModel(client, r.invalidate)
	u.model.launched, u.model.projects = true, slices.Clone(b.projects)
	u.model.setActiveProject("p")
	u.model.refs = newRefStore(client, r.invalidate)
	u.model.chat.kinds = slices.Clone(chatPrefKinds)
	m := providersMachine{loaded: true, globals: map[string]string{}}
	for _, k := range kinds {
		m.list = append(m.list, providerInfo{id: k, name: k, installed: true, enabled: true})
	}
	u.model.providers.machine = m
	u.settings = newSettingsScreen(u.ctx, client, &u.root, func() {})
	u.pulls, u.usageView, u.extension = new(pullsScreen), new(usageScreen), new(extensionScreen)
	u.palette = newCommandPalette(r.invalidate)
	u.dock, u.git, u.topbar = foot.dock, foot.git, &topbar{}
	u.worktree, u.extPanel = new(worktreeDialog), new(extensionPanel)
	var overlays ui.OverlayCount
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		th.Overlays = &overlays
		u.root.Layout(gtx, func(gtx C) D {
			u.startView(gtx, th)
			return D{Size: gtx.Constraints.Max}
		})
	}
	waitStart(t, u, r, "p")
	return u, r, b
}

// waitStart draws until project's start screen read what it draws.
func waitStart(t *testing.T, u *window, r *frameRig, project string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		r.settle(t)
		d := u.start.draft(project)
		if _, ok := d.read(d.asked); ok && d.asked != "" {
			r.settle(t)
			return
		}
	}
	t.Fatal("the start screen never read its facts")
}

// waitDrawn draws until label is on screen, for what lands off the frame.
func waitDrawn(t *testing.T, r *frameRig, label string) {
	t.Helper()
	for deadline := time.Now().Add(chatSendHold + 5*time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		r.frame()
		if r.shows(label) {
			return
		}
	}
	t.Fatalf("never drew %q:\n%s", label, r.drawn())
}

func startPane(u *window, project string) *chatPane { return u.chats.pane(startKey(project)) }

func attachTemp(t *testing.T, u *window, project string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	u.chats.attachIn(startKey(project), []backend.Attachment{{Path: path}})
	return path
}

func TestNothingExistsBeforeSend(t *testing.T) {
	u, r, b := startRig(t, "claude", "codex")
	r.typed("show the docs")
	path := attachTemp(t, u, "p")
	r.settle(t)
	if got := startPane(u, "p").editor.Text(); got != "show the docs" {
		t.Fatalf("the box holds %q", got)
	}
	if !r.shows(filepath.Base(path)) {
		t.Errorf("no card for the attachment:\n%s", r.drawn())
	}
	if w := b.writes(); len(w) != 0 {
		t.Fatalf("called before Send: %v", w)
	}
}

func TestTwoEntersMakeOneSessionAndOneMessage(t *testing.T) {
	u, r, b := startRig(t)
	gate := make(chan struct{})
	b.block[api.StoreAddSessionInFolder.Name] = gate
	r.typed("fix it")
	r.press(key.NameReturn)
	b.waitCalls(t, api.StoreAddSessionInFolder.Name, 1)
	// Typed while it is born, then Enter again: it is the new session's.
	r.typed("and this")
	r.press(key.NameReturn)
	r.press(key.NameReturn)
	close(gate)
	b.waitCalls(t, api.ChatPrompt.Name, 1)
	time.Sleep(chatSendHold / 4)
	if n := len(b.called(api.StoreAddSessionInFolder.Name)); n != 1 {
		t.Errorf("%d sessions born", n)
	}
	prompts := b.called(api.ChatPrompt.Name)
	if len(prompts) != 1 || !strings.Contains(prompts[0], `"text":"fix it"`) {
		t.Errorf("prompts %v", prompts)
	}
	sv, ok := u.model.activeSession()
	if !ok {
		t.Fatal("no session on the stage")
	}
	if got := u.chats.pane(sv.ID).editor.Text(); got != "and this" {
		t.Errorf("the new session's box holds %q", got)
	}
	if !startPane(u, "p").boxEmpty() {
		t.Errorf("the start box kept %q", startPane(u, "p").editor.Text())
	}
}

// Every provider with a chat is born and then given the message.
func TestTheFirstMessageFollowsTheBirthOfEveryProvider(t *testing.T) {
	for _, kind := range chatPrefKinds {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			u, r, b := startRig(t, kind)
			r.typed("hello")
			r.press(key.NameReturn)
			prompt := b.waitCalls(t, api.ChatPrompt.Name, 1)[0]
			born := b.called(api.StoreAddSessionInFolder.Name)
			if len(born) != 1 || !strings.Contains(born[0], `"kind":"`+kind+`"`) {
				t.Fatalf("born %v", born)
			}
			sv, _ := u.model.activeSession()
			if !strings.Contains(prompt, sv.ID) || !strings.Contains(prompt, `"text":"hello"`) {
				t.Errorf("prompt %s to session %s", prompt, sv.ID)
			}
		})
	}
}

// A Crush too old for a chat is offered none: the button takes the box's
// place, and what it opens is a session with no message.
func TestAnAgentWithNoChatOffersTheButton(t *testing.T) {
	u, r, b := startRig(t, "crush")
	u.model.chat.kinds = []string{"claude"}
	r.settle(t)
	if r.shows(i18n.T("chat.composer.placeholder", i18n.Args{"provider": "crush"})) {
		t.Fatalf("a box for an agent with no chat:\n%s", r.drawn())
	}
	r.clickLabel(t, i18n.T("shell.emptySessions.newSession"))
	if born := b.waitCalls(t, api.StoreAddSessionInFolder.Name, 1)[0]; !strings.Contains(born, `"kind":"crush"`) {
		t.Errorf("born %s", born)
	}
}

func TestAFailedBirthGivesEverythingBack(t *testing.T) {
	u, r, b := startRig(t)
	b.fail[api.StoreAddSessionInFolder.Name] = "the disk is full"
	path := attachTemp(t, u, "p")
	r.typed("fix it")
	r.press(key.NameReturn)
	waitDrawn(t, r, i18n.T("chat.start.failed", i18n.Args{"reason": "the disk is full"}))
	p := startPane(u, "p")
	if p.editor.Text() != "fix it" || len(p.attached) != 1 || p.attached[0].Path != path {
		t.Errorf("came back %q %v", p.editor.Text(), p.attached)
	}
	if n := len(b.called(api.ChatPrompt.Name)); n != 0 {
		t.Errorf("%d messages sent", n)
	}
	if _, ok := u.model.activeSession(); ok {
		t.Error("a session was left behind")
	}
}

// A birth answers in the middle of a frame too, after the box was filled.
func TestTheReasonWaitsForTheMessageToBeBack(t *testing.T) {
	u, r, b := startRig(t)
	b.fail[api.StoreAddSessionInFolder.Name] = "the disk is full"
	p, _ := u.model.project()
	d := u.start.draft(p.ID)
	u.startBirth(p, d, u.chats.pane("s9"), launchRequest{kind: "claude", id: "s9"}, chatMessage{text: "fix it"})
	if d.reason != "" {
		t.Errorf("says %q over a box that holds %q", d.reason, startPane(u, "p").editor.Text())
	}
	waitDrawn(t, r, i18n.T("chat.start.failed", i18n.Args{"reason": "the disk is full"}))
	if got := startPane(u, "p").editor.Text(); got != "fix it" {
		t.Errorf("came back %q", got)
	}
}

func TestAFailedFirstMessageStaysInItsSessionsBox(t *testing.T) {
	u, r, b := startRig(t)
	b.fail[api.ChatPrompt.Name] = "the agent would not start"
	r.typed("fix it")
	r.press(key.NameReturn)
	b.waitCalls(t, api.ChatPrompt.Name, 1)
	sv, ok := u.model.activeSession()
	if !ok {
		t.Fatal("no session on the stage")
	}
	p := u.chats.pane(sv.ID)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		p.mu.Lock()
		unsent := p.unsent.text
		p.mu.Unlock()
		if unsent == "fix it" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the message is not back in the session's box, %q", unsent)
		}
	}
	if !startPane(u, "p").boxEmpty() {
		t.Error("the start box took it too")
	}
}

func TestTheDraftStaysWithItsProject(t *testing.T) {
	u, r, _ := startRig(t)
	r.typed("for lichtrack")
	u.model.setActiveProject("q")
	waitStart(t, u, r, "q")
	if got := startPane(u, "q").editor.Text(); got != "" {
		t.Fatalf("the other project's box holds %q", got)
	}
	r.typed("for other")
	u.model.setActiveProject("p")
	r.settle(t)
	if got := startPane(u, "p").editor.Text(); got != "for lichtrack" {
		t.Errorf("came back to %q", got)
	}
}

// A pick is the session's birth value and no setting.
func TestAPickIsTheBirthValueAndNoSetting(t *testing.T) {
	u, r, b := startRig(t)
	choices, _ := json.Marshal([]api.ChatChoice{{ID: "opus", Label: "Opus"}, {ID: "haiku", Label: "Haiku"}})
	b.settings["|"+providerChoicesKey("claude", api.OptionModel)] = string(choices)
	b.settings["p|"+providerPrefKey("claude", api.OptionModel)] = "opus"
	u.start.frame()
	u.start.frame()
	waitDrawn(t, r, "Opus")
	r.clickLabel(t, "Opus")
	r.settle(t)
	r.clickLabel(t, "Haiku")
	r.settle(t)
	r.press(key.NameEscape)
	r.settle(t)
	r.typed("go")
	r.press(key.NameReturn)
	born := b.waitCalls(t, api.StoreAddSessionInFolder.Name, 1)[0]
	if !strings.Contains(born, `"model":"haiku"`) {
		t.Errorf("born %s", born)
	}
	if n := len(b.called(api.StoreSetSetting.Name)); n != 0 {
		t.Errorf("Settings written %d times", n)
	}
}

// What was typed and not sent is told apart from what a session born
// elsewhere took.
func TestASessionBornElsewhereLeavesTheDraftAndSaysSo(t *testing.T) {
	u, r, _ := startRig(t)
	r.typed("half a thought")
	u.model.projects[0].Sessions = []backend.Session{{ID: "other", Label: "Claude 1", Kind: "claude"}}
	u.model.setActive(u.ctx, "other")
	u.startWatch()
	if !u.toaster.Live(startKeptToast + "p") {
		t.Fatal("nothing said where the draft is")
	}
	u.toaster.Dismiss(startKeptToast + "p")
	u.startWatch()
	if u.toaster.Live(startKeptToast + "p") {
		t.Error("said twice")
	}
	if startPane(u, "p").editor.Text() != "half a thought" {
		t.Error("the draft is gone")
	}
}

// native/DESIGN.md › empty screens: the start screen's one button stands on
// the lifted fill, so it reads on an island.
func TestTheStartButtonStandsOnTheLiftedFill(t *testing.T) {
	u, r, _ := startRig(t, "crush")
	u.model.chat.kinds = nil
	r.ground = r.theme.Surface
	r.settle(t)
	text := labelBox(t, r, i18n.T("shell.emptySessions.newSession"))
	if in := image.Pt(text.Min.X-4, (text.Min.Y+text.Max.Y)/2); !pixelIs(t, r, in, r.theme.Lifted()) {
		t.Errorf("the button is filled %v, want the lifted fill %v", pixelAt(t, r, in), r.theme.Lifted())
	}
}

// Coming back from Settings, a session or another project reads again: the
// view, the preferences and the closed conversations may have changed.
func TestTheScreenReadsAgainWhenItComesBack(t *testing.T) {
	u, r, b := startRig(t)
	b.mu.Lock()
	b.settings["|"+sessionViewKey] = api.ViewTerminal
	b.mu.Unlock()
	// two frames with another screen over the stage
	u.start.frame()
	u.start.frame()
	waitDrawn(t, r, i18n.T("shell.emptySessions.newSession"))
}

// recentRig is a start screen listing one closed conversation, "Old talk".
func recentRig(t *testing.T) (*window, *frameRig, *startBackend) {
	t.Helper()
	u, r, b := startRig(t)
	b.mu.Lock()
	b.recent = []api.ChatRecentConversation{{SessionID: "old", Label: "Old talk", Conversation: "c"}}
	b.mu.Unlock()
	u.start.frame()
	u.start.frame()
	waitDrawn(t, r, "Old talk")
	return u, r, b
}

func TestAFailedReopenCanBeClickedAgain(t *testing.T) {
	_, r, b := recentRig(t)
	b.mu.Lock()
	b.fail[api.StoreReopenSession.Name] = "the card is gone"
	b.mu.Unlock()
	for deadline := time.Now().Add(5 * time.Second); len(b.called(api.StoreReopenSession.Name)) < 2; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("reopened %d times, want a second try after the failure", len(b.called(api.StoreReopenSession.Name)))
		}
		r.clickLabel(t, "Old talk")
	}
}

func TestTwoClicksReopenOneCard(t *testing.T) {
	_, r, b := recentRig(t)
	held := make(chan struct{})
	b.mu.Lock()
	b.block[api.StoreReopenSession.Name] = held
	b.mu.Unlock()
	defer close(held)
	r.clickLabel(t, "Old talk")
	b.waitCalls(t, api.StoreReopenSession.Name, 1)
	r.clickLabel(t, "Old talk")
	time.Sleep(50 * time.Millisecond)
	if n := len(b.called(api.StoreReopenSession.Name)); n != 1 {
		t.Errorf("reopened %d times", n)
	}
}

// The line under the box or the button names the branch, and on the start
// screen it is the click into Changes, the footer's branch item being gone.
func TestTheStartLinesBranchOpensChanges(t *testing.T) {
	screens := map[string]func(*window, *startBackend){
		"box":    func(*window, *startBackend) {},
		"button": func(u *window, _ *startBackend) { u.model.chat.kinds = []string{"codex"} },
		"no agent": func(u *window, _ *startBackend) {
			u.model.providers.machine = providersMachine{loaded: true}
		},
	}
	for name, set := range screens {
		t.Run(name, func(t *testing.T) {
			u, r, b := startRig(t)
			set(u, b)
			u.model.git[b.projects[0].Path] = backend.DiffStats{Branch: "trunk"}
			screen := r.draw
			r.draw = func(gtx C, th *ui.Theme) {
				u.footer.actGit(gtx)
				screen(gtx, th)
			}
			r.clickLabel(t, "trunk")
			if !u.git.open {
				t.Fatalf("the click missed Changes:\n%s", r.drawn())
			}
		})
	}
}

// topOf is the top of what is drawn as label.
func topOf(t *testing.T, r *frameRig, label string) int {
	t.Helper()
	for _, n := range r.nodes() {
		if n.Desc.Label == label {
			return n.Desc.Bounds.Min.Y
		}
	}
	t.Fatalf("nothing drawn as %q:\n%s", label, r.drawn())
	return 0
}

// The recent card keeps one distance from the line above it, under the box as
// under the button.
func TestTheRecentCardKeepsItsDistanceFromTheLine(t *testing.T) {
	gap := func(view string) int {
		u, r, b := recentRig(t)
		u.model.git[b.projects[0].Path] = backend.DiffStats{Branch: "trunk"}
		b.mu.Lock()
		b.settings["|"+sessionViewKey] = view
		b.mu.Unlock()
		u.start.frame()
		u.start.frame()
		if view == api.ViewTerminal {
			waitDrawn(t, r, i18n.T("shell.emptySessions.newSession"))
		}
		waitDrawn(t, r, "Old talk")
		r.settle(t)
		return topOf(t, r, i18n.T("shell.home.recent")) - topOf(t, r, "trunk")
	}
	if box, button := gap(api.ViewChat), gap(api.ViewTerminal); box != button {
		t.Errorf("the card stands %v under the line with the box, %v with the button", box, button)
	}
}

// To the pointer the branch of the start line is a button: a target tall
// enough and a tooltip, the line standing where it stood. The project's name
// beside it stays text.
func TestTheStartLinesBranchAnswersThePointer(t *testing.T) {
	u, r, b := startRig(t)
	u.model.git[b.projects[0].Path] = backend.DiffStats{Branch: "trunk"}
	screen := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		u.footer.actGit(gtx)
		screen(gtx, th)
	}
	r.settle(t)
	rest := r.glyph(t, "trunk")
	target, ok := r.smallestClickAt(rest)
	if !ok || target.Dy() < 24 {
		t.Errorf("the branch's click target is %v tall, want 24 or more", target.Dy())
	}
	tip := i18n.T("shell.footerBar.reviewChanges")
	r.hover(centre(target))
	r.now = r.now.Add(time.Second)
	waitDrawn(t, r, tip)
	if got := r.glyph(t, "trunk"); got != rest {
		t.Errorf("hover moved the branch from %v to %v", rest, got)
	}
	name := image.Pt(target.Min.X-20, (target.Min.Y+target.Max.Y)/2)
	r.click(t, f32.Pt(float32(name.X), float32(name.Y)))
	if u.git.open {
		t.Error("the project's name opened Changes")
	}
}
