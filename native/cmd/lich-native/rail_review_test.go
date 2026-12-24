package main

import (
	"context"
	"image"
	"strings"
	"testing"

	"gioui.org/io/event"
	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// Extensions is the rail's screen, never the page Settings reopens on.
func TestSettingsReopensOnItsOwnPageAfterExtensions(t *testing.T) {
	reopen := map[string]func(u *window){
		"the rail's Settings": func(u *window) { u.applyTopbar(topbarAction{settings: true}) },
		"Project settings…":   func(u *window) { u.applyTopbar(topbarAction{projectSettings: "p"}) },
		"the hotkey":          func(u *window) { u.hotkeyOpenSettings(C{}) },
	}
	leave := map[string]func(u *window){
		"Agents":          func(u *window) { u.applyTopbar(topbarAction{agents: true}) },
		"Extensions open": func(*window) {},
	}
	for leaving, away := range leave {
		for name, open := range reopen {
			u, r, _ := welcomeRig(t, installedClaude)
			u.pulls, u.usageView, u.extension = new(pullsScreen), new(usageScreen), new(extensionScreen)
			u.model.projects = []backend.Project{{ID: "p", Name: "lich"}}
			u.model.activeProject = "p"
			r.frames(2)
			u.settings.openSection(sectionAppearance)
			u.applyTopbar(topbarAction{extensions: true})
			away(u)
			open(u)
			if !u.settings.open || u.settings.section != sectionAppearance {
				t.Errorf("%s, then %s: open %v on %q, want Appearance", leaving, name, u.settings.open, u.settings.section)
			}
		}
	}
}

// Esc leaves Usage and Services only while no field holds the keyboard.
func TestEscStaysOnUsageAndServicesWhileAFieldIsTyping(t *testing.T) {
	screens := map[string]struct {
		show, gone func(u *window)
		draw       func(u *window, gtx C)
		open       func(u *window) bool
	}{
		"usage": {
			show: func(u *window) { u.usageView.show() },
			draw: func(u *window, gtx C) { u.usageStage(gtx) },
			open: func(u *window) bool { return u.usageView.open },
		},
		"services": {
			show: func(u *window) { u.model.openServices("p") },
			draw: func(u *window, gtx C) { _ = u.servicesIsland(gtx, stageView{}) },
			open: func(u *window) bool { return u.model.servicesShown() },
		},
	}
	for name, s := range screens {
		for _, typing := range []bool{true, false} {
			u := &window{sidebar: newSidebar(&ui.Root{}), footer: &footer{}, dock: &dock{}, git: &gitPanel{open: true}, topbar: &topbar{},
				extPanel: &extensionPanel{}, palette: &commandPalette{}, worktree: &worktreeDialog{}, newBot: botDialog{},
				servers: serversUI{}, settings: &settingsScreen{}, ctx: t.Context(), services: newServicesScreen()}
			u.model = newTestModel(nil)
			u.model.projects = []backend.Project{{ID: "p", Name: "lich"}}
			u.model.activeProject = "p"
			u.usageView = newUsageScreen(&u.root, t.Context(), func(context.Context, api.UsageReportOptions) (api.UsageReport, error) {
				return api.UsageReport{}, nil
			}, func() {})
			s.show(u)
			r := newFrameRig(image.Pt(1000, 600), func(gtx C, th *ui.Theme) {
				u.theme = th
				s.draw(u, gtx)
				th.Input(&u.git.form.message, "").Layout(gtx)
			})
			r.frame()
			if typing {
				r.focus(&u.git.form.message)
			}
			r.press(key.NameEscape)
			if got := s.open(u); got != typing {
				t.Errorf("%s, typing %v: open %v after Esc", name, typing, got)
			}
		}
	}
}

// Services' button goes dark once Usage covers the screen.
func TestOnlyUsageIsLitOverServices(t *testing.T) {
	u := &window{pulls: new(pullsScreen), usageView: new(usageScreen), extension: new(extensionScreen), settings: &settingsScreen{}}
	v := stageView{hasConsole: true}
	if !u.servicesOnScreen(v) {
		t.Fatal("Services is not on screen")
	}
	u.usageView.open = true
	if u.servicesOnScreen(v) {
		t.Error("Services still counts as on screen under Usage")
	}
}

// Changes is drawn over Services, so its button goes dark there too: lit, it
// would promise a click that closes it, and the click brings it up.
func TestServicesGoesDarkUnderChanges(t *testing.T) {
	u := &window{pulls: new(pullsScreen), usageView: new(usageScreen), extension: new(extensionScreen), settings: &settingsScreen{}, git: &gitPanel{open: true}}
	if u.servicesOnScreen(stageView{hasConsole: true}) {
		t.Error("Services still counts as on screen under Changes")
	}
}

// focus hands the keyboard to tag, laid out in the frames around it.
func (r *frameRig) focus(tag event.Tag) {
	draw := r.draw
	r.draw = func(gtx C, th *ui.Theme) {
		draw(gtx, th)
		gtx.Execute(key.FocusCmd{Tag: tag})
	}
	r.frame()
	r.draw = draw
	r.frame()
}

// A long profile name truncates: the plan and the chevrons stay in the card.
func TestALongProfileNameLeavesThePlanAndTheChevronsInTheCard(t *testing.T) {
	long := strings.Repeat("Personal and then some ", 6)
	var pf profileFooter
	r := newFrameRig(image.Pt(220, 100), func(gtx C, th *ui.Theme) {
		pf.card(gtx, th, sidebarAccount{kind: "claude", plan: backend.QuotaPlan{Name: long, Plan: "Max 5x"}})
	})
	r.frame()
	if at := r.glyph(t, "Max 5x"); at.X > 180 {
		t.Errorf("the plan starts at %d of a 220 card, past the chevrons' room", at.X)
	}
}

// The open filter keeps its room under New, with or without section labels.
func TestTheOpenFilterKeepsItsRoomUnderTheHeader(t *testing.T) {
	at := func(channels []api.Channel) int {
		s := newSidebar(&ui.Root{})
		s.header.open = true
		m := newTestModel(nil)
		m.channels.set("", channels)
		r := newFrameRig(image.Pt(300, 500), func(gtx C, th *ui.Theme) { s.panel(gtx, th, m, "s1") })
		r.frame()
		return r.glyph(t, i18n.T("sidebar.sessionSidebar.filter")).Y
	}
	plain, headed := at(nil), at([]api.Channel{{ID: "c", ProjectID: "p", Name: "launch"}})
	if plain != headed {
		t.Errorf("the filter sits at %d with channels and %d without", headed, plain)
	}
}

// No screen the rail opens has a ×: Esc leaves Extensions as it does Usage and
// Services, and Agents leaves all three.
func TestExtensionsAndUsageLeaveWithoutAClose(t *testing.T) {
	s, r := settingsFrames(t, sectionExtensions)
	r.settle(t)
	r.press(key.NameEscape)
	if s.open {
		t.Error("Escape left Extensions open")
	}
	u := &window{pulls: new(pullsScreen), usageView: &usageScreen{open: true}, extension: new(extensionScreen),
		settings: &settingsScreen{open: true, section: sectionExtensions}, model: newTestModel(nil)}
	u.showAgents()
	if u.usageView.open || u.settings.open {
		t.Errorf("after Agents: usage %v, extensions %v", u.usageView.open, u.settings.open)
	}
}

// Changes covers Services, so the rail lights the list that is up.
func TestServicesUnderChangesLightsTheListsButton(t *testing.T) {
	for _, bots := range []bool{false, true} {
		u, _, _ := bodyRig(t)
		u.caption.Store(&captionLayout{})
		u.model.switchList(bots)
		u.model.openServices("p")
		u.git = &gitPanel{open: true}
		f := u.topbarFrame(C{}, stageView{hasConsole: true}, 0)
		if !f.agents || f.bots != bots || f.servicesOpen {
			t.Errorf("Bots %v: list lit %v, Bots %v, Services %v; want the list's button alone", bots, f.agents, f.bots, f.servicesOpen)
		}
	}
}
