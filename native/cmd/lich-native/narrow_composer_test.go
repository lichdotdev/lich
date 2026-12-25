package main

import (
	"context"
	"image"
	"path/filepath"
	"testing"

	"gioui.org/io/input"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// chipBox is the clickable around the chip named label on a chat width wide of
// kind's session in a turn, empty when it is not drawn, and Stop's.
func footChip(t *testing.T, kind string, width int, label string) (chip, stop image.Rectangle) {
	t.Helper()
	u, r, _ := chatFramesIn(t, api.ViewChat, image.Pt(width, 600), busySession())
	u.model.projects[0].Sessions[0].Kind = kind
	u.model.chat.kinds = []string{kind}
	u.model.chat.setOptions("s1", []backend.ChatOption{
		{ID: "model", Category: api.OptionModel, Current: "m", Choices: []backend.ChatChoice{{ID: "m", Label: "A model with a long name"}}},
		{ID: "mode", Category: api.OptionMode, Current: "x", Choices: []backend.ChatChoice{{ID: "x", Label: "Accept every edit"}}},
	})
	u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
	r.frames(3)
	// Stop is the last button of the box's foot, at its right.
	for _, n := range r.nodes() {
		b := n.Desc.Bounds
		if b.Dx() == b.Dy() && b.Dx() == int(ui.Space(7)) && b.Min.Y > 400 && b.Max.X > stop.Max.X {
			stop = b
		}
	}
	for _, n := range r.nodes() {
		if n.Desc.Label == label {
			chip, _ = r.smallestClickAt(n.Desc.Bounds.Min.Add(image.Pt(2, 2)))
			return chip, stop
		}
	}
	return chip, stop
}

func TestAComposerChipThatDoesNotFitWholeIsNotDrawn(t *testing.T) {
	for _, kind := range []string{claudeKind, codexKind, antigravityKind, opencodeKind, ompKind, "crush", cursorKind, kiroKind} {
		const label = "Accept every edit"
		whole, _ := footChip(t, kind, 900, label)
		if whole.Empty() {
			t.Fatalf("%s: no mode chip on a wide chat", kind)
		}
		dropped := false
		for width := 240; width <= 480; width += 8 {
			chip, stop := footChip(t, kind, width, label)
			if stop.Empty() {
				t.Fatalf("%s: no Stop %d wide", kind, width)
			}
			if chip.Empty() {
				dropped = true
				continue
			}
			if chip.Dx() != whole.Dx() || chip.Max.X > stop.Min.X {
				t.Errorf("%s, %d wide: the mode chip at %v, whole it is %d wide, and Stop at %v", kind, width, chip, whole.Dx(), stop)
			}
		}
		if !dropped {
			t.Errorf("%s: the chip fit every width, so the case never ran out of room", kind)
		}
	}
}

// composerChips is which of the composer's chips a Claude Code chat width wide
// draws.
func composerChips(t *testing.T, width int) (u *window, r *frameRig, model, attach, mode bool) {
	t.Helper()
	u, r, _ = chatFramesIn(t, api.ViewChat, image.Pt(width, 600), busySession())
	u.model.chat.setOptions("s1", []backend.ChatOption{
		{ID: "model", Category: api.OptionModel, Current: "m", Choices: []backend.ChatChoice{{ID: "m", Label: "Opus"}}},
		{ID: "mode", Category: api.OptionMode, Current: "x", Choices: []backend.ChatChoice{{ID: "x", Label: "Plan"}}},
	})
	r.settle(t)
	for _, n := range r.nodes() {
		b := n.Desc.Bounds
		model = model || n.Desc.Label == "Opus"
		mode = mode || n.Desc.Label == "Plan"
		// the "+" is the composer's one button this size, smaller than Send's
		attach = attach || n.Desc.Gestures&input.ClickGesture != 0 && b.Dx() == int(ui.Space(6)) && b.Dy() == b.Dx() && b.Min.Y > 400
	}
	return u, r, model, attach, mode
}

func TestTheComposerLeavesOutTheModelThenThePlusThenTheMode(t *testing.T) {
	modeAlone, plusAndMode := 0, 0
	var had [3]bool
	for width := 100; width <= 480; width += 2 {
		_, r, model, attach, mode := composerChips(t, width)
		if model && !attach || attach && !mode {
			t.Errorf("%d wide: model %v, plus %v, mode %v: want each to go before the next", width, model, attach, mode)
		}
		for i, drawn := range []bool{model, attach, mode} {
			if had[i] && !drawn {
				t.Errorf("%d wide: chip %d is gone, though a narrower chat drew it", width, i)
			}
			had[i] = drawn
		}
		// the context ring gives the mode its room too
		if !mode && r.shows("42%") && width > modeAlone && modeAlone > 0 {
			t.Errorf("%d wide: the context ring stands where the mode does not", width)
		}
		if mode && !attach && modeAlone == 0 {
			modeAlone = width
		}
		if attach && !model {
			plusAndMode = width
		}
	}
	if modeAlone == 0 || plusAndMode == 0 {
		t.Fatalf("never saw the mode alone (%d) or the plus without the model (%d)", modeAlone, plusAndMode)
	}
	// the narrowest mode alone fits under the ring's own width
	if _, r, _, _, _ := composerChips(t, modeAlone); r.shows("42%") {
		t.Errorf("%d wide: the ring kept its room, so the case never made it yield", modeAlone)
	}
}

// With no room for the "+", a file still comes in dropped or pasted.
func TestAFileAttachesWithThePlusLeftOut(t *testing.T) {
	width := 100
	for ; width <= 480; width += 2 {
		if _, _, _, attach, mode := composerChips(t, width); mode && !attach {
			break
		}
	}
	u, r, _, attach, _ := composerChips(t, width)
	if attach {
		t.Fatalf("the plus still stands %d wide", width)
	}
	f, client := newChatBackend(t)
	u.client = client
	f.answers = map[string]any{"/drop": map[string]string{"path": "/cfg/dropped/s1/pasted-image.png"}}
	u.chats.readImage = func(context.Context) (clipImage, error) { return clipImage{data: []byte("\x89PNG"), ext: ".png"}, nil }
	p := u.chats.pane("s1")
	file := writeFile(t, filepath.Join(t.TempDir(), "notes.md"), "# notes")
	u.drop.add("s1", image.Rectangle{Max: r.size})
	u.onDrag(enter(50, 300, uriListMIME), r.invalidate)
	u.onDrag(drop(50, 300, fileURI(file)), r.invalidate)
	waitCards(t, r, p, file)
	r.pasteChord()
	r.clipboardText(t, "")
	waitCards(t, r, p, file, "/cfg/dropped/s1/pasted-image.png")
}
