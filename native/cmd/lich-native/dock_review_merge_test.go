package main

import (
	"image"
	"slices"
	"testing"

	"gioui.org/font"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

func TestHasConflictMarkers(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, patch string
		want        bool
	}{
		{"markers added", "@@ -1 +1,5 @@\n+<<<<<<< HEAD\n+a\n+=======\n+b\n+>>>>>>> side\n", true},
		{"a separator alone still counts", "@@ -1 +1,2 @@\n a\n+=======\n", true},
		{"resolved file", "@@ -1 +1,2 @@\n a\n+b\n", false},
		{"markers only in context or removed", "@@ -1,2 +1 @@\n <<<<<<< HEAD\n-=======\n", false},
		{"a longer run of equals is code", "@@ -1 +1 @@\n+========\n", false},
	}
	for _, tt := range tests {
		if got := hasConflictMarkers(tt.patch); got != tt.want {
			t.Errorf("%s: hasConflictMarkers = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestConflictsFirstKeepsGitOrder(t *testing.T) {
	t.Parallel()
	order := []string{"a.go", "b.go", "c.go", "d.go"}
	conflictsFirst(order, []string{"d.go", "b.go"})
	if want := []string{"b.go", "d.go", "a.go", "c.go"}; !slices.Equal(order, want) {
		t.Errorf("order = %q, want %q", order, want)
	}
}

func TestReviewOffersNoRevertMidMerge(t *testing.T) {
	t.Parallel()
	clean := &reviewPanel{}
	if !clean.reverts("a.go") {
		t.Error("a checkout with no merge offers no revert")
	}
	rebasing := &reviewPanel{git: backend.DiffStats{Conflicted: []string{"a.go"}}}
	if rebasing.reverts("a.go") || !rebasing.reverts("b.go") || !rebasing.conflicted("a.go") {
		t.Error("outside a merge, only the conflicted file should lose its revert")
	}
	merging := &reviewPanel{git: backend.DiffStats{Merging: "side", Conflicted: []string{"a.go"}}}
	if merging.reverts("b.go") {
		t.Error("a file the merge brought in clean offers a revert")
	}
	pr := &reviewPanel{pr: &prFiles{}, git: backend.DiffStats{Conflicted: []string{"a.go"}}}
	if pr.conflicted("a.go") {
		t.Error("a pull request's files read the checkout's conflicts")
	}
}

func TestCheckoutSlotNamesTheMerge(t *testing.T) {
	t.Parallel()
	in := footerInput{path: "/repo", isGit: true, git: backend.DiffStats{Branch: "master", Merging: "fix-post-title"}}
	s, ok := footerSlotOf("checkout", in)
	if want := "master · merging fix-post-title"; !ok || s.Text != want || s.Hint != want {
		t.Errorf("checkout slot = %q (hint %q), want %q", s.Text, s.Hint, want)
	}
	in.git.Merging = ""
	if s, _ := footerSlotOf("checkout", in); s.Text != "master" {
		t.Errorf("checkout slot with no merge = %q, want master", s.Text)
	}
}

func TestSameDiffSeesTheConflicts(t *testing.T) {
	t.Parallel()
	a := backend.DiffStats{Files: 1, Merging: "side", Conflicted: []string{"a.go"}}
	b := a
	b.Conflicted = nil
	if sameDiff(a, b) || !sameDiff(a, a) {
		t.Error("sameDiff misses a file leaving the conflict list")
	}
}

// conflictHeader draws a conflicted file's header row, width wide, as it
// stands with the pointer over it or not.
func conflictHeader(th *ui.Theme, width int, over bool) *frameRig {
	p := &reviewPanel{root: new(ui.Root), git: backend.DiffStats{Merging: "side", Conflicted: []string{"queue.go"}}}
	c := &fileCard{panel: p, git: patchFile{path: "queue.go"}, gitText: "+<<<<<<< HEAD\n", open: true}
	c.over.over = over
	r := newFrameRig(image.Pt(width, 28), func(gtx C, th *ui.Theme) { c.headerRow(gtx, th, p) })
	r.theme = th
	r.frame()
	return r
}

// conflictHeaderNarrow is the row in Changes in a 900 wide window.
const conflictHeaderNarrow = 238

func TestANarrowConflictHeaderKeepsTheFilesNameWhole(t *testing.T) {
	th := appTheme(t)
	inEveryLocale(t, func(t *testing.T) {
		wide := conflictHeader(th, 900, false)
		if !wide.shows(i18n.T("git.merge.inConflict")) {
			t.Fatalf("a wide header does not say the file is in conflict:\n%s", wide.drawn())
		}
		name := naturalWidth(fitContext(900), th.Text(ui.TextXS, "queue.go").Weight(font.Medium).Layout)
		resolve := buttonBox(t, wide, i18n.T("git.resolve.open")).Dx()
		for width := conflictHeaderNarrow; width <= 500; width++ {
			r := conflictHeader(th, width, false)
			if got := labelBox(t, r, "queue.go").Dx(); got < name {
				t.Fatalf("%d wide: the name takes %d, want its whole %d", width, got, name)
			}
			if got := buttonBox(t, r, i18n.T("git.resolve.open")); got.Dx() != resolve || got.Max.X > width {
				t.Fatalf("%d wide: Resolve is %v, want it %d wide and inside", width, got, resolve)
			}
		}
		if said := i18n.T("git.merge.inConflict"); !conflictHeader(th, 500, false).shows(said) {
			t.Errorf("500 wide: %q is gone with room for it", said)
		}
	})
}

// What stands at rest stays as the pointer comes over the file.
func TestAConflictHeaderSaysTheSameUnderThePointer(t *testing.T) {
	th, said := appTheme(t), i18n.T("git.merge.inConflict")
	for width := conflictHeaderNarrow; width <= 500; width++ {
		if rest, over := conflictHeader(th, width, false).shows(said), conflictHeader(th, width, true).shows(said); rest != over {
			t.Fatalf("%d wide: %q shown at rest %v, under the pointer %v", width, said, rest, over)
		}
	}
}
