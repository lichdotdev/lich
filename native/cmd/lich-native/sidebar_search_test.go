package main

import (
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"github.com/lichdotdev/lich/native/i18n"
)

func searchRig(t *testing.T) *botsRig {
	t.Helper()
	b := newBotsRig(t)
	b.s.widthRem = 15
	p := &b.m.projects[0]
	p.Sessions = append(p.Sessions, ss("plan", "patch")...)
	p.Sessions[3].OriginSessionID = "alpha"
	b.m.active = "plan"
	b.frames(3)
	b.click(t, f32.Pt(186, 22))
	b.frames(3)
	if !b.s.header.open || !b.router.Source().Focused(&b.s.header.query) || b.shows("New") || b.shows("Running") || b.shows("alpha") {
		t.Fatalf("empty search should replace New and keep Sessions: %s", b.drawn())
	}
	return b
}

func TestSidebarSearchBothLists(t *testing.T) {
	b := searchRig(t)
	b.router.Queue(key.EditEvent{Text: "a"})
	b.frames(5)
	if !b.showsAll("SESSIONS", "BOTS", "alpha", "beta", "plan", "patch", "launch") || b.shows("ops") {
		t.Fatal(b.drawn())
	}
	if got := b.onScreen(t, "alpha", "patch", "plan", "beta", "launch"); !slices.Equal(got, []string{"plan", "beta", "launch", "alpha", "patch"}) {
		t.Fatal(got)
	}
	b.clickLabel(t, "alpha")
	if !slices.ContainsFunc(b.acts, func(a sidebarAction) bool { return a.activate == "alpha" }) || !b.s.header.open {
		t.Fatal("opening a bot lost the search or the activation")
	}
	b.m.active = "alpha"
	b.frames(3)
	if !b.m.botsListShown() || !b.shows("plan") {
		t.Fatal(b.drawn())
	}
	b.click(t, f32.Pt(186, 22))
	b.frames(2)
	if b.s.header.open || b.shows("plan") || !b.shows("ops") {
		t.Fatal(b.drawn())
	}
}

func TestSidebarSearchMenu(t *testing.T) {
	b := searchRig(t)
	reportStatus(b.m, "plan", statusBusy)
	reportStatus(b.m, "patch", statusBusy)
	menu := func(label string) {
		b.click(t, f32.Pt(162, 22))
		b.frames(3)
		if !b.showsAll("Any status", "Running", "Waiting", "Unread", "Idle", "2") {
			t.Fatal(b.drawn())
		}
		b.clickMenu(t, label)
		b.frames(4)
	}
	menu("Running")
	if !b.showsAll("Running", "alpha", "patch", "plan") || b.shows("beta") {
		t.Fatal(b.drawn())
	}
	menu("Idle")
	if !b.showsAll("beta", "patch") {
		t.Fatal(b.drawn())
	}
	menu("Any status")
	if b.shows("alpha") || b.s.header.filter().narrows() {
		t.Fatal(b.drawn())
	}
	b.press(key.NameEscape)
	b.frames(2)
	if b.s.header.open {
		t.Fatal("Escape did not restore New")
	}
}

func TestSidebarSearchProviders(t *testing.T) {
	for _, kind := range []string{"claude", "codex", "antigravity", "opencode", "omp", "crush", "cursor", "kiro"} {
		t.Run(kind, func(t *testing.T) {
			b := searchRig(t)
			for i := range b.m.projects[0].Sessions {
				b.m.projects[0].Sessions[i].Kind = kind
			}
			b.router.Queue(key.EditEvent{Text: "PATch"})
			b.frames(4)
			if !b.showsAll("BOTS", "alpha", "patch") || b.shows("SESSIONS") || b.shows("beta") {
				t.Fatal(b.drawn())
			}
			b.router.Queue(key.EditEvent{Text: "zzz"})
			b.frames(4)
			if b.shows("BOTS") || !b.shows("No results") {
				t.Fatal(b.drawn())
			}
			b.press(key.NameEscape)
			b.frames(2)
			if b.s.header.open || !b.shows("New") {
				t.Fatal(b.drawn())
			}
		})
	}
}

func TestSidebarSearchKeyboardAndHeldOrder(t *testing.T) {
	b := searchRig(t)
	b.click(t, f32.Pt(162, 22))
	b.frames(3)
	b.press(key.NameUpArrow)
	b.press(key.NameReturn)
	b.frames(3)
	if !b.s.header.phases[phaseIdle] || !b.router.Source().Focused(&b.s.header.query) {
		t.Fatalf("Up then Enter should pick Idle and return to search: %s", b.drawn())
	}
	u := &window{model: b.m, sidebar: b.s}
	b.hover(b.glyphAt(t, "beta"))
	b.move()
	var ids []string
	for _, card := range u.hotkeyCards() {
		if card.shown {
			ids = append(ids, card.id)
		}
	}
	if !slices.Equal(ids, []string{"plan", "beta", "alpha", "patch"}) {
		t.Fatal(ids)
	}
	b.hover(f32.Pt(450, 580))
	b.frames(3)
	if b.glyph(t, "alpha").Y >= b.glyph(t, "beta").Y {
		t.Fatal("search did not release the order")
	}
}

func TestSidebarSearchOpensChannel(t *testing.T) {
	b := searchRig(t)
	b.router.Queue(key.EditEvent{Text: "launch"})
	b.frames(4)
	b.clickMenu(t, "launch")
	if !slices.ContainsFunc(b.acts, func(a sidebarAction) bool { return a.channel == "c" }) || !b.s.header.open {
		t.Fatal("channel activation lost")
	}
}

func TestSidebarSearchKeepsChannelRenameUntilItsRowLeaves(t *testing.T) {
	b := searchRig(t)
	b.router.Queue(key.EditEvent{Text: "a"})
	b.frames(4)
	edit := b.s.renames[channelRowPrefix+"c"]
	edit.Start("launch")
	b.frames(2)
	b.hover(f32.Pt(450, 580))
	b.move()
	if !edit.Active() || b.glyph(t, "beta").Y >= b.glyph(t, "alpha").Y {
		t.Fatal("the rename or its position was lost when the bots moved")
	}
	b.click(t, f32.Pt(186, 22))
	b.frames(3)
	if b.s.renames[channelRowPrefix+"c"] != nil || b.s.holdsKeys() {
		t.Fatal("the hidden channel rename still holds the keyboard")
	}
}

func TestSidebarSearchButtonHints(t *testing.T) {
	b := searchRig(t)
	for _, button := range []struct {
		x    float32
		hint string
	}{{162, "Filter by status"}, {186, "Close search"}} {
		b.hover(f32.Pt(button.x, 22))
		b.frames(3)
		if !b.shows(button.hint) {
			t.Errorf("missing %q on hover", button.hint)
		}
	}
}

func TestSidebarSearchStepsFromOutsideTheResults(t *testing.T) {
	b := searchRig(t)
	u, backend := newGateWindow(t)
	u.model, u.sidebar = b.m, b.s
	keys := newTerminalRig(t)
	keys.outside = true
	b.m.projects[0].Sessions = append(b.m.projects[0].Sessions, ss("hidden")...)
	b.m.active = "hidden"
	b.router.Queue(key.EditEvent{Text: "a"})
	b.frames(4)
	if b.shows("hidden") || !b.showsAll("plan", "beta", "alpha", "patch") {
		t.Fatal(b.drawn())
	}
	for _, tc := range []struct {
		mods key.Modifiers
		want string
	}{{key.ModCtrl, "plan"}, {key.ModCtrl | key.ModShift, "patch"}} {
		b.m.active = "hidden"
		keys.router.Queue(chord(key.NameTab, tc.mods))
		fired, _ := keys.frame(t, always)
		u.runHotkeys(C{}, fired)
		if got := u.activeSessionID(); got != tc.want {
			t.Fatalf("Tab with %v from a hidden session reached %q, want %q", tc.mods, got, tc.want)
		}
		backend.await(t, "store.SetActiveSession")
	}
	b.m.active = "hidden"
	b.router.Queue(key.EditEvent{Text: "zzz"})
	b.frames(4)
	if !b.shows("No results") || b.shows("hidden") || len(u.hotkeyCards()) != 0 {
		t.Fatal(b.drawn())
	}
	for _, step := range []int{-1, 1} {
		u.hotkeyStep(step)
		if got := u.activeSessionID(); got != "hidden" {
			t.Fatalf("step %d with no matches changed the stage to %q", step, got)
		}
	}
}

func TestSidebarSearchKeepsTheExtraStateCountBesideALongLabel(t *testing.T) {
	b := searchRig(t)
	inLocale(t, i18n.RU)
	b.s.widthRem = sidebarMinRem
	b.frames(2)
	for _, phase := range []sessionPhase{phaseRunning, phaseIdle} {
		b.click(t, f32.Pt(146, 22))
		b.frames(3)
		b.clickMenu(t, phaseChipLabel(phase))
		b.frames(3)
	}
	b.router.Queue(key.EditEvent{Text: "patch"})
	b.frames(3)
	if !b.shows("+1") || b.s.header.query.Text() != "patch" || !b.shows("patch") {
		t.Fatalf("lost the extra state count or the query: %s", b.drawn())
	}
}
