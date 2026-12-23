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
		// Two buttons wider than the column take a line each, or one is cut.
		wide := func(key string) int {
			button := r.theme.Button(new(ui.Clickable), i18n.T(key))
			button.Size = ui.SizeSM
			return naturalWidth(fitContext(900), button.Layout)
		}
		abort := labelBox(t, r, i18n.T("git.merge.abort"))
		// The strip's insets and the gap between the two.
		room := narrowDiffColumn - int(ui.Space(3)+ui.Space(2)+ui.Space(2))
		if wide("git.merge.keep")+wide("git.merge.abort") > room && abort.Min.Y <= keep.Min.Y {
			t.Errorf("Abort at %v shares the line of Keep at %v, wider than the column", abort, keep)
		}
	})
}
