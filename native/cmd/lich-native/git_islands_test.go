package main

import (
	"cmp"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const (
	islandsWide   = 1200
	islandsLeft   = 312
	islandsGap    = 6
	longBackLabel = "Investigate the flaky relay ticket on the Windows runner"
)

func islandsRig(t *testing.T, width int) (*frameRig, *gitPanel, *gitPanelInput) {
	t.Helper()
	r, g, in := changesRig(t, width)
	in.back, in.cur.Ahead, in.cur.Upstream = longBackLabel, 2, "origin/main"
	r.settle(t)
	return r, g, in
}

// islandsAre fails unless the screen is two islands, the left one left px
// wide, or one island for left 0.
func islandsAre(t *testing.T, r *frameRig, left int) {
	t.Helper()
	r.ground = r.theme.Canvas
	r.settle(t)
	img := renderRig(t, r)
	// Down the whole height, header included, under the corners' radius.
	gutterAt := func(x int) bool {
		for y := 20; y < r.size.Y-20; y++ {
			if !inkNear(img.RGBAAt(x, y), r.theme.Canvas) {
				return false
			}
		}
		return true
	}
	if left == 0 {
		for x := 1; x < r.size.X-1; x++ {
			if gutterAt(x) {
				t.Fatalf("a gutter at x=%d, want one island:\n%s", x, r.drawn())
			}
		}
		return
	}
	for x := left; x < left+islandsGap; x++ {
		if !gutterAt(x) {
			t.Fatalf("x=%d is not the gutter of a %dpx left island:\n%s", x, left, r.drawn())
		}
	}
	// No hairline: each island's own ground runs to the gutter.
	for _, x := range []int{left - 1, left + islandsGap} {
		if !painted(img, image.Rect(x, r.size.Y/2, x+1, r.size.Y/2+1), r.theme.Sidebar) {
			t.Fatalf("x=%d beside the gutter is %v, want the island's %v", x, img.RGBAAt(x, r.size.Y/2), r.theme.Sidebar)
		}
	}
}

// buttonOf is the box of the button that says label.
func buttonOf(t *testing.T, r *frameRig, label string) image.Rectangle {
	t.Helper()
	b, ok := r.smallestClickAt(r.glyph(t, label))
	if !ok {
		t.Fatalf("no button says %q:\n%s", label, r.drawn())
	}
	return b
}

// steady is where the header's controls that no state takes away stand: the
// way back and the tabs from the left, the push from the right.
func steady(t *testing.T, r *frameRig) [3]int {
	t.Helper()
	push := i18n.T("git.sync.push", i18n.Args{"count": 2})
	return [3]int{
		buttonOf(t, r, longBackLabel).Max.X,
		r.glyph(t, i18n.T("git.commit.changes")).X,
		buttonOf(t, r, push).Max.X,
	}
}

func TestChangesIsTwoIslandsAGutterApartOnBothThemes(t *testing.T) {
	for name, palette := range map[string]ui.Palette{"dark": ui.Dark, "light": ui.Light} {
		t.Run(name, func(t *testing.T) {
			r, _, _ := islandsRig(t, islandsWide)
			r.theme.Palette = palette
			islandsAre(t, r, islandsLeft)
		})
	}
}

func TestEachHeaderControlStandsOnItsIsland(t *testing.T) {
	r, _, _ := islandsRig(t, islandsWide)
	for _, label := range []string{longBackLabel, "History"} {
		if at := r.glyph(t, label); at.X >= islandsLeft {
			t.Errorf("%q left its island: %v", label, at)
		}
	}
	push := i18n.T("git.sync.push", i18n.Args{"count": 2})
	branch, sync := buttonOf(t, r, "main"), buttonOf(t, r, push)
	if branch.Min.X < islandsLeft+islandsGap || sync.Min.X < branch.Max.X || sync.Max.X != islandsWide-int(ui.Space(2)) {
		t.Errorf("the branch %v and the push %v are not at the right", branch, sync)
	}
}

func TestOneIslandAndTwoKeepTheHeaderAndTheMessage(t *testing.T) {
	b := &gitWorkBackend{}
	r, g, in := changesRigOf(t, b, islandsWide)
	in.back, in.cur.Ahead, in.cur.Upstream = longBackLabel, 2, "origin/main"
	g.form.message.SetText("fix: kept")
	r.settle(t)
	islandsAre(t, r, islandsLeft)
	want := steady(t, r)

	// History with no commit open, then with one, then shut again.
	r.clickLabel(t, "History")
	r.waitFor(t, "first")
	islandsAre(t, r, 0)
	if got := steady(t, r); got != want {
		t.Errorf("History moved the header: %v, want %v", got, want)
	}
	r.clickLabel(t, "first")
	r.waitFor(t, gitHeadMessage)
	islandsAre(t, r, 500)
	// The tabs stay; the way back is cut against the narrower column.
	if got := steady(t, r); got != want {
		t.Errorf("an open commit moved the header: %v, want %v", got, want)
	}
	r.clickLabel(t, "first")
	islandsAre(t, r, 0)

	r.clickLabel(t, i18n.T("git.commit.changes"))
	islandsAre(t, r, islandsLeft)
	if got := g.form.message.Text(); got != "fix: kept" {
		t.Errorf("the message is %q", got)
	}

	// The last file committed.
	b.clean(true)
	in.cur.Files, in.cur.Added, in.review.git = 0, 0, in.cur
	in.review.git.Files, in.review.git.Added = 0, 0
	r.until(t, "a clean checkout", func() bool { return !r.shows("Commit 1 file") })
	islandsAre(t, r, 0)
	if got := steady(t, r); got != want {
		t.Errorf("a clean checkout moved the header: %v, want %v", got, want)
	}
	if got := g.form.message.Text(); got != "fix: kept" {
		t.Errorf("the message is %q", got)
	}
}

func TestTheMessageKeepsItsFocusAndKeysAcrossAnEdit(t *testing.T) {
	b := &gitWorkBackend{}
	r, g, in := changesRigOf(t, b, islandsWide)
	g.form.message.SetText("fix: by keys")
	r.settle(t)
	r.router.Source().Execute(key.FocusCmd{Tag: &g.form.message})
	r.settle(t)
	in.cur.Added++
	r.settle(t)
	if !r.router.Source().Focused(&g.form.message) {
		t.Fatal("the message lost the focus")
	}
	r.router.Queue(key.Event{Name: key.NameReturn, Modifiers: key.ModShortcut, State: key.Press})
	r.frame()
	b.asked(t, "project.GitCreateCommit", new(struct{}))
}

func TestTheLeftIslandResizesFromTheGutterWithinItsLimits(t *testing.T) {
	r, g, _ := islandsRig(t, islandsWide)
	gutterX := func() f32.Point { return f32.Pt(float32(g.changesCol.rem*remDp)+3, 300) }
	// The columns' own edges take no drag.
	dragFrom(r, f32.Pt(islandsLeft-2, 300), 40)
	dragFrom(r, f32.Pt(islandsLeft+islandsGap+2, 300), 40)
	islandsAre(t, r, islandsLeft)
	hoverPaintsNothing(t, r, gutterX())
	dragFrom(r, gutterX(), 40)
	islandsAre(t, r, islandsLeft+40)
	dragFrom(r, gutterX(), 900)
	islandsAre(t, r, 40*remDp)
	dragFrom(r, gutterX(), -900)
	// The column's minimum, or what its tabs need when that is more.
	islandsAre(t, r, int(max(14*remDp, g.changesCol.floor)))
}

func TestTheDiffKeepsItsFloorWhateverWidthWasSaved(t *testing.T) {
	r, g, _ := islandsRig(t, int(pullsSingleWidth))
	g.changesCol.rem = 40
	islandsAre(t, r, int(pullsSingleWidth)-gitDiffFloorRem*remDp)
}

func TestUnder860ChangesIsOneIsland(t *testing.T) {
	for width, left := range map[int]int{int(pullsSingleWidth) - 1: 0, int(pullsSingleWidth): islandsLeft} {
		r, _, _ := islandsRig(t, width)
		islandsAre(t, r, left)
	}
}

func TestAConflictFreeMergeStripStandsOnTheDiffsIsland(t *testing.T) {
	r, _, in := islandsRig(t, islandsWide)
	in.review.git.Merging = "side"
	r.settle(t)
	islandsAre(t, r, islandsLeft)
	if at := r.glyph(t, i18n.T("git.merge.commit")); at.X < islandsLeft+islandsGap {
		t.Errorf("Commit merge is at %v, left of the diff", at)
	}
}

func TestTheDiffOffersASplitFrom820(t *testing.T) {
	// The diff's island is what the left one and the gutter leave.
	edge := int(reviewSplitMinWidth) + islandsLeft + islandsGap
	for width, want := range map[int]bool{edge - 1: false, edge: true} {
		r, g, _ := islandsRig(t, width)
		r.waitFor(t, "a.go")
		r.settle(t)
		if got := g.review.(*reviewPanel).splitOK; got != want {
			t.Errorf("width %d: split offered %v, want %v", width, got, want)
		}
	}
}

func TestACommitsFileSplitsFrom560(t *testing.T) {
	diff := "diff --git a/pkg/c.go b/pkg/c.go\n--- a/pkg/c.go\n+++ b/pkg/c.go\n@@ -1 +1 @@\n-x\n+y\n"
	// The log, the gutter and the well's two margins stand beside the diff.
	edge := int(splitMinWidth) + 500 + islandsGap + 2*int(ui.Space(2))
	for width, want := range map[int]bool{edge - 1: false, edge: true} {
		r, g, _ := changesRigOf(t, &gitWorkBackend{diff: diff}, width)
		r.clickLabel(t, "History")
		r.waitFor(t, "first")
		r.clickLabel(t, "first")
		r.waitFor(t, gitHeadMessage)
		g.detail.split = true
		r.clickLabel(t, "c.go")
		r.until(t, "the diff", func() bool { return g.detail.view != nil })
		r.settle(t)
		if got := g.detail.view.Split; got != want {
			t.Errorf("width %d: split %v, want %v", width, got, want)
		}
	}
}

func TestOutOfRoomTheWayBackIsCutAndNeverTheTabsInEveryLocale(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	for _, locale := range i18n.Locales {
		t.Run(string(locale), func(t *testing.T) {
			i18n.SetCurrent(locale)
			r, g, _ := changesRig(t, islandsWide)
			g.changesCol.rem = g.changesCol.minRem
			r.settle(t)
			left := int(g.changesCol.rem * remDp)
			for _, tab := range []string{i18n.T("git.commit.changes"), i18n.T("git.panel.history")} {
				if b := r.boxAround(t, tab, image.Pt(left, int(ui.RowHeight))); b.Max.X > left-int(ui.Space(2)) || strings.TrimSpace(tab) == "" {
					t.Errorf("tab %q ends at %d in a %dpx island", tab, b.Max.X, left)
				}
			}
		})
	}
}

func TestOutOfRoomTheBranchIsCutBeforeThePush(t *testing.T) {
	r, g, in := islandsRig(t, int(pullsSingleWidth))
	g.changesCol.rem = g.changesCol.maxRem
	in.cur.Branch = "feat/a-branch-name-long-enough-to-never-fit-beside-anything-else"
	in.review.git.Branch, in.cur.Behind = in.cur.Branch, 12
	r.settle(t)
	for _, label := range []string{i18n.T("git.sync.push", i18n.Args{"count": 2}), i18n.T("git.sync.pull", i18n.Args{"count": 12})} {
		b := buttonOf(t, r, label)
		if b.Max.X > r.size.X-int(ui.Space(2)) || b.Dx() < 60 {
			t.Errorf("%q is cut: %v", label, b)
		}
	}
}

// A name the header can show at all stands whole wherever the diff has room
// to spare for it, and the tabs still hold their place.
func TestTheWayBackIsWholeWhereTheWindowHasRoomForIt(t *testing.T) {
	const name = "Fix the flaky relay ticket"
	r, _, in := islandsRig(t, islandsWide)
	in.back = name
	r.settle(t)
	gtx := C{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(r.size)}
	b := r.theme.Button(new(ui.Clickable), name)
	b.Variant, b.Icon = ui.VariantSecondary, icGitBack
	whole := naturalWidth(gtx, b.Layout)
	tabs := r.glyph(t, i18n.T("git.commit.changes")).X
	for _, tab := range []string{i18n.T("git.commit.changes"), "History"} {
		r.clickLabel(t, tab)
		r.settle(t)
		if got := buttonOf(t, r, name).Dx(); got != whole {
			t.Errorf("on %s the way back is %dpx, its whole name takes %d", tab, got, whole)
		}
		if got := r.glyph(t, i18n.T("git.commit.changes")).X; got != tabs {
			t.Errorf("on %s the tabs moved to %d from %d", tab, got, tabs)
		}
	}
}

func TestAHeaderButtonWithNoRoomForItsWordsKeepsItsIcon(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	i18n.SetCurrent(i18n.Locale("ru"))
	const width = 420
	for key, set := range map[string]func(*gitPanelInput){
		"git.sync.push":    func(in *gitPanelInput) { in.cur.Ahead, in.cur.Upstream = 2, "origin/main" },
		"git.sync.publish": func(in *gitPanelInput) { in.cur.Upstream = "" },
	} {
		t.Run(key, func(t *testing.T) {
			r, _, in := changesRig(t, width)
			in.back = longBackLabel
			set(in)
			r.settle(t)
			label := i18n.T(key, i18n.Args{"count": 2})
			b := buttonOf(t, r, label)
			if b.Dx() != int(ui.RowHeight) || b.Max.X > width-int(ui.Space(2)) {
				t.Errorf("%q is %v, want its icon alone inside the header", label, b)
			}
		})
	}
}

// A short author leaves its room to the subject.
func TestALogRowsSubjectReachesAShortAuthor(t *testing.T) {
	commit := backend.GitCommit{Subject: strings.Repeat("Keep the hover popup open ", 4), Author: "me"}
	r := newFrameRig(image.Pt(420, 32), func(gtx C, th *ui.Theme) {
		gtx.Constraints = layout.Exact(gtx.Constraints.Max)
		logRowText(gtx, th, commit, false)
	})
	r.settle(t)
	gap := r.glyph(t, "me").X - r.boundsOf(t, commit.Subject).Max.X
	if gap < 0 || gap > 2*int(ui.Space(2)) {
		t.Errorf("%dpx between the subject and its author:\n%s", gap, r.drawn())
	}
}

// A header button folded to its icon still says what it does: its words show
// on hover, over the reason it waits where it has one.
func TestAHeaderButtonFoldedToItsIconIsNamedOnHover(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	i18n.SetCurrent(i18n.Locale("ru"))
	const width = 420
	named := func(t *testing.T, r *frameRig, label, tip string) {
		t.Helper()
		b := buttonOf(t, r, label)
		if b.Dx() != int(ui.RowHeight) {
			t.Fatalf("%q is %v, not folded to its icon", label, b)
		}
		before := r.count(tip)
		r.hover(layout.FPt(b.Min.Add(b.Max).Div(2)))
		r.now = r.now.Add(time.Second)
		r.frames(2)
		if got := r.count(tip); got != before+1 {
			t.Errorf("no %q on hover over %q:\n%s", tip, label, r.drawn())
		}
	}
	two := i18n.Args{"count": 2}
	for name, c := range map[string]struct {
		set        func(*gitPanelInput)
		label, tip string
	}{
		"publish": {func(in *gitPanelInput) { in.cur.Upstream = "" }, i18n.T("git.sync.publish"), ""},
		"push":    {func(in *gitPanelInput) { in.cur.Ahead, in.cur.Upstream = 2, "origin/main" }, i18n.T("git.sync.push", two), ""},
		"pull":    {func(in *gitPanelInput) { in.cur.Behind, in.cur.Upstream = 2, "origin/main" }, i18n.T("git.sync.pull", two), ""},
		"diverged push": {func(in *gitPanelInput) { in.cur.Ahead, in.cur.Behind, in.cur.Upstream = 2, 2, "origin/main" },
			i18n.T("git.sync.push", two),
			i18n.T("git.sync.push", two) + "\n" + i18n.T("git.sync.pullFirst", i18n.Args{"upstream": "origin/main", "count": 2})},
	} {
		t.Run(name, func(t *testing.T) {
			r, _, in := changesRig(t, width)
			in.back = longBackLabel
			c.set(in)
			r.settle(t)
			named(t, r, c.label, cmp.Or(c.tip, c.label))
		})
	}
	t.Run("create pull request", func(t *testing.T) {
		r := newGitPRRig(t, image.Pt(width, 700))
		r.in.back = longBackLabel
		r.settle(t)
		label := i18n.T("git.pr.create")
		named(t, r.frameRig, label, label)
	})
}
