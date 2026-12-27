package main

import (
	"encoding/json"
	"image"
	"net/http"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const lastInstruction = "Never merge: **that** is the person's call."

func readTemplate(name string) api.BotTemplate {
	return api.BotTemplate{
		Name: name, Role: "Writer", Look: "mage",
		Instructions: "Write for the person who uses the product.\n" + strings.Repeat("Check each note.\n", 3) + lastInstruction,
		Routines: []api.TemplateRoutine{
			{Name: "Write the notes", Prompt: "List what merged this week.", Clock: "09:00"},
			{Name: "Remind", Prompt: "Say what still waits.", Clock: "10:00"},
		},
	}
}

// botDialogRig is New bot over a window of size, opened from t.
func botDialogRig(t *testing.T, size image.Point, open func(u *window)) (*window, *frameRig) {
	t.Helper()
	stub := &rpcStub{answer: func(string, []json.RawMessage) (any, int) { return nil, http.StatusOK }}
	u := keysWindow()
	u.ctx, u.client = t.Context(), stub.client(t)
	u.model = newTestModel(u.client)
	u.model.projects[0].Sessions = nil
	open(u)
	r := newFrameRig(size, func(gtx C, th *ui.Theme) {
		u.theme = th
		u.layoutBotDialog(gtx, th)
	})
	r.play(30)
	return u, r
}

func fromTemplate(name string) func(*window) {
	return func(u *window) { u.newBotFrom(readTemplate(name)) }
}

// scrollDialog rolls the wheel over the middle of an 800x500 window.
func scrollDialog(r *frameRig, dy float32) {
	r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(400, 250), Scroll: f32.Pt(0, dy)})
	r.frame()
	r.frame()
}

func TestNewBotFromATemplateShowsItsInstructionsWholeAndPlain(t *testing.T) {
	_, r := botDialogRig(t, image.Pt(800, 1000), fromTemplate("Lyric"))
	for line := range strings.SplitSeq(readTemplate("Lyric").Instructions, "\n") {
		if !r.shows(line) {
			t.Errorf("the line %q is not shown as saved", line)
		}
	}
	if !r.shows(i18n.T("settings.botsPage.instructions")) {
		t.Error("the instructions have no heading")
	}
}

func TestARoutineUnfoldsItsPromptAndItsSwitchDoesNot(t *testing.T) {
	u, r := botDialogRig(t, image.Pt(800, 1000), fromTemplate("Lyric"))
	const prompt = "List what merged this week."
	if r.shows(prompt) {
		t.Fatal("a routine starts unfolded")
	}
	row := r.at(t, "Write the notes")
	name := r.glyph(t, "Write the notes")
	r.click(t, r.smallestClickIn(t, image.Rect(540, name.Y-12, 624, name.Y+24)))
	if u.newBot.switches[0].Value || r.shows(prompt) {
		t.Fatalf("the switch: on %v, unfolded %v", u.newBot.switches[0].Value, r.shows(prompt))
	}
	r.click(t, row)
	if !r.shows(prompt) || u.newBot.switches[0].Value {
		t.Fatalf("the row did not unfold, or it moved the switch:\n%s", r.drawn())
	}
	r.click(t, r.at(t, "Write the notes"))
	if r.shows(prompt) {
		t.Error("the row did not fold back")
	}
}

func TestARoutineUnfoldsFromTheKeyboard(t *testing.T) {
	u, r := botDialogRig(t, image.Pt(800, 1000), fromTemplate("Lyric"))
	for range 40 {
		r.tab()
		if r.router.Source().Focused(&u.newBot.folds[1].Clickable) {
			break
		}
	}
	r.router.Queue(key.Event{Name: key.NameReturn, State: key.Press}, key.Event{Name: key.NameReturn, State: key.Release})
	r.frame()
	r.frame()
	if !r.shows("Say what still waits.") {
		t.Errorf("Enter on the focused routine did not unfold it:\n%s", r.drawn())
	}
}

func TestAnotherTemplateStartsFoldedAtTheTop(t *testing.T) {
	u, r := botDialogRig(t, image.Pt(800, 500), fromTemplate("Lyric"))
	u.newBot.unfolded[0] = true
	scrollDialog(r, 2000)
	if u.newBot.body.Position.Offset == 0 {
		t.Fatal("the dialog did not scroll")
	}
	u.newBotFrom(readTemplate("Forge"))
	r.play(30)
	if u.newBot.body.Position.Offset != 0 || u.newBot.unfolded[0] {
		t.Errorf("offset %d, unfolded %v", u.newBot.body.Position.Offset, u.newBot.unfolded[0])
	}
}

func TestALowWindowKeepsNewBotsTitleAndButtonsInView(t *testing.T) {
	size := image.Pt(800, 500)
	_, r := botDialogRig(t, size, fromTemplate("Lyric"))
	title, cancel, create := i18n.T("bots.newBot.title"), i18n.T("common.action.cancel"), i18n.T("common.action.create")
	held := func() (at [3]image.Point) {
		for i, label := range []string{title, cancel, create} {
			at[i] = r.glyph(t, label)
			if !at[i].In(image.Rectangle{Max: size}) {
				t.Fatalf("%q stands at %v, out of the window", label, at[i])
			}
		}
		return at
	}
	top := held()
	scrollDialog(r, 2000)
	if bottom := held(); bottom != top {
		t.Errorf("title and buttons moved with the content: %v, then %v", top, bottom)
	}
	last := r.glyph(t, "Remind")
	if last.Y >= top[2].Y {
		t.Errorf("the last routine ends under Create: %v, %v", last, top[2])
	}
}

func TestTheAgentFieldHasItsSymbolBeforeTheName(t *testing.T) {
	_, r := botDialogRig(t, image.Pt(800, 1000), func(u *window) {
		u.newBot.show("p", []launchProvider{{id: "claude", name: "Claude Code"}}, "mage")
	})
	// The field's padding, the 14dp symbol and its gap, after the label above it.
	const lead = 10 + 14 + 8
	got := r.glyph(t, "Claude Code").X - r.glyph(t, i18n.T("bots.newBot.agent")).X
	if got != lead {
		t.Errorf("the agent's name starts %d past the field, want %d", got, lead)
	}
}
