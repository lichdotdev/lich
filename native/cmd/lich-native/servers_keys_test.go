package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"

	"github.com/lichdotdev/lich/native/backend"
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
		theme:    &ui.Theme{},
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

// Escape closes a panel or a menu over a session, as the notifications and the
// guides: the terminal under them kept the keyboard, took the Escape, and left
// them to swallow the next click.
func TestEscapeClosesThePopupOverATerminal(t *testing.T) {
	for name, build := range map[string]func(u *window) (layout func(gtx C, th *ui.Theme) D, open func(), opened func() bool){
		"panel": func(u *window) (func(gtx C, th *ui.Theme) D, func(), func() bool) {
			bell := &u.topbar.bell.popover
			return func(gtx C, th *ui.Theme) D {
				return th.DropdownPanel(&u.root, bell, bellWidth, func(gtx C, th *ui.Theme) D { return D{Size: image.Pt(100, 40)} }).
					Layout(gtx, func(C) D { return D{Size: image.Pt(20, 20)} })
			}, func() { bell.OpenAt(image.Pt(10, 10)) }, bell.Opened
		},
		"menu": func(u *window) (func(gtx C, th *ui.Theme) D, func(), func() bool) {
			guides := &u.topbar.menu
			return func(gtx C, th *ui.Theme) D {
				return th.DropdownMenu(&u.root, guides, []ui.MenuEntry{{Label: "A"}}).
					Layout(gtx, func(C) D { return D{Size: image.Pt(20, 20)} })
			}, func() { guides.OpenAt(image.Pt(10, 10)) }, guides.Opened
		},
	} {
		t.Run(name, func(t *testing.T) {
			terminalTag := new(int)
			u := keysWindow()
			popup, open, opened := build(u)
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
					popup(gtx, th)
					return D{Size: gtx.Constraints.Max}
				})
			})
			rig.frame()
			open()
			rig.frame()
			rig.frame()
			rig.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
			rig.frame()
			if opened() {
				t.Error("Escape did not reach the open popup")
			}
			rig.frame()
			if !rig.router.Source().Focused(terminalTag) {
				t.Error("the terminal did not take the keyboard back")
			}
		})
	}
}

// Escape with a menu open in New bot or New channel closes the menu and keeps
// what was typed in the dialog.
func TestEscapeInADialogsMenuKeepsTheDialog(t *testing.T) {
	for name, tc := range map[string]struct {
		show   func(u *window)
		layout func(u *window, gtx C, th *ui.Theme)
		menu   func(u *window) *ui.MenuState
		open   func(u *window) bool
	}{
		"new bot": {func(u *window) { u.newBot.open, u.newBot.tiles = true, map[string]*ui.Clickable{} }, (*window).layoutBotDialog,
			func(u *window) *ui.MenuState { return &u.newBot.kindMenu }, func(u *window) bool { return u.newBot.open }},
		"new channel": {func(u *window) {
			u.channels.newChannel.show("p", []backend.Session{{ID: "a", Label: "Atlas"}, {ID: "b", Label: "Forge"}})
			for _, picked := range u.channels.newChannel.member {
				picked.Value = true
			}
		}, (*window).layoutChannelDialog,
			func(u *window) *ui.MenuState { return &u.channels.newChannel.firstMenu }, func(u *window) bool { return u.channels.newChannel.open }},
	} {
		t.Run(name, func(t *testing.T) {
			u := keysWindow()
			u.ctx, u.model = t.Context(), newModel(nil, func() {})
			tc.show(u)
			rig := newFrameRig(image.Pt(1000, 800), func(gtx C, th *ui.Theme) {
				u.root.Layout(gtx, func(gtx C) D { tc.layout(u, gtx, th); return D{Size: gtx.Constraints.Max} })
			})
			step := func() { rig.frame(); rig.now = rig.now.Add(time.Second) }
			step()
			step()
			tc.menu(u).OpenAt(image.Point{})
			step()
			step()
			rig.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
			step()
			if tc.menu(u).Opened() || !tc.open(u) {
				t.Fatalf("menu open %v, dialog open %v; want only the dialog", tc.menu(u).Opened(), tc.open(u))
			}
		})
	}
}
