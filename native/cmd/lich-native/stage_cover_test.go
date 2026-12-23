package main

import (
	"testing"

	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/ui"
)

func coveredWindow(t *testing.T) *window {
	t.Helper()
	u, _ := newSessionsWindow(t)
	u.editors = stageEditors{family: fonts.SystemMono, size: 13}
	u.editors.client, u.editors.invalidate = u.client, func() {}
	u.git = newGitPanel(u.ctx, u.client, &u.root, func() {}, func(ui.Toast) {}, "monospace", 12)
	u.extension = new(extensionScreen)
	u.dock = newDock(&codeTab{}, &artifactsTab{}, u.extension)
	return u
}

func TestAnAgentsPointerLeavesTheOpenScreen(t *testing.T) {
	for name, open := range map[string]func(*window) *bool{
		"changes":       func(u *window) *bool { return &u.git.open },
		"pull requests": func(u *window) *bool { return &u.pulls.open },
		"usage":         func(u *window) *bool { return &u.usageView.open },
		"extension":     func(u *window) *bool { return &u.extension.open },
		"settings":      func(u *window) *bool { return &u.settings.open },
	} {
		t.Run(name, func(t *testing.T) {
			u := coveredWindow(t)
			screen := open(u)
			*screen = true
			u.agentPointed(codeTarget{session: "a1", rel: "a.go", line: 1})
			if !*screen {
				t.Error("show_code closed the screen the person was on")
			}
			if u.model.editorShown() != "" {
				t.Error("show_code opened the editor behind the screen")
			}
		})
	}
}

func TestTheSearchHotkeyUncoversTheDock(t *testing.T) {
	u := coveredWindow(t)
	u.git.open = true
	u.hotkeySearch(C{})
	if u.git.open {
		t.Error("Changes still covers the dock, whose search is open")
	}
}
