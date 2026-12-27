//go:build !windows && !darwin

package main

import (
	"os"
	"path/filepath"
	"testing"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/testexec"
)

// A menu or a dialog over the picture screen has its own keys: Esc, Left and
// Right neither leave the picture nor step to the next.
func TestAMenuOrADialogOverThePictureKeepsItsKeys(t *testing.T) {
	for _, kind := range []string{"menu", "dialog"} {
		t.Run(kind, func(t *testing.T) {
			u, r, _ := pictureRig(t, threeShapes(t), answered("`wide.png` `tall.png` `tiny.png`")...)
			open(t, u, r, "wide.png")
			var menu ui.MenuState
			var dialog ui.DialogState
			draw, overlays := r.draw, new(ui.OverlayCount)
			r.draw = func(gtx C, th *ui.Theme) {
				th.Overlays = overlays
				overlays.Frame()
				draw(gtx, th)
				switch {
				case menu.Opened():
					th.ContextMenu(&u.root, &menu, []ui.MenuEntry{{Label: "one"}}).Layout(gtx, func(C) D { return D{} })
				case kind == "dialog":
					th.Dialog(&dialog, true, "over", "").Layout(gtx)
				}
			}
			if kind == "menu" {
				menu.OpenAtPointer(&u.root)
			}
			r.frames(3)
			for _, name := range []key.Name{key.NameRightArrow, key.NameLeftArrow, key.NameEscape} {
				r.router.Queue(key.Event{Name: name, State: key.Press})
				r.frames(2)
				if !u.viewer.open || u.viewer.current().name() != "wide.png" {
					t.Fatalf("%s behind a %s reached the picture screen", name, kind)
				}
			}
		})
	}
}

// Only the picture that was copied may say so: one copied and left before the
// copy landed says nothing on the next.
func TestACopyThatLandsOnAnotherPictureShowsNothingThere(t *testing.T) {
	bin := t.TempDir()
	gate := filepath.Join(bin, "gate")
	// wl-copy and xclip alike: the copy lands once the gate file is there.
	script := "#!/bin/sh\n/bin/cat >/dev/null\nwhile [ ! -e " + gate + " ]; do /bin/sleep 0.01; done\n"
	for _, tool := range []string{"wl-copy", "xclip"} {
		if err := testexec.WriteFile(filepath.Join(bin, tool), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	u, r, _ := pictureRig(t, threeShapes(t), answered("`wide.png` `tall.png` `tiny.png`")...)
	open(t, u, r, "wide.png")
	t.Setenv("PATH", bin)
	u.copyPicture(u.viewer.current())
	u.viewer.step(1)
	r.settle(t)
	landed := make(chan struct{}, 1)
	invalidate := u.model.invalidate
	u.model.invalidate = func() { invalidate(); landed <- struct{}{} }
	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	<-landed
	r.frame()
	if !u.viewer.copiedAt.IsZero() {
		t.Errorf("%s says it was copied; wide.png was", u.viewer.current().name())
	}
	u.viewer.step(-1)
	if !u.viewer.copiedAt.IsZero() {
		t.Error("going back shows a check for a copy dropped")
	}
}
