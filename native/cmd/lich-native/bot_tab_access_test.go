package main

import (
	"image"
	"strings"
	"testing"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/ui"
)

func accessRig(tab *botTab, bot api.Bot) *frameRig {
	return newFrameRig(image.Pt(440, 420), func(gtx C, th *ui.Theme) {
		rows := tab.accessRows(th, "s1", bot)
		children := make([]layout.FlexChild, len(rows))
		for i, r := range rows {
			children[i] = layout.Rigid(r)
		}
		layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

// The Access sub-tab lists the three git switches with the command each
// stands for, and says where a switch turned off does not hold.
func TestBotAccessListsGitSwitches(t *testing.T) {
	tab := &botTab{
		id: "s1", bots: new(botsStore), artifacts: newArtifactsTab(new(artifactStore)), providers: newProviderBook(nil, func() {}),
		session: func(string) (sessionView, bool) { return sessionView{Kind: "cursor"}, true },
	}
	bot := api.Bot{SessionID: "s1", Git: api.BotGit{Push: true}, GitUnheld: []api.BotGitUnheld{
		{SessionID: "s1", Reason: api.GitUnheldNoHooks},
		{SessionID: "seat", Reason: api.GitUnheldOldPlugin},
		{SessionID: "seat2", Reason: api.GitUnheldOldPlugin},
	}}
	rig := accessRig(tab, bot)
	rig.frame()
	for _, want := range []string{"GIT", "Push branches", "git push", "Push tags", "git push --tags", "Merge pull requests", "gh pr merge",
		"cursor runs no hooks in its chat, so these switches do not hold there",
		"Some of its sessions run a lich-plugin too old to hold these switches"} {
		rig.at(t, want)
	}
	if !tab.git[0].Value || tab.git[1].Value || tab.git[2].Value {
		t.Errorf("switches = %v %v %v, want push alone on", tab.git[0].Value, tab.git[1].Value, tab.git[2].Value)
	}
}

// With every switch on nothing is held, so no line says where it is not.
func TestBotAccessAllOnHidesTheGaps(t *testing.T) {
	tab := &botTab{
		id: "s1", bots: new(botsStore), artifacts: newArtifactsTab(new(artifactStore)), providers: newProviderBook(nil, func() {}),
		session: func(string) (sessionView, bool) { return sessionView{Kind: "cursor"}, true },
	}
	bot := api.Bot{SessionID: "s1", Git: api.BotGit{Push: true, Tag: true, Merge: true},
		GitUnheld: []api.BotGitUnheld{{SessionID: "s1", Reason: api.GitUnheldNoHooks}}}
	rig := accessRig(tab, bot)
	rig.frame()
	if gap := "cursor runs no hooks in its chat, so these switches do not hold there"; strings.Contains(rig.drawn(), gap) {
		t.Errorf("a bot with every switch on says %q", gap)
	}
}
