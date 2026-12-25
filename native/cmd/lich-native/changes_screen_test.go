package main

import (
	"image"
	"testing"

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
	r := newFrameRig(image.Pt(width, 700), nil)
	var root ui.Root
	client := (&gitWorkBackend{}).client(t)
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
	r.settle(t)
	if r.shows("Say why it shouts") || r.shows(i18n.T("diff.reviewSlots.notSent")) {
		t.Errorf("a comment that left the batch stays under its line:\n%s", r.drawn())
	}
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
