package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/event"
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

// Escape closes the notifications over a session: the terminal under them kept
// the keyboard, took the Escape, and left them to swallow the next click.
func TestEscapeClosesThePanelOverATerminal(t *testing.T) {
	terminalTag := new(int)
	u := keysWindow()
	bell := &u.topbar.bell.popover
	rig := newFrameRig(image.Pt(1000, 800), func(gtx C, th *ui.Theme) {
		u.root.Layout(gtx, func(gtx C) D {
			if u.terminalTakesKeys(gtx) && !gtx.Focused(terminalTag) {
				gtx.Execute(key.FocusCmd{Tag: terminalTag})
			}
			for {
				if _, ok := gtx.Event(key.FocusFilter{Target: terminalTag}, key.Filter{Focus: terminalTag}); !ok {
					break
				}
			}
			event.Op(gtx.Ops, terminalTag)
			th.DropdownPanel(&u.root, bell, bellWidth, func(gtx C, th *ui.Theme) D { return D{Size: image.Pt(100, 40)} }).
				Layout(gtx, func(C) D { return D{Size: image.Pt(20, 20)} })
			return D{Size: gtx.Constraints.Max}
		})
	})
	rig.frame()
	bell.OpenAt(image.Pt(10, 10))
	rig.frame()
	rig.frame()
	rig.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	rig.frame()
	if bell.Opened() {
		t.Error("Escape did not reach the open panel")
	}
	rig.frame()
	if !rig.router.Source().Focused(terminalTag) {
		t.Error("the terminal did not take the keyboard back")
	}
}
