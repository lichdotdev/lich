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
		"extension panel": func(u *window) *bool {
			u.extPanel = &extensionPanel{}
			return &u.extPanel.covers
		},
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

func TestAnAgentsPointerLeavesServicesAndChannels(t *testing.T) {
	for name, open := range map[string]func(*model){
		"services": func(m *model) { m.openServices("p1") },
		"channel":  func(m *model) { m.openChannel("c1") },
	} {
		t.Run(name, func(t *testing.T) {
			u := coveredWindow(t)
			open(u.model)
			u.agentPointed(codeTarget{session: "a1", rel: "a.go", line: 1})
			if !u.model.projectScreenShown() || u.model.editorShown() != "" {
				t.Error("show_code took the person off the screen they were on")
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

func TestACommitMessageOutlivesASearch(t *testing.T) {
	u, r := gitFrames(t)
	u.terms = &terminals{client: u.client, byID: map[string]*termView{}}
	u.dock = newDock(&codeTab{}, &artifactsTab{}, u.extension)
	v := stageView{in: busySession()}
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			u.footer.frame(gtx, v.in)
			u.actGit(gtx, v)
			if u.gitShown(v) {
				u.layoutGit(gtx, v)
			}
			return D{Size: gtx.Constraints.Max}
		})
	}
	const settle = 5
	frames := func() {
		for range settle {
			r.frame()
		}
	}
	u.git.open = true
	frames()
	if !u.gitShown(v) {
		t.Fatal("rig: Changes never stood")
	}
	u.git.form.message.SetText("fix: half a mess")
	frames()

	u.hotkeySearch(C{})
	frames()
	if u.gitShown(v) {
		t.Fatal("Changes still covers the dock")
	}
	u.git.open = true
	frames()
	if got := u.git.form.message.Text(); got != "fix: half a mess" {
		t.Errorf("the message came back as %q", got)
	}
}
