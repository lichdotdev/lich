package main

import (
	"fmt"
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/extension"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/ui"
)

// windowFrames draws the stage and the toast stack as the window does, over
// what rig set up in u's model.
func windowFrames(t *testing.T, u *window, r *frameRig) {
	t.Helper()
	u.dock, u.extPanel, u.topbar = &dock{}, &extensionPanel{}, &topbar{}
	u.git = newGitPanel(t.Context(), u.client, &u.root, r.invalidate, func(ui.Toast) {}, fonts.SystemMono, 13)
	u.terms.client = u.client
	u.extension, u.usageView, u.pulls, u.settings = &extensionScreen{}, &usageScreen{}, &pullsScreen{}, &settingsScreen{}
	u.palette, u.worktree = &commandPalette{}, &worktreeDialog{}
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.sidebar.morph.advance(gtx)
		u.root.Layout(gtx, func(gtx C) D {
			if _, _, err := u.body(gtx, u.stageView(gtx.Now)); err != nil {
				t.Fatal(err)
			}
			u.sidebar.peekLayout(gtx, th, u.model, "s1", image.Pt(gtx.Dp(appRailWidth+gutter), gtx.Dp(topbarHeight)))
			u.layoutToasts(gtx)
			return D{Size: gtx.Constraints.Max}
		})
		u.sidebar.morph.capture(gtx.Ops)
	}
}

// wideWindow is wide enough for the conversation to stop growing and centre.
var wideWindow = image.Pt(1920, 900)

// dockFrames is windowFrames over a chat with a dock beside it.
func dockFrames(t *testing.T, size image.Point, items ...backend.ChatItem) (*window, *frameRig) {
	t.Helper()
	u, r, _ := chatFrames(t, api.ViewChat)
	u.model.chat.history("s1", append([]backend.ChatItem{{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}}, items...))
	u.model.active = "s1"
	r.size = size
	windowFrames(t, u, r)
	u.extension = newExtensionScreen(&extensionStore{}, &u.root, func(string, extension.Message) {})
	artifacts := newArtifactsTab(new(artifactStore))
	artifacts.peers = func(string) []backend.Session { return nil }
	u.dock = newDock(newCodeTab(u.client, r.invalidate, new(commentStore), func(ui.Toast) {}, nil), artifacts, u.extension)
	return u, r
}

// A dock over the chat, in full screen or on a narrow stage, moves no toast.
func TestADockOverTheChatLeavesTheToastsAtTheFoot(t *testing.T) {
	for _, tc := range []struct {
		name string
		size image.Point
		full bool
	}{{"full screen", rigWindow, true}, {"narrow stage", image.Pt(700, 700), false}} {
		t.Run(tc.name, func(t *testing.T) {
			u, r := dockFrames(t, tc.size)
			u.dock.showExtension(extensionKey{"zz", "d"})
			u.dock.fullscreen = tc.full
			u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
			r.frames(6)
			toast := u.toaster.Covers()[0].Box
			if foot := r.size.Y - int(gutter) - int(ui.ElevationMid.Reach()); toast.Max.Y != foot {
				t.Errorf("the toast %v ends at %d, want the foot, %d", toast, toast.Max.Y, foot)
			}
		})
	}
}

// composerList is a composer with a list or a picker to open.
type composerList struct {
	name   string
	frames func(t *testing.T) (*window, *frameRig, *chatPane)
	open   func(t *testing.T, r *frameRig, p *chatPane)
}

func composerLists() []composerList {
	chat := func(t *testing.T) (*window, *frameRig, *chatPane) {
		u, r, f, p := mentionFrames(t)
		f.mu.Lock()
		f.answers[api.ProjectReferences.Name] = []api.Ref{{Number: 812, State: api.RefOpen, Title: "Hover shows nothing"}}
		f.mu.Unlock()
		u.model.chat.setOptions("s1", chatOptions())
		u.model.active = "s1"
		return u, r, p
	}
	typed := func(text, row string) func(*testing.T, *frameRig, *chatPane) {
		return func(t *testing.T, r *frameRig, p *chatPane) {
			typeIn(r, p, "")
			typeIn(r, p, text)
			// the "#" list reads the repository off the frame
			r.waitFor(t, row)
		}
	}
	return []composerList{
		{"slash", chat, typed("/", "/review")},
		{"paths", chat, typed("@", "app.go")},
		{"refs", chat, typed("#", "Hover shows nothing")},
		{"model picker", chat,
			func(_ *testing.T, r *frameRig, p *chatPane) { p.picker.panel.OpenFromKeys(); r.frames(2) }},
		{"mode menu", chat, func(t *testing.T, r *frameRig, _ *chatPane) {
			r.clickLabel(t, modeLabel("claude", chatOptions()[2].Choices[0]))
			r.frames(2)
		}},
		{"channel members", func(t *testing.T) (*window, *frameRig, *chatPane) {
			u, r, _ := channelFrames(t)
			return u, r, u.channels.pane("c1")
		}, func(t *testing.T, r *frameRig, p *chatPane) {
			r.router.Source().Execute(key.FocusCmd{Tag: &p.editor})
			typed("@", "Atlas")(t, r, p)
		}},
	}
}

// No list or picker of a composer hides the toast or takes its clicks.
func TestAComposersListLeavesTheToastUp(t *testing.T) {
	for _, tc := range composerLists() {
		t.Run(tc.name, func(t *testing.T) {
			u, r, p := tc.frames(t)
			windowFrames(t, u, r)
			undone := 0
			u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever, Action: &ui.ToastButton{Label: "Undo", OnClick: func() { undone++ }}})
			r.frames(3)
			undo := labelBox(t, r, "Undo").Min.Add(image.Pt(8, 8))
			tc.open(t, r, p)
			if len(u.toaster.Covers()) != 1 {
				t.Fatalf("toaster covers %v with the list open, want the one toast", u.toaster.Covers())
			}
			r.click(t, layout.FPt(undo))
			if undone != 1 {
				t.Errorf("the toast took %d clicks with the list open, want 1", undone)
			}
		})
	}
}

// A composer's tools panel leaves the toast up and clickable.
func TestAComposersPanelLeavesTheToastUp(t *testing.T) {
	for _, kind := range []string{chatSubagentsPanel} {
		t.Run(kind, func(t *testing.T) {
			u, r, p := composerLists()[0].frames(t)
			windowFrames(t, u, r)
			undone := 0
			u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever, Action: &ui.ToastButton{Label: "Undo", OnClick: func() { undone++ }}})
			p.openPanel(kind)
			r.frames(3)
			if !p.tools.opened() || len(u.toaster.Covers()) != 1 {
				t.Fatalf("panel open = %v, toast drawn at %v", p.tools.opened(), u.toaster.Covers())
			}
			r.click(t, layout.FPt(labelBox(t, r, "Undo").Min.Add(image.Pt(8, 8))))
			if undone != 1 {
				t.Errorf("the toast over the panel took %d clicks, want 1", undone)
			}
		})
	}
}

// A turn that starts over an open picker or menu shuts it: the busy chip draws
// neither, and nothing reopens as the turn ends.
func TestATurnShutsTheComposersPickers(t *testing.T) {
	for _, tc := range composerLists() {
		if tc.name != "model picker" && tc.name != "mode menu" {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			u, r, p := tc.frames(t)
			windowFrames(t, u, r)
			tc.open(t, r, p)
			u.model.chat.turn(api.ChatTurn{SessionID: "s1", Running: true})
			r.frames(5)
			u.model.chat.turn(api.ChatTurn{SessionID: "s1"})
			r.frames(4)
			if p.picker.panel.Opened() || p.optionMenu(chipMode).Opened() {
				t.Error("it reopened as the turn ended")
			}
		})
	}
}

// What opens over the stage stands over a composer's list, a toast up:
// a card's menu, and the sidebar's and the dock's peeks.
func TestMenusAndPeeksStandOverAComposersList(t *testing.T) {
	chat := func(t *testing.T) (*window, *frameRig, *chatPane) {
		u, r := dockFrames(t, rigWindow)
		u.model.chat.setCommands("s1", []backend.ChatCommand{{Text: "/review", Description: "d"}})
		u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
		r.frames(3)
		return u, r, u.chats.pane("s1")
	}
	// clickOver clicks on the list's row at x, and fails if the list took it.
	clickOver := func(t *testing.T, r *frameRig, p *chatPane, x int) {
		t.Helper()
		row := labelBox(t, r, "/review").Min
		r.queueClick(layout.FPt(image.Pt(max(x, row.X), row.Y+5)))
		r.frame()
		r.frame()
		if got := p.editor.Text(); got != "/" {
			t.Errorf("the click picked %q from the list under it", got)
		}
	}
	t.Run("sidebar peek", func(t *testing.T) {
		u, r, p := chat(t)
		u.sidebar.open = false
		r.frames(3)
		typeIn(r, p, "/")
		for range 6 {
			u.sidebar.peek.held, u.sidebar.peek.shown = true, true
			r.frames(1)
		}
		box, row := u.sidebar.peek.box, labelBox(t, r, "/review").Min
		if row.X+5 >= box.Max.X {
			t.Fatalf("the peek %v clears the list at %v", box, row)
		}
		clickOver(t, r, p, row.X+5)
	})
	t.Run("dock peek", func(t *testing.T) {
		u, r, p := chat(t)
		u.dock.showExtension(extensionKey{"zz", "d"})
		u.dock.collapsed = true
		typeIn(r, p, "/")
		for range 6 {
			u.dock.peek.held, u.dock.peek.shown = true, true
			r.frames(1)
		}
		clickOver(t, r, p, u.dock.peek.box.Min.X+30)
	})
	t.Run("card menu", func(t *testing.T) {
		u, r, _ := channelFrames(t)
		// enough members for the list to climb as high as a card's menu
		var members []api.ChannelMember
		for i := range 20 {
			members = append(members, api.ChannelMember{SessionID: "s1", Label: fmt.Sprintf("Bot%02d", i)})
		}
		// and enough channels for the last row to stand that low
		channels := []api.Channel{{ID: "c1", ProjectID: "p", Name: "launch", Members: members}}
		for i := range 4 {
			channels = append(channels, api.Channel{ID: fmt.Sprintf("x%d", i), ProjectID: "p", Name: fmt.Sprintf("other%d", i)})
		}
		u.model.channels.set("", channels)
		windowFrames(t, u, r)
		r.size = image.Pt(1200, 560)
		u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
		r.frames(3)
		p := u.channels.pane("c1")
		r.router.Source().Execute(key.FocusCmd{Tag: &p.editor})
		typeIn(r, p, "@")
		r.frames(2)
		row := labelBox(t, r, "Bot02").Min
		// the last row of the Bots list, which a channel on the stage brings up
		var card image.Point
		for _, n := range r.nodes() {
			if b := n.Desc.Bounds; b.Max.X < u.islandAt.X && b.Min.Y > int(topbarHeight)*2 && b.Dy() == int(botRow) && b.Dx() > 150 {
				card = b.Min
			}
		}
		r.rightClick(layout.FPt(image.Pt(u.islandAt.X-20, card.Y+5)))
		r.frames(2)
		menus := u.root.Popups()
		if len(menus) == 0 {
			t.Fatalf("no menu:\n%s", r.drawn())
		}
		box := menus[0].Box
		at := image.Pt(box.Max.X-20, max(row.Y+8, box.Min.Y+20))
		if at.X <= u.islandAt.X || !at.In(box) {
			t.Fatalf("the menu %v clears the list, from %v", box, row)
		}
		r.queueClick(layout.FPt(at))
		r.frame()
		r.frame()
		if got := p.editor.Text(); got != "@" {
			t.Errorf("the click on the menu picked %q from the list under it", got)
		}
	})
}

// The stack belongs to the window: every screen ends it in the same corner,
// over the footer where there is one, and a composer's list opens under it.
func TestToastsStandInTheWindowsCornerOnEveryScreen(t *testing.T) {
	side, reach := int(ui.Space(4)), int(ui.ElevationMid.Reach())
	corner := image.Pt(wideWindow.X-side, wideWindow.Y-int(gutter)-reach)
	overFooter := image.Pt(wideWindow.X-int(balloonInset)-side,
		wideWindow.Y-int(gutter)-int(balloonInset)-int(footItemHeight)-reach)
	// slash opens the "/" list of the chat of session id
	slash := func(t *testing.T, u *window, r *frameRig, id string) {
		t.Helper()
		u.model.chat.setCommands(id, []backend.ChatCommand{{Text: "/review", Description: "d"}})
		typeIn(r, u.chats.pane(id), "/")
		r.waitFor(t, "/review")
	}
	type screen struct {
		u    *window
		r    *frameRig
		open func(t *testing.T)
	}
	chat := func(t *testing.T, u *window, r *frameRig) screen {
		u.model.active = "s1"
		r.size = wideWindow
		windowFrames(t, u, r)
		return screen{u, r, func(t *testing.T) { slash(t, u, r, "s1") }}
	}
	turn := backend.ChatItem{ID: "u1", Kind: api.ItemUser, Turn: 1, Text: "go"}
	split := func(t *testing.T, chatID string) screen {
		u, r, m := besideFrames(t, wideWindow, func(m *model) {
			for i, s := range m.projects[0].Sessions {
				m.projects[0].Sessions[i].Kind = "claude"
				if s.ID == chatID {
					m.projects[0].Sessions[i].View = api.ViewChat
				}
			}
			m.splitBeside(t.Context(), "orch", "notes", edgeRight, false)
		})
		m.chat.history(chatID, []backend.ChatItem{turn})
		panes := r.draw
		r.draw = func(gtx C, th *ui.Theme) {
			panes(gtx, th)
			lt, _ := m.shownLayoutTab()
			u.drawBalloons(gtx, stageView{hasLayout: true, layout: lt, panes: m.viewsOf(lt.sessions(), gtx.Now)}, 0)
			u.layoutToasts(gtx)
		}
		return screen{u, r, func(t *testing.T) {
			m.focusPane(t.Context(), chatID)
			r.frames(2)
			slash(t, u, r, chatID)
		}}
	}
	for _, tc := range []struct {
		name   string
		frames func(t *testing.T) screen
		at     image.Point
	}{
		{"chat", func(t *testing.T) screen {
			u, r, _ := chatFrames(t, api.ViewChat)
			u.model.chat.history("s1", []backend.ChatItem{turn})
			return chat(t, u, r)
		}, corner},
		{"empty chat", func(t *testing.T) screen {
			u, r, _ := chatFrames(t, api.ViewChat)
			u.model.chat.history("s1", nil)
			return chat(t, u, r)
		}, corner},
		{"bot", func(t *testing.T) screen {
			u, r := botChatFrames(t, turn)
			return chat(t, u, r)
		}, corner},
		{"channel", func(t *testing.T) screen {
			u, r, _ := channelFrames(t)
			r.size = wideWindow
			windowFrames(t, u, r)
			return screen{u, r, func(t *testing.T) {
				p := u.channels.pane("c1")
				r.router.Source().Execute(key.FocusCmd{Tag: &p.editor})
				typeIn(r, p, "@")
				r.waitFor(t, "Atlas")
			}}
		}, corner},
		{"split, chat at the right", func(t *testing.T) screen { return split(t, "notes") }, overFooter},
		{"split, chat at the left", func(t *testing.T) screen { return split(t, "orch") }, overFooter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.frames(t)
			s.u.toaster.Show(ui.Toast{Title: "Saved", Duration: ui.ToastForever})
			check := func(when string) {
				t.Helper()
				s.r.frames(3)
				covers := s.u.toaster.Covers()
				if len(covers) != 1 || covers[0].Box.Max != tc.at {
					t.Fatalf("%s the toast is drawn at %v, want it to end at %v", when, covers, tc.at)
				}
			}
			check("at rest")
			s.open(t)
			check("with a list open")
		})
	}
}
