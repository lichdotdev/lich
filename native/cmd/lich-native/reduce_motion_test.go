package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/op"

	"github.com/lichdotdev/lich/native/ui"
)

func reduceMotion(t *testing.T) {
	t.Helper()
	ui.ReduceMotion = true
	t.Cleanup(func() { ui.ReduceMotion = false })
}

// The window draws without motion when the setting says On, or says System and
// the OS asks for it, and the next frame after a change does.
func TestTheSettingAndTheSystemDecideTheMotion(t *testing.T) {
	t.Cleanup(func() { ui.ReduceMotion = false })
	for _, c := range []struct {
		stored         string
		system, reduce bool
	}{
		{"", false, false}, {"", true, true}, {"system", true, true}, {"from-a-newer-lich", false, false},
		{"on", false, true}, {"on", true, true}, {"off", true, false}, {"off", false, false},
	} {
		u := &window{appearance: &appearance{invalidate: func() {}}, reduceMotion: reduceMotionOf(c.stored)}
		u.appearance.setSystemReduce(c.system)
		u.takeMotion()
		if ui.ReduceMotion != c.reduce {
			t.Errorf("stored %q, system %v: reduced %v, want %v", c.stored, c.system, ui.ReduceMotion, c.reduce)
		}
	}
}

// The row says the system does not report the setting only on System.
func TestReduceMotionRowSaysWhenTheSystemDoesNotReport(t *testing.T) {
	note := func(choice string, reported bool) string {
		s := &settingsScreen{theme: &themePicker{look: &appearance{systemMotionKnown: reported}}}
		s.look.prefs.reduceMotion = choice
		return s.motionNote()
	}
	if got := note(reduceMotionSystem, false); got == "" {
		t.Error("System, not reported: want the note")
	}
	for _, got := range []string{note(reduceMotionSystem, true), note(reduceMotionOn, false), note(reduceMotionOff, false)} {
		if got != "" {
			t.Errorf("note %q, want none", got)
		}
	}
}

// Every motion of the window's own rests in the frame it begins.
func TestReducedMotionRestsInTheFirstFrame(t *testing.T) {
	reduceMotion(t)
	t0 := time.Unix(100, 0)

	var panes paneMotion
	drawPanes(&panes, t0, false, map[string]image.Rectangle{"a": whole})
	two := map[string]image.Rectangle{"a": left, "b": right}
	if frames, ghosts := drawPanes(&panes, t0, false, two); frames["a"] != left || frames["b"] != right || ghosts != nil || panes.from != nil {
		t.Errorf("panes %v ghosts %v, want both in place", frames, ghosts)
	}

	var slide dockSlide
	if got := slideAt(&slide, t0, true); got != 1 || !slide.landed || slide.moving() {
		t.Errorf("slide in: %v landed %v, want landed at 1", got, slide.landed)
	}
	if got := slideAt(&slide, t0, false); got != 0 || !slide.landed || slide.moving() {
		t.Errorf("slide out: %v landed %v, want landed at 0", got, slide.landed)
	}

	var cards closingCards
	cards.shown(views("a", "b"), t0)
	if shown, closing := cards.shown(views("a"), t0); viewIDs(shown) != "a" || len(closing) != 0 {
		t.Errorf("closed card still drawn: %s", viewIDs(shown))
	}

	sessions := motionTree()
	var tree treeMotion
	tree.update(t0, motionRows(sessions, "mother"))
	if tree.update(t0, motionRows(sessions)) || tree.update(t0, motionRows(sessions, "mother")) {
		t.Errorf("tree runs %+v, want none", tree.runs)
	}

	var line dragLine
	line.update(t0, "a")
	if letGo, dashes := line.slot(t0); letGo != 1 || dashes != 1 || line.moving(t0) {
		t.Errorf("lifted card: letGo %v dashes %v moving %v", letGo, dashes, line.moving(t0))
	}
	line.update(t0, "")
	if line.moving(t0) || line.showsSlot(t0) {
		t.Error("dropped card still settling")
	}

	gtx := C{Ops: new(op.Ops), Now: t0}
	var panel panelMotion
	panel.track(t0, true, "a")
	panel.track(t0, true, "b")
	panel.fade(gtx)()
	if got := panel.pose(gtx); got != 1 {
		t.Errorf("panel pose %v, want 1", got)
	}
	if got := chatPhase(gtx, t0, 0, chatViewFade, paneEaseOut); got != 1 {
		t.Errorf("chat phase %v, want 1", got)
	}
	if (&chatFold{turned: t0}).shut(t0) != true || (&chatStart{left: t0}).shows(t0, false) {
		t.Error("a fold or the start screen still on its way")
	}

	var book tome
	book.play(journeyBetween("claude", tomeNotInstalled, tomeReady), welcomeJourneyStep, t0)
	if _, _, playing := book.frame(t0); playing {
		t.Error("a welcome journey plays")
	}

	var cursor agentCursor
	play(&cursor, t0, clickMark(t0, 150, 140))
	play(&cursor, t0, clickMark(t0, 10, 20))
	if cursor.landed(t0) < 0 || cursor.position(t0) != cursor.to {
		t.Errorf("cursor at %v, want on %v", cursor.position(t0), cursor.to)
	}
}

// A live turn asks for no frame but its clock's: the flame holds, the verb is
// plain and the compaction's glyph and bar stand still.
func TestReducedMotionLiveTurnOnlyTicksItsClock(t *testing.T) {
	live := chatRow{took: 3 * time.Second}
	for name, draw := range map[string]func(C, *ui.Theme){
		"live":       func(gtx C, th *ui.Theme) { chatLive(gtx, th, "", "s1", live) },
		"compacting": func(gtx C, th *ui.Theme) { chatCompacting(gtx, th, live) },
	} {
		wait := func() time.Duration {
			r := newFrameRig(image.Pt(600, 100), draw)
			r.now = time.Unix(100, 0)
			r.frame()
			at, _ := r.router.WakeupTime()
			return at.Sub(r.now)
		}
		if got := wait(); got >= time.Second/2 {
			t.Errorf("%s, motion on: next frame in %v, want an animation's", name, got)
		}
		ui.ReduceMotion = true
		if got := wait(); got != time.Second {
			t.Errorf("%s, reduced: next frame in %v, want the clock's", name, got)
		}
		ui.ReduceMotion = false
	}
}
