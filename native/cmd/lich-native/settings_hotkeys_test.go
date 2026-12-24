package main

import (
	"context"
	"encoding/json"
	"image"
	"runtime"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
)

func TestTheHotkeysSectionIsSearchableByEveryActionLabel(t *testing.T) {
	for _, a := range hotkeyActions {
		found := false
		for _, h := range searchSettings(a.label) {
			found = found || (h.section == sectionHotkeys && h.title == a.label)
		}
		if !found {
			t.Errorf("%q is not found in Hotkeys", a.label)
		}
	}
	hits := searchSettings("Command palette")
	if len(hits) == 0 || hits[0].path() != "General › Hotkeys" {
		t.Errorf("command palette: %+v; a row's path is its nav group and page", hits)
	}
}

func TestHotkeyRowsFollowTheGroupsInOrder(t *testing.T) {
	entries := sectionByID(sectionHotkeys).rows
	if len(entries) != len(hotkeyActions) {
		t.Fatalf("%d rows for %d actions", len(entries), len(hotkeyActions))
	}
	seen := map[string]bool{}
	last := ""
	for _, e := range entries {
		if group := e.groupText(); group != last {
			if seen[group] {
				t.Fatalf("group %q comes back after another: the pane draws one heading per group", group)
			}
			seen[group], last = true, group
		}
	}
}

// Bindings are stored with every action, an unassigned one as an empty key,
// and read back.
func TestHotkeysStoreEveryAction(t *testing.T) {
	f, client := newSidebarBackend(t)
	s := newSettingsScreen(context.Background(), client, nil, func() {})
	if err := s.loadHotkeys(); err != nil || !equalBindings(s.hotkeys.current(), defaultHotkeys()) {
		t.Fatalf("nothing stored: %v", err)
	}
	s.setHotkey(hotkeyNewSession, combo{Mod: true, Shift: true, Key: "j"})
	s.setHotkey(hotkeyQuit, combo{Mod: true, Alt: true, Key: "q"})
	s.setHotkey(hotkeySplitBelow, comboUnassigned)
	waitForSetting(t, f, hotkeysSettingKey+"@", mustStringify(t, s.hotkeys.current()))

	var raw map[string]map[string]any
	if err := json.Unmarshal([]byte(f.settings[hotkeysSettingKey+"@"]), &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != len(hotkeyActions) {
		t.Errorf("stored %d actions, want all %d", len(raw), len(hotkeyActions))
	}
	if got := raw["splitBelow"]; got["key"] != "" || got["mod"] != false {
		t.Errorf("splitBelow = %v, want the unassigned shape", got)
	}

	again := newSettingsScreen(context.Background(), client, nil, func() {})
	if err := again.loadHotkeys(); err != nil {
		t.Fatal(err)
	}
	if got := again.hotkeys.current()[hotkeyNewSession]; got.Key != "j" {
		t.Errorf("reopened with newSession = %+v", got)
	}
	again.resetHotkey(hotkeyNewSession)
	if got := again.hotkeys.current()[hotkeyNewSession]; got != defaultHotkeys()[hotkeyNewSession] {
		t.Errorf("after reset: %+v", got)
	}
}

func TestACorruptStoredValueReadsAsTheDefaultsAndNeverFailsTheLaunch(t *testing.T) {
	f, client := newSidebarBackend(t)
	f.settings[hotkeysSettingKey+"@"] = `{"newSession":`
	s := newSettingsScreen(context.Background(), client, nil, func() {})
	if err := s.loadHotkeys(); err != nil || !equalBindings(s.hotkeys.current(), defaultHotkeys()) {
		t.Fatalf("err %v, bindings %v", err, s.hotkeys.current())
	}
}

func equalBindings(a, b hotkeyBindings) bool {
	if len(a) != len(b) {
		return false
	}
	for id, c := range a {
		if b[id] != c {
			return false
		}
	}
	return true
}

func mustStringify(t *testing.T, b hotkeyBindings) string {
	t.Helper()
	raw, err := stringifyHotkeys(b)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestPassthroughRowsSpellTheImageChordPerPlatform(t *testing.T) {
	for goos, want := range map[string]string{"linux": "Ctrl+V", "windows": "Alt+V", "darwin": "⌘V or Ctrl+V"} {
		if got := passthroughRows(goos)[0].keys; got != want {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
}

// A row's chord ends where its column does, Reset and ⋯ take that place
// under the pointer, and the keyboard reaches them without it.
func TestHotkeyButtonsTakeTheChordsPlace(t *testing.T) {
	s, r := settingsFrames(t, sectionHotkeys)
	r.settle(t)
	chord := r.glyph(t, formatCombo(defaultHotkeys()[hotkeyNewSession], runtime.GOOS == "darwin"))
	cap, ok := r.smallestClickAt(chord)
	if !ok {
		t.Fatalf("no chord to click:\n%s", r.drawn())
	}
	r.hover(centre(cap))
	r.frame()
	// Looked up by shape: the unseen chord under it may be the smaller of the two.
	at := image.Pt(cap.Max.X-2, (cap.Min.Y+cap.Max.Y)/2)
	if !slices.ContainsFunc(r.nodes(), func(n input.SemanticNode) bool {
		b := n.Desc.Bounds
		return n.Desc.Gestures&input.ClickGesture != 0 && at.In(b) && b.Dx() == b.Dy() && b.Max.X == cap.Max.X
	}) {
		t.Errorf("under the pointer no square button ends at %d:\n%s", cap.Max.X, r.drawn())
	}

	r.hover(f32.Pt(0, 0))
	row := s.hotkeys.row(hotkeyNewSession)
	for range 80 {
		// The router moves focus on Tab only for the window driver's events.
		r.router.MoveFocus(key.FocusForward)
		r.frame()
		if r.router.Source().Focused(&row.more.Clickable) {
			return
		}
	}
	t.Error("Tab never reached the row's ⋯")
}
