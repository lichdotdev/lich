package main

import (
	"context"
	"image"
	"testing"

	"gioui.org/io/key"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

// The app rail is the way out of the screens it opens: Agents leaves each of
// them for the sessions.
func TestTheRailsAgentsLeavesEveryScreen(t *testing.T) {
	u, _, _ := welcomeRig(t, installedClaude)
	u.pulls, u.usageView, u.extension = new(pullsScreen), new(usageScreen), new(extensionScreen)
	open := map[string]func(){
		"settings":   func() { u.settings.open = true },
		"extensions": func() { u.settings.open, u.settings.section = true, sectionExtensions },
		"pulls":      func() { u.pulls.open = true },
		"usage":      func() { u.usageView.open = true },
		"services":   func() { u.model.openServices("p") },
	}
	for name, show := range open {
		show()
		u.applyTopbar(topbarAction{agents: true})
		if u.settings.open || u.pulls.open || u.usageView.open || u.extension.open || u.model.servicesShown() {
			t.Errorf("%s: Agents left a screen open", name)
		}
	}
}

// Esc leaves Usage, the one rail screen that had only its close button.
func TestEscLeavesUsage(t *testing.T) {
	s := newUsageScreen(&ui.Root{}, t.Context(), func(context.Context, api.UsageReportOptions) (api.UsageReport, error) {
		return api.UsageReport{}, nil
	}, func() {})
	s.show()
	var act usageAction
	r := newFrameRig(image.Pt(800, 600), func(gtx C, th *ui.Theme) {
		if a := s.layout(gtx, th, usageInput{}); a.close {
			act = a
		}
	})
	r.frame()
	r.press(key.NameEscape)
	if !act.close {
		t.Error("Esc asked for nothing")
	}
}

// The session stays lit under every screen of the rail, Services included,
// and goes dark under a channel, which is a row of its own.
func TestTheSidebarKeepsTheSessionLitUnderServices(t *testing.T) {
	sv := sessionView{ID: "s1"}
	if got := sidebarActive(stageView{active: sv, hasConsole: true}); got != "s1" {
		t.Errorf("under Services the sidebar lights %q, want s1", got)
	}
	if got := sidebarActive(stageView{active: sv, hasConsole: true, channel: true}); got != "" {
		t.Errorf("under a channel the sidebar lights %q, want none", got)
	}
}

// The project's tab stays lit under Settings and Extensions, as under the
// rail's other screens, and a click on it goes back to the project's stage.
func TestTheLitTabLeavesAScreenOfTheRail(t *testing.T) {
	for _, section := range []string{sectionGeneral, sectionExtensions} {
		u, _, _ := welcomeRig(t, installedClaude)
		u.pulls, u.usageView, u.extension = new(pullsScreen), new(usageScreen), new(extensionScreen)
		u.settings.open, u.settings.section = true, section
		f := topbarFrame{stripX: 60, tabs: []projectTab{{ID: "p", Name: "lich"}}, active: "p",
			settings: section != sectionExtensions, extensionsOpen: section == sectionExtensions}
		bar := newTopbar(&ui.Root{})
		r := newFrameRig(image.Pt(600, 60), func(gtx C, th *ui.Theme) { u.applyTopbar(bar.layout(gtx, th, f)) })
		r.frame()
		r.click(t, r.at(t, "lich"))
		if u.settings.open {
			t.Errorf("%s: a click on the lit tab left the screen open", section)
		}
	}
}
