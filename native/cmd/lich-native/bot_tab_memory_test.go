package main

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// A note that changed since the person last opened it shows what it changed,
// and a click unfolds it to its diff instead of opening it.
func TestBotFilesUnfoldAChangedNote(t *testing.T) {
	tab := &botTab{
		id: "s1", bots: new(botsStore), artifacts: newArtifactsTab(new(artifactStore)),
		codeFont: func() (string, unit.Sp) { return "", 12 },
		home: api.BotFiles{Home: "/home/bot", Files: []api.Artifact{
			{Name: "INSTRUCTIONS.md", Path: "/home/bot/INSTRUCTIONS.md", Modified: 1},
			{Name: "MEMORY.md", Path: "/home/bot/MEMORY.md", Modified: 1},
		}},
	}
	tab.memory.diffs = map[string]api.BotFileDiff{"MEMORY.md": {Path: "MEMORY.md", Status: api.BotFileChanged, Added: 2, Removed: 1,
		Diff: "diff --git a/MEMORY.md b/MEMORY.md\n--- a/MEMORY.md\n+++ b/MEMORY.md\n@@ -1 +1,2 @@\n-a\n+b\n+c\n"}}
	staged := ""
	tab.artifacts.stage = func(_ string, f backend.Artifact) { staged = f.Path }
	var root ui.Root
	rig := newFrameRig(image.Pt(440, 420), func(gtx C, th *ui.Theme) {
		rows := tab.homeRows(th, &root, "s1")
		children := make([]layout.FlexChild, len(rows))
		for i, r := range rows {
			children[i] = layout.Rigid(r)
		}
		layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	rig.frame()
	rig.at(t, "+2")
	rig.at(t, "-1")
	rig.click(t, rig.at(t, "MEMORY.md"))
	rig.frame()
	if _, open := tab.memory.open["MEMORY.md"]; !open {
		t.Fatal("a click on a changed note did not unfold it")
	}
	if staged != "" {
		t.Errorf("a changed note opened as a preview: %q", staged)
	}
	rig.click(t, rig.at(t, "INSTRUCTIONS.md"))
	if staged != "/home/bot/INSTRUCTIONS.md" {
		t.Errorf("an unchanged note opened %q, want its preview", staged)
	}
}

// A note or skill the bot deleted is gone from its home but not from what it
// changed: it still has a row, under its group, that unfolds to its diff.
func TestBotFilesShowADeletedNote(t *testing.T) {
	tab := &botTab{
		id: "s1", bots: new(botsStore), artifacts: newArtifactsTab(new(artifactStore)),
		codeFont: func() (string, unit.Sp) { return "", 12 },
		home:     api.BotFiles{Home: "/home/bot", Files: []api.Artifact{{Name: "MEMORY.md", Path: "/home/bot/MEMORY.md", Modified: 1}}},
	}
	tab.memory.diffs = map[string]api.BotFileDiff{
		"CHANNEL-ops.md":         {Path: "CHANNEL-ops.md", Status: api.BotFileRemoved, Removed: 3},
		"skills/deploy/SKILL.md": {Path: "skills/deploy/SKILL.md", Status: api.BotFileRemoved, Removed: 5},
	}
	var root ui.Root
	rig := newFrameRig(image.Pt(440, 420), func(gtx C, th *ui.Theme) {
		rows := tab.homeRows(th, &root, "s1")
		children := make([]layout.FlexChild, len(rows))
		for i, r := range rows {
			children[i] = layout.Rigid(r)
		}
		layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	rig.frame()
	rig.at(t, "SKILLS")
	rig.at(t, "deploy")
	rig.click(t, rig.at(t, "CHANNEL-ops.md"))
	rig.frame()
	if _, open := tab.memory.open["CHANNEL-ops.md"]; !open {
		t.Fatal("a click on a deleted note did not unfold it")
	}
}
