package bots

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichdotdev/lich/api"
)

func (r *rig) diff(t *testing.T, id string) map[string]api.BotFileDiff {
	t.Helper()
	d, err := r.MemoryDiff(t.Context(), api.SessionIDOptions{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]api.BotFileDiff{}
	for _, f := range d.Files {
		out[f.Path] = f
	}
	return out
}

func writeHome(t *testing.T, home, rel, text string) {
	t.Helper()
	path := filepath.Join(home, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryDiff(t *testing.T) {
	r := newRig(t, "bot")
	r.bot(t, "bot")
	home := r.homeOf("bot")
	writeHome(t, home, memoryFile, "- one\n- two\n")
	writeHome(t, home, "CHANNEL-old.md", "gone soon\n")
	if got := r.diff(t, "bot"); len(got) != 0 {
		t.Fatalf("the first look is the starting point, got %v", got)
	}

	writeHome(t, home, memoryFile, "- one\n- three\n- four\n")
	writeHome(t, home, "CHANNEL-launch.md", "new\n")
	writeHome(t, home, "skills/release/SKILL.md", "---\nname: release\n---\n")
	writeHome(t, home, instructionsFile, "not watched\n")
	if err := os.Remove(filepath.Join(home, "CHANNEL-old.md")); err != nil {
		t.Fatal(err)
	}
	got := r.diff(t, "bot")
	mem := got[memoryFile]
	if mem.Status != api.BotFileChanged || mem.Added != 2 || mem.Removed != 1 || !strings.Contains(mem.Diff, "diff --git a/MEMORY.md b/MEMORY.md") {
		t.Errorf("MEMORY.md = %+v", mem)
	}
	for path, status := range map[string]string{"CHANNEL-launch.md": api.BotFileAdded, "skills/release/SKILL.md": api.BotFileAdded, "CHANNEL-old.md": api.BotFileRemoved} {
		if got[path].Status != status {
			t.Errorf("%s = %+v, want %s", path, got[path], status)
		}
	}
	if len(got) != 4 {
		t.Errorf("diffed %d files, want 4: %v", len(got), got)
	}

	for _, p := range []string{memoryFile, "CHANNEL-old.md"} {
		if _, err := r.MarkMemorySeen(t.Context(), api.MarkBotMemorySeenOptions{SessionID: "bot", Path: p}); err != nil {
			t.Fatal(err)
		}
	}
	got = r.diff(t, "bot")
	if _, ok := got[memoryFile]; ok {
		t.Error("MEMORY.md still differs once opened")
	}
	if _, ok := got["CHANNEL-old.md"]; ok {
		t.Error("a removed file still differs once opened")
	}
}

func TestMarkMemorySeenRefusesOtherPaths(t *testing.T) {
	r := newRig(t, "bot")
	r.bot(t, "bot")
	for _, p := range []string{instructionsFile, "../MEMORY.md", "/etc/passwd", "skills/../../x/SKILL.md", "skills/a/b/SKILL.md"} {
		if _, err := r.MarkMemorySeen(t.Context(), api.MarkBotMemorySeenOptions{SessionID: "bot", Path: p}); err == nil {
			t.Errorf("MarkMemorySeen took %q", p)
		}
	}
}

// A file the bot rewrites with Windows line ends holds the same text.
func TestMemoryDiffReadsCRLFAsLF(t *testing.T) {
	r := newRig(t, "bot")
	r.bot(t, "bot")
	home := r.homeOf("bot")
	writeHome(t, home, memoryFile, "- one\n- two\n")
	r.diff(t, "bot")
	writeHome(t, home, memoryFile, "- one\r\n- two\r\n")
	if got := r.diff(t, "bot"); len(got) != 0 {
		t.Errorf("line ends alone differ: %v", got)
	}
}

// The event comes when what differs changes, not at every turn's end.
func TestMemoryEventOnContentChange(t *testing.T) {
	r := newRig(t, "bot")
	r.bot(t, "bot")
	home := r.homeOf("bot")
	writeHome(t, home, memoryFile, "- one\n")
	r.diff(t, "bot")
	name := api.BotMemoryEvent.Name
	r.Observe("bot", stateDone)
	if n := r.f.emitted(name); n != 0 {
		t.Fatalf("a turn that changed nothing emitted %d", n)
	}
	writeHome(t, home, memoryFile, "- one\n- two\n")
	r.Observe("bot", stateDone)
	r.Observe("bot", stateDone)
	if n := r.f.emitted(name); n != 1 {
		t.Errorf("one change emitted %d events", n)
	}
	writeHome(t, home, memoryFile, "- one\n- three\n")
	r.Observe("bot", stateDone)
	if n := r.f.emitted(name); n != 2 {
		t.Errorf("a second change emitted %d events in all, want 2", n)
	}
}

// The last-opened copies belong to the bot's home, so a bot moved to a new
// session keeps its diff.
func TestMemoryDiffFollowsTheBotToANewSession(t *testing.T) {
	r := newRig(t, "bot", "next")
	r.bot(t, "bot")
	home := r.homeOf("bot")
	writeHome(t, home, memoryFile, "- one\n")
	r.diff(t, "bot")
	writeHome(t, home, memoryFile, "- two\n")
	if err := r.db.MoveBot("bot", "next", true); err != nil {
		t.Fatal(err)
	}
	if got := r.diff(t, "next"); got[memoryFile].Status != api.BotFileChanged {
		t.Errorf("the moved bot's diff = %v", got)
	}
}
