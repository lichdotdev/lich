package main

import (
	"cmp"
	"image"
	"slices"
	"testing"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

var scatteredAgents = []backend.DetectedProvider{
	{ID: "claude", Name: "Claude Code", Installed: true},
	{ID: "codex", Name: "Codex", Installable: true},
	{ID: "crush", Name: "Crush", Installed: true},
}

// welcomeRowHeight is under a cell's height in rigWindow, so names that far
// apart stand on two rows.
const welcomeRowHeight = 80

// readingOrder is names as the screen reads them: by row, then by column.
func readingOrder(t *testing.T, r *frameRig, names ...string) []string {
	t.Helper()
	slices.SortFunc(names, func(a, b string) int {
		p, q := r.glyph(t, a), r.glyph(t, b)
		if d := p.Y - q.Y; d > welcomeRowHeight || d < -welcomeRowHeight {
			return d
		}
		return cmp.Compare(p.X, q.X)
	})
	return names
}

func wantOrder(t *testing.T, r *frameRig, when string, want ...string) {
	t.Helper()
	if got := readingOrder(t, r, slices.Clone(want)...); !slices.Equal(got, want) {
		t.Errorf("%s the agents read %v, want %v", when, got, want)
	}
}

func signClaudeIn(u *window) {
	u.model.profiles.list = []backend.Profile{{Slug: personalProfile, Name: "Personal", LoggedIn: true}}
	u.model.profiles.loaded = true
}

func TestTheFoundAgentsComeFirstAndStayPut(t *testing.T) {
	u, r, _ := welcomeRig(t, scatteredAgents)
	r.frames(3)
	wantOrder(t, r, "at first", "Crush", "Claude Code", "Codex")
	signClaudeIn(u)
	r.frames(3)
	wantOrder(t, r, "after a sign-in", "Crush", "Claude Code", "Codex")
	if u.welcome.main != "claude" {
		t.Errorf("the default is %q, want the first ready in the providers' own order", u.welcome.main)
	}
}

func TestASlowLoginIsWaitedForBeforeTheAgentsAreDrawn(t *testing.T) {
	u, r, _ := welcomeRig(t, scatteredAgents)
	u.model.profiles.loaded = false
	r.frame()
	if r.shows("Claude Code") || r.shows("Crush") {
		t.Fatalf("agents drawn before their logins were read:\n%s", r.drawn())
	}
	signClaudeIn(u)
	r.frame()
	wantOrder(t, r, "once the login landed", "Claude Code", "Crush", "Codex")
}

func TestALoginThatNeverAnswersHoldsNothingUp(t *testing.T) {
	u, r, _ := welcomeRig(t, scatteredAgents)
	u.model.profiles.loaded = false
	r.frames(4)
	wantOrder(t, r, "with no answer", "Crush", "Claude Code", "Codex")
	signClaudeIn(u)
	r.frames(3)
	wantOrder(t, r, "after the late answer", "Crush", "Claude Code", "Codex")
}

func TestSkipStandsUntilAnAgentIsReady(t *testing.T) {
	u, r, f := welcomeRig(t, installedClaude)
	r.frames(3)
	skip, cont := i18n.T("shell.welcome.skip"), i18n.T("shell.welcome.continue")
	if !r.shows(skip) || r.shows(cont) {
		t.Fatalf("no agent ready, want Skip alone:\n%s", r.drawn())
	}
	r.click(t, r.at(t, skip))
	r.frames(2)
	if u.welcome.open {
		t.Fatal("Skip left the Welcome open")
	}
	f.stored(t, providerDefaultKey+"@", "claude")
}

// A press that began on one button must not fire the one that took its place.
func TestSkipAndContinueNeverShareAClick(t *testing.T) {
	for _, from := range []string{"shell.welcome.skip", "shell.welcome.continue"} {
		u, r, _ := welcomeRig(t, installedClaude)
		ready := from == "shell.welcome.continue"
		u.model.profiles.list[0].LoggedIn = ready
		r.frames(3)
		p := r.at(t, i18n.T(from))
		r.hover(p)
		r.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p})
		r.frame()
		u.model.profiles.list[0].LoggedIn = !ready
		r.frames(1)
		r.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		r.frames(2)
		if !u.welcome.open {
			t.Errorf("a press on %s released as the button changed closed the Welcome", from)
		}
	}
}

func TestATerminalSignInSaysWhenItHappens(t *testing.T) {
	u, r, _ := welcomeRig(t, []backend.DetectedProvider{{ID: "opencode", Name: "opencode", Installed: true}})
	book := u.model.xdgProfiles["opencode"]
	book.list, book.loaded = []backend.Profile{{Slug: personalProfile}}, true
	u.settings.providers.bindXDG(u.model.xdgProfiles, func(string, string) bool { return false })
	r.frames(3)
	if !r.shows(i18n.T("shell.welcome.signInWithFirstProject")) {
		t.Fatalf("no word on when it signs in:\n%s", r.drawn())
	}
	if r.shows(i18n.T("shell.welcome.signIn")) || r.shows(i18n.T("shell.welcome.signedOut")) {
		t.Errorf("a Sign in that cannot run is still offered:\n%s", r.drawn())
	}
}

// A narrow Welcome has no flame asking for frames while the books wait: it
// asks for the one that draws them.
func TestTheWelcomeRedrawsItselfWhenTheWaitIsOver(t *testing.T) {
	u, r, _ := welcomeRig(t, scatteredAgents)
	u.model.profiles.loaded = false
	r.size = image.Pt(900, 700)
	// The frame by hand: the rig's own takes the wakeup for itself.
	r.draw(layout.Context{Ops: &r.ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(r.size), Source: r.router.Source(), Now: r.now}, r.theme)
	r.router.Frame(&r.ops)
	want := u.welcome.since.Add(welcomeOrderWait)
	if at, ok := r.router.WakeupTime(); !ok || !at.Equal(want) {
		t.Errorf("the next frame is asked for at %v (%v), want %v", at, ok, want)
	}
}
