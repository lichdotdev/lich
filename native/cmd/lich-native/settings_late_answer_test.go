package main

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// heard keeps every call a fake backend took, which its own channel would
// block on once full.
type heard struct {
	*gateBackend
	mu  sync.Mutex
	all []string
}

func hear(t *testing.T, b *gateBackend) *heard {
	h := &heard{gateBackend: b}
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go func() {
		for {
			select {
			case call := <-b.calls:
				h.mu.Lock()
				h.all = append(h.all, call)
				h.mu.Unlock()
			case <-done:
				return
			}
		}
	}()
	return h
}

// got are the bodies of the calls to method, those naming every one of words.
func (h *heard) got(method string, words ...string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var bodies []string
	for _, call := range h.all {
		body, ok := strings.CutPrefix(call, method+" ")
		if ok && !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(body, w) }) {
			bodies = append(bodies, body)
		}
	}
	return bodies
}

func (h *heard) hold(t *testing.T, method string) (release func()) {
	ch := make(chan struct{})
	h.holds.Store(method, ch)
	release = sync.OnceFunc(func() {
		h.holds.Delete(method)
		close(ch)
	})
	t.Cleanup(release)
	return release
}

// lateRig is Settings over this computer and the servers box and den, each
// with a project "p" of its own, so a call on the wrong one still lands.
type lateRig struct {
	*frameRig
	u               *window
	s               *settingsScreen
	local, box, den *heard
	projects        []settingsProject
}

// lateLooks is how many times a test looks for an answer that must not land.
const lateLooks = 40

var boxProject = backend.Key("box", "p")

func newLateRig(t *testing.T) *lateRig {
	t.Helper()
	u, local, box := boxSettings(t)
	den := newServerBackend(t)
	l := &lateRig{u: u, s: u.settings, local: hear(t, local.gateBackend), box: hear(t, box.gateBackend), den: hear(t, den.gateBackend),
		projects: []settingsProject{{id: "p", name: "here", path: "/repo"}, {id: boxProject, name: "there", path: backend.Key("box", "/repo"), server: "devbox"}}}
	for _, b := range []*heard{l.local, l.box, l.den} {
		b.setAnswer(api.ProvidersDetect.Name, []backend.DetectedProvider{{ID: claudeKind, Name: "Claude Code", Binary: "claude", Installed: true}})
		b.setAnswer(api.SystemSandboxBackend.Name, "bwrap")
	}
	if err := u.addServer("den", runtimeOf(den.srv)); err != nil {
		t.Fatal(err)
	}
	u.model.remotes.set([]backend.Server{{ID: "box", Name: "devbox", State: api.ServerReady}, {ID: "den", Name: "den", State: api.ServerReady}})
	for _, server := range []string{"", "box", "den"} {
		if err := u.model.providersOn(server).reload(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	l.s.vcs.pathOf = u.model.projectPath
	l.s.vcs.gitLab = func(string) bool { return false }
	l.frameRig = newFrameRig(rigSettingsSize, nil)
	l.s.root, l.s.invalidate = new(ui.Root), l.invalidate
	l.s.serverRows = u.serverSettingsRows
	l.s.library.store, l.s.subagents.store = &u.model.library, &u.model.subagentCards
	l.draw = func(gtx C, th *ui.Theme) {
		l.s.root.Layout(gtx, func(gtx C) D {
			l.s.layoutSandboxDialog(gtx, th)
			l.s.layoutProviderDialog(gtx, th)
			l.s.layoutProfileDialogs(gtx, th)
			l.s.layout(gtx, th, l.projects)
			th.Toaster(&u.toaster).Layout(gtx)
			return D{Size: gtx.Constraints.Max}
		})
	}
	return l
}

// open shows section in scope, its machine read.
func (l *lateRig) open(t *testing.T, scope, section string) {
	t.Helper()
	l.s.show(scope, l.projects)
	l.s.openSection(section)
	l.untilDrawn(t, "the sandbox was read", func() bool { return l.s.sandbox.snapshot().loaded })
}

func (l *lateRig) untilDrawn(t *testing.T, what string, ok func() bool) {
	t.Helper()
	waitFor(t, what, func() bool { l.frames(1); return ok() })
}

// close takes project id's tab away, as another client closing it does.
func (l *lateRig) close(id string) {
	l.projects = slices.DeleteFunc(slices.Clone(l.projects), func(p settingsProject) bool { return p.id == id })
	l.u.model.mu.Lock()
	l.u.model.projects = slices.DeleteFunc(slices.Clone(l.u.model.projects), func(p backend.Project) bool { return p.ID == id })
	l.u.model.mu.Unlock()
}

func (l *lateRig) removeBox() {
	l.u.model.remotes.set([]backend.Server{{ID: "den", Name: "den", State: api.ServerReady}})
	l.u.removeServer("box")
}

// silent fails when any backend was written method.
func (l *lateRig) silent(t *testing.T, method string, words ...string) {
	t.Helper()
	for name, b := range map[string]*heard{"this computer": l.local, "box": l.box, "den": l.den} {
		if got := b.got(method, words...); len(got) > 0 {
			t.Errorf("%s got %s %s, want nothing written", name, method, got)
		}
	}
}

const claudeBin = `"claude.bin"`

// pick opens Claude Code's binary picker in scope, left open.
func (l *lateRig) pick(t *testing.T, scope string) (answer func()) {
	t.Helper()
	l.open(t, scope, sectionProviders)
	l.s.providers.open = claudeKind
	l.local.setAnswer(api.ProjectPickFile.Name, "/opt/claude")
	release := l.local.hold(t, api.ProjectPickFile.Name)
	l.waitFor(t, i18n.T("settings.providerBinary.browse"))
	l.clickLabel(t, i18n.T("settings.providerBinary.browse"))
	waitFor(t, "the picker opened", func() bool { return len(l.local.got(api.ProjectPickFile.Name)) == 1 })
	return release
}

func TestAPickedBinaryStaysWhereItsPickerOpened(t *testing.T) {
	for _, c := range []struct{ name, scope, project, moved string }{
		{"nothing moved", "", "", ""},
		{"Global, then a server", "", "", serverScope("box")},
		{"Global, then a server's project", "", "", boxProject},
		{"a project, then a server", "p", "p", serverScope("den")},
		{"a project, then Global", "p", "p", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newLateRig(t)
			answer := l.pick(t, c.scope)
			l.open(t, c.moved, sectionProviders)
			l.s.providers.open = claudeKind
			answer()
			waitFor(t, "the path was saved on this computer", func() bool {
				return len(l.local.got(api.StoreSetSetting.Name, claudeBin, "/opt/claude", `"projectId":"`+c.project+`"`)) == 1
			})
			l.frames(3)
			for _, server := range []*heard{l.box, l.den} {
				if got := server.got(api.StoreSetSetting.Name); len(got) > 0 {
					t.Errorf("a server was given this computer's path: %s", got)
				}
			}
			if got := l.s.providers.bin.editor.Text(); c.moved != c.scope && got != "" {
				t.Errorf("the field on screen holds the other scope's %q", got)
			}
		})
	}
}

// A machine is a server's too: the picked path un-parks the layer it was
// picked for, not one of the scope on screen.
func TestAPickedBinaryUnparksItsOwnLayer(t *testing.T) {
	l := newLateRig(t)
	l.u.model.providers.setGlobal(providerBinOffKey(claudeKind), "true")
	answer := l.pick(t, "")
	l.open(t, serverScope("box"), sectionProviders)
	answer()
	waitFor(t, "the layer was put back", func() bool {
		return len(l.local.got(api.StoreSetSetting.Name, `"claude.bin.off"`, `"value":""`)) == 1
	})
	if got := l.box.got(api.StoreSetSetting.Name); len(got) > 0 {
		t.Errorf("box got %s", got)
	}
}

func TestAPickedBinaryOfAClosedProjectIsSavedNowhere(t *testing.T) {
	l := newLateRig(t)
	answer := l.pick(t, "p")
	l.close("p")
	l.frames(3)
	answer()
	l.untilDrawn(t, "the person was told", func() bool { return l.shows("Could not change it: the project is no longer open") })
	l.silent(t, api.StoreSetSetting.Name, claudeKind)
}

var foundSkills = backend.Library{Found: []backend.LibraryFound{{Kind: api.LibrarySkill, Name: "one"}, {Kind: api.LibrarySkill, Name: "two"}}}

// moveAll presses Move in all on box's Skills, its first move left running.
func (l *lateRig) moveAll(t *testing.T) (answer func()) {
	t.Helper()
	l.box.setAnswer(api.LibraryList.Name, foundSkills)
	if err := l.s.library.store.load(t.Context(), l.u.client.For(serverScope("box"))); err != nil {
		t.Fatal(err)
	}
	l.open(t, serverScope("box"), sectionSkills)
	release := l.box.hold(t, api.LibraryMoveIn.Name)
	l.pressLabel(t, i18n.T("settings.librarySettings.moveInAll"))
	waitFor(t, "the first move started", func() bool { return len(l.box.got(api.LibraryMoveIn.Name, `"one"`)) == 1 })
	return release
}

func TestMoveAllEndsOnTheMachineItStartedOn(t *testing.T) {
	for name, moved := range map[string]string{"nothing moved": serverScope("box"), "this computer": "", "another server": serverScope("den")} {
		t.Run(name, func(t *testing.T) {
			l := newLateRig(t)
			answer := l.moveAll(t)
			l.open(t, moved, sectionSkills)
			answer()
			waitFor(t, "the run ended", func() bool { return !l.s.library.isMoving() })
			if got := l.box.got(api.LibraryMoveIn.Name); len(got) != 2 {
				t.Errorf("box moved %s, want both", got)
			}
			if got := append(l.local.got(api.LibraryMoveIn.Name), l.den.got(api.LibraryMoveIn.Name)...); len(got) > 0 {
				t.Errorf("another machine moved %s", got)
			}
		})
	}
}

func TestMoveAllStopsWithItsServer(t *testing.T) {
	l := newLateRig(t)
	answer := l.moveAll(t)
	l.removeBox()
	l.frames(3)
	answer()
	l.untilDrawn(t, "the person was told", func() bool {
		return l.shows("Could not move two in: " + backend.ErrServerGone.Error())
	})
	if got := append(l.local.got(api.LibraryMoveIn.Name), l.den.got(api.LibraryMoveIn.Name)...); len(got) > 0 {
		t.Errorf("another machine moved %s", got)
	}
}

// loosen opens the sandbox's confirmation in scope.
func (l *lateRig) loosen(t *testing.T, scope string) {
	t.Helper()
	l.open(t, scope, sectionSandbox)
	l.s.chooseRung(launchProvider{id: claudeKind, name: "Claude Code"}, rungEverywhere, rungOff)
	l.frames(2)
	if !l.shows("Leave unconfined") {
		t.Fatalf("no confirmation:\n%s", l.drawn())
	}
}

func TestALoosenedSandboxIsItsProjectsAlone(t *testing.T) {
	for _, scope := range []string{"p", boxProject} {
		t.Run(scopeName(scope), func(t *testing.T) {
			l := newLateRig(t)
			l.loosen(t, scope)
			l.s.sandbox.confirm.Click()
			l.frames(2)
			owner := map[string]*heard{"p": l.local, boxProject: l.box}[scope]
			waitFor(t, "the project was written", func() bool {
				return len(owner.got(api.StoreSetSetting.Name, sandboxKey(claudeKind), `"projectId":"p"`, `"off"`)) == 1
			})
		})
	}
}

func scopeName(scope string) string { return strings.ReplaceAll(scope, "\x1f", "/") }

func TestALoosenedSandboxOfAGoneProjectIsWrittenNowhere(t *testing.T) {
	for name, gone := range map[string]struct {
		scope string
		take  func(*lateRig)
	}{
		"this computer's tab closed": {"p", func(l *lateRig) { l.close("p") }},
		"a server's tab closed":      {boxProject, func(l *lateRig) { l.close(boxProject) }},
		"the server removed":         {boxProject, func(l *lateRig) { l.close(boxProject); l.removeBox() }},
	} {
		t.Run(name, func(t *testing.T) {
			// before: the answer comes in the very frame the tab is gone from.
			for _, before := range []int{0, 1, 3} {
				l := newLateRig(t)
				l.loosen(t, gone.scope)
				gone.take(l)
				l.frames(before)
				l.s.sandbox.confirm.Click()
				l.frames(3)
				if l.shows("Leave unconfined") || l.s.sandbox.asking {
					t.Error("the confirmation outlived its project")
				}
				l.silent(t, api.StoreSetSetting.Name, claudeKind)
			}
		})
	}
}

func TestSkippedPromptsStayOnTheMachineAskedAbout(t *testing.T) {
	for name, moved := range map[string]string{"nothing moved": serverScope("box"), "this computer": "", "another server": serverScope("den")} {
		t.Run(name, func(t *testing.T) {
			l := newLateRig(t)
			l.open(t, serverScope("box"), sectionProviders)
			l.s.chooseSkip(providerInfo{id: claudeKind, name: "Claude Code"}, skipNever, skipEverywhere)
			l.frames(2)
			l.s.show(moved, l.projects)
			l.s.providers.confirm.Click()
			l.frames(3)
			if moved == serverScope("box") {
				waitFor(t, "both keys were written on box", func() bool {
					return len(l.box.got(api.StoreSetSetting.Name, "skip-permissions", `"true"`)) == 2
				})
				return
			}
			if l.s.providers.asking {
				t.Error("the question about box is up on another machine")
			}
			l.silent(t, api.StoreSetSetting.Name, claudeKind)
		})
	}
}

// A profile dialog names a profile of one machine; the next one may hold a
// profile of the same slug.
func TestAProfileDialogClosesWithItsMachine(t *testing.T) {
	l := newLateRig(t)
	l.open(t, serverScope("box"), sectionProviders)
	of := l.s.providers.profiles(claudeKind)
	l.s.startDelete(of, backend.Profile{Slug: "work", Name: "Work"})
	l.frames(2)
	l.s.show("", l.projects)
	of.flow.confirm.Click()
	l.s.providers.profiles(claudeKind).flow.confirm.Click()
	l.frames(3)
	if l.s.providers.profiles(claudeKind).flow.view().open {
		t.Error("the question about box's profile is up on this computer")
	}
	l.silent(t, "claudeprofile.DeleteProfile")
}

func TestALateProfileCallStaysOnItsMachine(t *testing.T) {
	l := newLateRig(t)
	l.open(t, serverScope("box"), sectionProviders)
	of := l.s.providers.profiles(claudeKind)
	l.open(t, "", sectionProviders)
	l.s.updateLook(of, "work", backend.ProfileUpdate{})
	if len(l.box.got("claudeprofile.UpdateProfile")) != 1 || len(l.local.got("claudeprofile.UpdateProfile")) != 0 {
		t.Error("box's profile was changed on this computer")
	}
}

// The same setting written on two machines in a row is two writes, however
// long the first machine takes.
func TestAWriteOnOneMachineIsNotDroppedForAnothers(t *testing.T) {
	l := newLateRig(t)
	l.open(t, serverScope("box"), sectionProviders)
	release := l.box.hold(t, api.StoreSetSetting.Name)
	l.s.writeSkip(serverScope("box"), claudeKind, skipWorktrees)
	waitFor(t, "box's first write is under way", func() bool { return len(l.box.got(api.StoreSetSetting.Name)) == 1 })
	l.open(t, "", sectionProviders)
	l.s.writeSkip("", claudeKind, skipEverywhere)
	release()
	for name, b := range map[string]*heard{"box": l.box, "this computer": l.local} {
		waitFor(t, name+" has both keys", func() bool { return len(b.got(api.StoreSetSetting.Name, "skip-permissions")) == 2 })
	}
}

// The sidebar's footer writes a project's profile whatever Settings shows.
func TestAProjectsKeyIsWrittenOnItsOwnMachine(t *testing.T) {
	l := newLateRig(t)
	l.s.writeProviderKey(claudeProfileKey, boxProject, "work", nil)
	waitFor(t, "box has it", func() bool { return len(l.box.got(api.StoreSetSetting.Name, claudeProfileKey, `"projectId":"p"`)) == 1 })
	if got := l.local.got(api.StoreSetSetting.Name); len(got) > 0 {
		t.Errorf("this computer got %s", got)
	}
	if _, own := l.u.model.providersOn("box").snapshot().projectProfiles.set(claudeProfileKey, boxProject); !own {
		t.Error("box's providers do not show the profile")
	}
}

func TestARefusedSubagentSwitchIsReadAgainWhereItWasPressed(t *testing.T) {
	l := newLateRig(t)
	l.open(t, serverScope("box"), sectionSubagents)
	l.box.failing.Store(api.SubagentSetCards.Name, true)
	release := l.box.hold(t, api.SubagentSetCards.Name)
	l.waitFor(t, "Claude Code")
	l.click(t, l.controlOf(t, "Claude Code"))
	waitFor(t, "the switch was sent", func() bool { return len(l.box.got(api.SubagentSetCards.Name)) == 1 })
	l.open(t, "", sectionSubagents)
	reads, here := len(l.box.got(api.SubagentCards.Name)), len(l.local.got(api.SubagentCards.Name))
	release()
	waitFor(t, "box was read again", func() bool { return len(l.box.got(api.SubagentCards.Name)) == reads+1 })
	if got := len(l.local.got(api.SubagentCards.Name)); got != here {
		t.Error("this computer was read in box's place")
	}
}

// What box says of git, gh and its identity is box's: neither drawn nor
// offered for saving on the next machine.
func TestVersionControlAnswersStayWithTheirMachine(t *testing.T) {
	l := newLateRig(t)
	l.box.setAnswer(api.ProjectGlobalCommitIdentity.Name, backend.CommitIdentity{Name: "Box", Email: "box@example.com"})
	l.box.setAnswer(api.ProjectGitHubAccounts.Name, []string{"github.com/box"})
	v := &l.s.vcs
	identity := func() *backend.CommitIdentity { v.mu.Lock(); defer v.mu.Unlock(); return v.setup.global }
	accounts := func() []string { v.mu.Lock(); defer v.mu.Unlock(); return v.accounts }

	l.open(t, serverScope("box"), sectionVersionControl)
	l.untilDrawn(t, "box answered", func() bool { return identity() != nil && len(accounts()) == 1 })
	l.local.hold(t, api.ProjectGlobalCommitIdentity.Name)
	l.local.hold(t, api.ProjectGitHubAccounts.Name)
	l.open(t, "", sectionVersionControl)
	if identity() != nil || accounts() != nil {
		t.Errorf("this computer shows box's identity %+v and accounts %q", identity(), accounts())
	}
}

func TestALateVersionControlAnswerIsDropped(t *testing.T) {
	l := newLateRig(t)
	l.box.setAnswer(api.ProjectGitHubAccounts.Name, []string{"github.com/box"})
	l.local.setAnswer(api.ProjectGitHubAccounts.Name, []string{"github.com/here"})
	release := l.box.hold(t, api.ProjectGitHubAccounts.Name)
	v := &l.s.vcs
	first := func() string {
		v.mu.Lock()
		defer v.mu.Unlock()
		return strings.Join(v.accounts, " ")
	}
	l.open(t, serverScope("box"), sectionVersionControl)
	waitFor(t, "box was asked", func() bool { return len(l.box.got(api.ProjectGitHubAccounts.Name)) == 1 })
	l.open(t, "", sectionVersionControl)
	l.untilDrawn(t, "this computer answered", func() bool { return first() == "github.com/here" })
	release()
	for range lateLooks {
		time.Sleep(5 * time.Millisecond)
		if got := first(); got != "github.com/here" {
			t.Fatalf("this computer lists %q", got)
		}
	}
}

func TestAnIdentityIsSavedWhereItWasTyped(t *testing.T) {
	l := newLateRig(t)
	l.open(t, serverScope("box"), sectionVersionControl)
	v := &l.s.vcs
	release := l.box.hold(t, api.ProjectSetGlobalCommitIdentity.Name)
	v.setup.form.name.SetText("Box")
	v.setup.form.email.SetText("box@example.com")
	v.saveIdentity(l.s)
	waitFor(t, "box was asked", func() bool { return len(l.box.got(api.ProjectSetGlobalCommitIdentity.Name)) == 1 })
	l.box.failing.Store(api.ProjectSetGlobalCommitIdentity.Name, true)
	l.open(t, "", sectionVersionControl)
	release()
	l.untilDrawn(t, "the person was told", func() bool { return l.shows("Could not change it: failing") })
	if got := v.setupFailure(); got != "" {
		t.Errorf("this computer's page says %q", got)
	}
}

// A sandbox read under way when the scope moves says nothing of the next
// machine.
func TestALateSandboxReadIsDropped(t *testing.T) {
	l := newLateRig(t)
	l.box.setAnswer(api.SystemSandboxBackend.Name, "sandbox-exec")
	release := l.box.hold(t, api.SystemSandboxBackend.Name)
	l.s.show(serverScope("box"), l.projects)
	waitFor(t, "box was asked", func() bool { return len(l.box.got(api.SystemSandboxBackend.Name)) > 0 })
	l.open(t, "", sectionSandbox)
	release()
	for range lateLooks {
		time.Sleep(5 * time.Millisecond)
		if got := l.s.sandbox.snapshot().backend; got != "bwrap" {
			t.Fatalf("this computer confines with box's %q", got)
		}
	}
}
