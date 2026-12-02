package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/native/ui"
)

func keysWindow() *window {
	return &window{
		sidebar:  newSidebar(nil),
		footer:   &footer{},
		dock:     &dock{tab: dockClosed},
		git:      &gitPanel{},
		topbar:   &topbar{},
		settings: &settingsScreen{},
		palette:  &commandPalette{},
		worktree: &worktreeDialog{},
	}
}

func TestAServerDialogKeepsTheTerminalOffTheKeyboard(t *testing.T) {
	cases := map[string]func(u *window){
		"add server":        func(u *window) { u.servers.add.open = true },
		"open folder":       func(u *window) { u.servers.open.open = true },
		"ssh question":      func(u *window) { u.servers.ask.open = true },
		"stop confirmation": func(u *window) { u.servers.settings.stop.open = true },
	}
	for name, open := range cases {
		t.Run(name, func(t *testing.T) {
			u := keysWindow()
			rig := newFrameRig(image.Pt(1000, 800), func(gtx C, th *ui.Theme) {
				if !u.terminalTakesKeys(gtx) {
					return
				}
				open(u)
				if u.terminalTakesKeys(gtx) {
					t.Fatal("the terminal takes the keyboard from an open server dialog")
				}
			})
			rig.frame()
		})
	}
}

func TestAddServerNameKeepsFocusFromTheTerminal(t *testing.T) {
	terminalTag := new(int)
	u := keysWindow()
	rig := newFrameRig(image.Pt(1000, 800), func(gtx C, th *ui.Theme) {
		u.layoutServerAdd(gtx, th)
		if u.terminalTakesKeys(gtx) {
			gtx.Execute(key.FocusCmd{Tag: terminalTag})
		}
	})
	rig.frame()
	a := &u.servers.add
	a.open, a.focus = true, true
	for range 3 {
		rig.frame()
		rig.now = rig.now.Add(50 * time.Millisecond)
	}
	if !rig.router.Source().Focused(&a.host) {
		t.Fatal("the Host field lost focus to the terminal")
	}
}
