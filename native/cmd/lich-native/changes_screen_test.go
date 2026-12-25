package main

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// narrowGitIsland is Changes' island in a 900 wide window.
const narrowGitIsland = 610

// changesRig is the whole of Changes, width wide, over the fake repository,
// its Review included; in is what the next frame reads.
func changesRig(t *testing.T, width int) (*frameRig, *gitPanel, *gitPanelInput) {
	t.Helper()
	return changesRigOf(t, &gitWorkBackend{}, width)
}

func changesRigOf(t *testing.T, b *gitWorkBackend, width int) (*frameRig, *gitPanel, *gitPanelInput) {
	t.Helper()
	r := newFrameRig(image.Pt(width, 700), nil)
	var root ui.Root
	client := b.client(t)
	g := newGitPanel(t.Context(), client, &root, r.invalidate, func(ui.Toast) {}, "monospace", 12)
	review, err := newReviewPanel(client, &root, new(commentStore), "monospace", 12, r.invalidate, func(ui.Toast) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(review.hidden)
	g.review = review
	cur := backend.DiffStats{Files: 2, Added: 10, Head: "aaaaaaaaaaaa", Branch: "main"}
	in := &gitPanelInput{path: "/repo", cur: cur, review: dockInput{checkout: "/repo", git: cur, isGit: true}}
	r.draw = func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			g.layout(gtx, th, *in)
			return D{Size: gtx.Constraints.Max}
		})
	}
	r.waitFor(t, "b.go")
	return r, g, in
}

func TestAModifiedFileSaysNoStateAndANewOneDoes(t *testing.T) {
	r, _, _ := changesRig(t, 1200)
	if !r.shows(i18n.T("git.commit.newFile")) {
		t.Errorf("the untracked file is not said to be new:\n%s", r.drawn())
	}
	for _, letter := range []string{"M", "U", "-0"} {
		if r.shows(letter) {
			t.Errorf("%q is still said:\n%s", letter, r.drawn())
		}
	}
}

func TestACommentShowsUnderItsLineUntilSent(t *testing.T) {
	r, g, _ := changesRig(t, 1200)
	review := g.review.(*reviewPanel)
	r.waitFor(t, "a.go")
	r.settle(t)
	review.comments.add("/repo", "a.go", "1", "Say why it shouts")
	review.invalidate()
	r.waitFor(t, i18n.T("diff.reviewSlots.notSent"))
	if !r.shows("Say why it shouts") {
		t.Fatalf("the comment is not under its line:\n%s", r.drawn())
	}
	r.clickLabel(t, i18n.T("diff.commentBatch.clear"))
	// The diff drops the block once its code is highlighted again, off the
	// frame, and looks for that a poll later: still frames can come before it.
	r.until(t, "the comment to leave its line with its batch", func() bool {
		r.now = r.now.Add(time.Second)
		return !r.shows("Say why it shouts") && !r.shows(i18n.T("diff.reviewSlots.notSent"))
	})
}

func TestAMergeTakesTheCommitCardAndKeepsItsMessage(t *testing.T) {
	r, g, in := changesRig(t, 1200)
	g.form.message.SetText("fix: typed before the merge")
	r.settle(t)
	in.review.git.Merging = "side"
	r.settle(t)
	if r.shows("Commit 1 file") {
		t.Errorf("the commit card stays during a merge:\n%s", r.drawn())
	}
	if !r.shows(i18n.T("git.merge.commit")) {
		t.Fatalf("a merge offers no Commit merge:\n%s", r.drawn())
	}
	in.review.git.Merging = ""
	r.settle(t)
	if !r.shows("Commit 1 file") || g.form.message.Text() != "fix: typed before the merge" {
		t.Errorf("the message was lost, %q:\n%s", g.form.message.Text(), r.drawn())
	}
}

func TestANarrowIslandHoldsTheFilesOrTheirDiffs(t *testing.T) {
	r, g, _ := changesRig(t, narrowGitIsland)
	back := i18n.T("git.commit.files")
	if !r.shows("Commit 1 file") || r.shows("main") {
		t.Fatalf("want the files and their commit, and no branch:\n%s", r.drawn())
	}
	r.click(t, gitLeftGlyph(t, r, "b.go"))
	r.settle(t)
	if r.shows("Commit 1 file") || !r.shows(back) {
		t.Fatalf("a file picked leaves the list on screen:\n%s", r.drawn())
	}
	r.clickLabel(t, back)
	r.settle(t)
	if g.diffOpen || !r.shows("Commit 1 file") {
		t.Errorf("the way back did not bring the files:\n%s", r.drawn())
	}
}

// twoLongFiles is a diff whose second file starts below the fold.
func twoLongFiles() string { return longFiles("a.go", "pkg/b.go") }

func longFiles(names ...string) string {
	var s string
	for _, name := range names {
		s += "diff --git a/" + name + " b/" + name + "\n--- a/" + name + "\n+++ b/" + name + "\n@@ -1,60 +1,60 @@\n" +
			strings.Repeat("-x\n", 60) + strings.Repeat("+y\n", 60)
	}
	return s
}

func TestAFilePickedOnANarrowIslandOpensItsDiff(t *testing.T) {
	r, g, _ := changesRigOf(t, &gitWorkBackend{diff: twoLongFiles()}, narrowGitIsland)
	review := g.review.(*reviewPanel)
	r.click(t, gitLeftGlyph(t, r, "b.go"))
	r.until(t, "the diffs", func() bool { return len(review.order) == 2 })
	r.settle(t)
	if at := review.list.Position.First; at != 1 {
		t.Errorf("the diffs open on file %d, want the second one, picked:\n%s", at, r.drawn())
	}
}

func TestAFilePickedIsForgottenWhenTheProjectChanges(t *testing.T) {
	r, g, in := changesRigOf(t, &gitWorkBackend{diff: twoLongFiles()}, narrowGitIsland)
	review := g.review.(*reviewPanel)
	r.queueClick(gitLeftGlyph(t, r, "b.go"))
	r.frame()
	// Wide, so the other project's diffs load with no second pick.
	in.path, in.review.checkout, r.size.X = "/other", "/other", 1200
	r.until(t, "the diffs", func() bool { return len(review.order) == 2 })
	r.settle(t)
	if at := review.list.Position.First; at != 0 {
		t.Errorf("the other project's diffs jumped to file %d:\n%s", at, r.drawn())
	}
}

func TestAFilePickedAfterAnotherProjectsDiffsOpensItsDiff(t *testing.T) {
	b := &gitWorkBackend{diff: twoLongFiles(), otherDiff: longFiles("0.go", "a.go", "pkg/b.go")}
	r, g, in := changesRigOf(t, b, narrowGitIsland)
	review := g.review.(*reviewPanel)
	loaded := func(checkout string) func() bool {
		return func() bool { return review.cardsFor == checkout && len(review.order) > 1 }
	}
	r.click(t, gitLeftGlyph(t, r, "a.go"))
	r.until(t, "the diffs", loaded("/repo"))
	r.settle(t)
	in.path, in.review.checkout = "/other", "/other"
	r.settle(t)
	r.waitFor(t, "b.go")
	r.click(t, gitLeftGlyph(t, r, "b.go"))
	r.until(t, "the other diffs", loaded("/other"))
	r.settle(t)
	if at := review.list.Position.First; at != 2 {
		t.Errorf("the diffs open on file %d, want the third one, picked:\n%s", at, r.drawn())
	}
}

// painted is whether any pixel of img within area is c.
func painted(img *image.RGBA, area image.Rectangle, c color.NRGBA) bool {
	near := func(a, b uint8) bool { return max(a, b)-min(a, b) <= 2 }
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if p := img.RGBAAt(x, y); near(p.R, c.R) && near(p.G, c.G) && near(p.B, c.B) {
				return true
			}
		}
	}
	return false
}

func TestTheBoxOfAllFilesWearsADashWhenOnlySomeAreChecked(t *testing.T) {
	r, _, _ := changesRig(t, 1200)
	r.settle(t)
	at := gitBoxLeftOf(t, r, "All files", ui.Space(4))
	mid := image.Pt(int(at.X), int(at.Y))
	img := renderRig(t, r)
	pixel := func(p image.Point) image.Rectangle { return image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))} }
	if !painted(img, pixel(mid), r.theme.PrimaryForeground) || !painted(img, pixel(mid.Sub(image.Pt(0, 5))), r.theme.Primary) {
		t.Errorf("no dash on a filled box: %v at %v", img.RGBAAt(mid.X, mid.Y), mid)
	}
}

func TestAnOpenDiffTakesTheConflictColorsWhenItsFileGoesIntoConflict(t *testing.T) {
	// A renamed file offers no revert, so only its conflict rebuilds the view.
	diff := "diff --git a/old.go b/a.go\nsimilarity index 50%\nrename from old.go\nrename to a.go\n--- a/old.go\n+++ b/a.go\n@@ -1 +1,5 @@\n-x\n+<<<<<<< HEAD\n+y\n+=======\n+z\n+>>>>>>> side\n"
	r, _, in := changesRigOf(t, &gitWorkBackend{diff: diff}, 1200)
	r.waitFor(t, "a.go")
	r.settle(t)
	amber := r.theme.On(r.theme.Background).ConflictFill(ui.ConflictShare)
	whole := image.Rectangle{Max: r.size}
	if painted(renderRig(t, r), whole, amber) {
		t.Fatal("a file in no conflict already wears the conflict color")
	}
	in.review.git.Conflicted = []string{"a.go"}
	r.settle(t)
	if !painted(renderRig(t, r), whole, amber) {
		t.Errorf("the open diff did not take the conflict color %v:\n%s", amber, r.drawn())
	}
}
