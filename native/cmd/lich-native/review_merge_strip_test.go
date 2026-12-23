package main

import (
	"image"
	"testing"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// The merge strip is as wide as Changes' diff column in a 900 wide window.
const narrowDiffColumn = 282

func TestANarrowMergeStripPutsItsButtonsUnderTheText(t *testing.T) {
	p := &reviewPanel{root: new(ui.Root), git: backend.DiffStats{Merging: "main", Branch: "fix/lsp", Conflicted: []string{"a.go"}}}
	inEveryLocale(t, func(t *testing.T) {
		r := newFrameRig(image.Pt(narrowDiffColumn, 300), func(gtx C, th *ui.Theme) { p.layoutMerge(gtx, th) })
		r.frame()
		text := labelBox(t, r, mergingText(p.git))
		abort := labelBox(t, r, i18n.T("git.merge.abort"))
		// Labels' bounds run to their column's end, so beside the buttons the
		// text's column stops where they start.
		if text.Max.X <= abort.Min.X {
			t.Errorf("Abort at %v stands beside the text at %v and squeezes it", abort, text)
		}
	})
}

func TestANarrowMergeStripAsksWithItsButtonsUnderTheQuestion(t *testing.T) {
	p := &reviewPanel{root: new(ui.Root), git: backend.DiffStats{Merging: "main", Branch: "fix/lsp", Conflicted: []string{"a.go"}}}
	p.merge.asking = true
	inEveryLocale(t, func(t *testing.T) {
		r := newFrameRig(image.Pt(narrowDiffColumn, 300), func(gtx C, th *ui.Theme) { p.layoutMerge(gtx, th) })
		r.frame()
		text := labelBox(t, r, i18n.T("git.merge.abortAsk"))
		keep := labelBox(t, r, i18n.T("git.merge.keep"))
		if text.Max.X <= keep.Min.X {
			t.Errorf("Keep at %v stands beside the question at %v and squeezes it", keep, text)
		}
	})
}
