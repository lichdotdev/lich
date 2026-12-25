package main

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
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

// The settings list the three git switches with the command each stands for,
// and say under them where a switch turned off does not hold.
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
	for _, want := range []string{"Git", "Push branches", "git push", "Push tags", "git push --tags", "Merge pull requests", "gh pr merge",
		"cursor runs no hooks in its chat, so these switches do not hold there",
		"Some of its sessions run a lich-plugin too old to hold these switches"} {
		rig.at(t, want)
	}
	if rig.at(t, "Some of its sessions run a lich-plugin too old to hold these switches").Y < rig.at(t, "Merge pull requests").Y {
		t.Error("the gap is drawn over the switches, want it under them")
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

// Two switches clicked before the bots event lands build on each other: the
// second call carries the first, and both stay drawn on meanwhile.
func TestBotAccessQuickClicksKeepEachOther(t *testing.T) {
	c, calls := botCalls(t)
	tab := &botTab{
		id: "s1", bots: new(botsStore), artifacts: newArtifactsTab(new(artifactStore)), providers: newProviderBook(nil, func() {}),
		session: func(string) (sessionView, bool) { return sessionView{Kind: "claude"}, true },
		client:  func(string) *backend.Client { return c }, ctx: t.Context(), fail: func(error) {},
	}
	rig := accessRig(tab, api.Bot{SessionID: "s1"})
	rig.frame()
	switchOf := func(label string) f32.Point { p := rig.at(t, label); return f32.Pt(420, p.Y) }
	rig.click(t, switchOf("Push branches"))
	rig.frame()
	rig.click(t, switchOf("Push tags"))
	rig.frame()
	if !tab.git[0].Value || !tab.git[1].Value {
		t.Errorf("switches drawn %v %v before the event, want both on", tab.git[0].Value, tab.git[1].Value)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(calls()) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	got := calls()
	if len(got) != 2 || !strings.Contains(got[1], `"push":true`) || !strings.Contains(got[1], `"tag":true`) {
		t.Errorf("calls = %q, want the second to keep push on", got)
	}
}
