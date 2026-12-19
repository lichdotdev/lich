package main

import (
	"context"
	"path/filepath"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
)

// botMemoryState is what the Files sub-tab knows of the bot's notes beside
// what its home holds: what each changed since the person last opened it, the
// ones unfolded to their diff, and the BotMemoryEvent count it was read after.
type botMemoryState struct {
	diffs map[string]api.BotFileDiff
	open  map[string]*chatEditDiff
	cells chatDiffCells
	gen   int
}

// homeDir is the bot's home, the folder its notes are in; "" with none.
func homeDir(home api.BotFiles) string {
	if len(home.Files) == 0 {
		return ""
	}
	return filepath.Dir(home.Files[0].Path)
}

// relOf is path from the bot's home, slash-separated, as its diff names it.
func relOf(dir, path string) string {
	rel, err := filepath.Rel(dir, path)
	if dir == "" || err != nil {
		return ""
	}
	return filepath.ToSlash(rel)
}

// followMemory reads the diff again once the backend says it changed.
func (t *botTab) followMemory(id string) {
	if gen := t.bots.memoryGeneration(id); gen != t.memory.gen {
		t.memory.gen = gen
		c := t.client(id)
		go func() {
			t.readHome(c, id)
			t.invalidate()
		}()
	}
}

// readMemory reads what the bot's notes changed; called with readHome.
func (t *botTab) readMemory(c *backend.Client, id string) {
	d, err := c.BotMemoryDiff(t.ctx, id)
	if err != nil {
		return
	}
	diffs := make(map[string]api.BotFileDiff, len(d.Files))
	for _, f := range d.Files {
		diffs[f.Path] = f
	}
	t.mu.Lock()
	if t.id == id {
		t.memory.diffs = diffs
	}
	t.mu.Unlock()
}

// diffOf is what the file at rel changed, false when it did not.
func (t *botTab) diffOf(rel string) (api.BotFileDiff, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	d, ok := t.memory.diffs[rel]
	return d, ok
}

// toggleMemory unfolds a changed note to its diff, or folds it, which is
// the person having read it: its diff starts again from what it holds now.
func (t *botTab) toggleMemory(id, rel string) {
	if t.memory.open == nil {
		t.memory.open = map[string]*chatEditDiff{}
	}
	if _, open := t.memory.open[rel]; !open {
		t.memory.open[rel] = new(chatEditDiff)
		return
	}
	delete(t.memory.open, rel)
	t.markSeen(id, rel)
}

// markSeen tells the backend the person opened rel, and reads the diff back.
func (t *botTab) markSeen(id, rel string) {
	if _, changed := t.diffOf(rel); !changed {
		return
	}
	t.do(id, func(ctx context.Context, c *backend.Client) error {
		err := c.MarkBotMemorySeen(ctx, id, rel)
		t.readHome(c, id)
		t.invalidate()
		return err
	})
}

// memoryDiff is an unfolded note's diff, in the editors' code font.
func (t *botTab) memoryDiff(gtx C, th *ui.Theme, rel string) D {
	d, ok := t.diffOf(rel)
	view := t.memory.open[rel]
	if !ok || view == nil {
		return D{}
	}
	family, size := t.codeFont()
	view.build(d.Diff, family, size)
	cell, err := t.memory.cells.height(gtx, family, size)
	if err != nil || view.fail {
		return D{}
	}
	return layout.Inset{Left: rowInset, Right: ui.Space(1), Bottom: ui.Space(1)}.Layout(gtx, func(gtx C) D {
		return view.layout(gtx, th, th.Code, cell)
	})
}

// codeFontOf is the editors' code font, for the bot tab's diffs.
func (u *window) codeFontOf() (string, unit.Sp) { return u.editors.family, u.editors.size }
