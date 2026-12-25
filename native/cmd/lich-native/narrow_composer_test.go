package main

import (
	"image"
	"testing"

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
