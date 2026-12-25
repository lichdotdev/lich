package main

import (
	"image"
	"testing"

	"gioui.org/io/input"

	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// smallControlsBeside counts the 24px controls on label's line.
func smallControlsBeside(t *testing.T, r *frameRig, label string) int {
	t.Helper()
	y := int(r.glyphAt(t, label).Y)
	found := map[image.Rectangle]bool{}
	for _, n := range r.nodes() {
		b := n.Desc.Bounds
		if n.Desc.Gestures&input.ClickGesture != 0 && b.Dx() == int(ui.IconActionSize) && b.Min.Y <= y && y < b.Max.Y {
			found[b] = true
		}
	}
	return len(found)
}

func TestReviewFileShowsItsActionsUnderThePointerOnly(t *testing.T) {
	_, r := diffRig(t, changedInput)
	counts := r.at(t, "+2")
	if got := smallControlsBeside(t, r, "a.go"); got != 0 {
		t.Errorf("%d actions on a file's header at rest, want none", got)
	}
	r.hover(r.at(t, "a.go"))
	r.frames(2)
	if got := smallControlsBeside(t, r, "a.go"); got != 2 {
		t.Errorf("%d actions under the pointer, want the paperclip and discard", got)
	}
	if got := r.at(t, "+2"); got != counts {
		t.Errorf("the line counts moved from %v to %v as the actions came", counts, got)
	}
	writeShot(t, r, "dock-file-hover.png")
}

func TestCommentBatchOpensOverItsBar(t *testing.T) {
	p, r := diffRig(t, changedInput)
	// On a file the diff does not show, so only the bar draws them: under
	// their lines they are TestACommentShowsUnderItsLineUntilSent's.
	p.comments.add("/repo", "b.go", "2", "Say why it shouts")
	p.comments.add("/repo", "b.go", "11", "One more line of it")
	p.invalidate()
	r.settle(t)
	send, count := r.at(t, i18n.T("diff.commentBatch.send")), i18n.T("diff.commentBatch.count", i18n.Args{"count": 2})
	if r.shows("Say why it shouts") {
		t.Error("the comments show before the bar is opened")
	}
	writeShot(t, r, "dock-batch-shut.png")

	r.clickLabel(t, count)
	r.settle(t)
	if !r.shows("Say why it shouts") {
		t.Fatalf("a click on the count did not open the comments:\n%s", r.drawn())
	}
	if got := r.at(t, i18n.T("diff.commentBatch.send")); got != send {
		t.Errorf("Send moved from %v to %v as the comments opened", send, got)
	}
	if got := smallControlsBeside(t, r, "Say why it shouts"); got != 0 {
		t.Errorf("%d controls on a comment at rest, want none", got)
	}
	r.hover(r.glyphAt(t, "Say why it shouts"))
	r.frames(2)
	if got := smallControlsBeside(t, r, "Say why it shouts"); got != 2 {
		t.Errorf("%d controls on a comment under the pointer, want its pencil and ×", got)
	}
	writeShot(t, r, "dock-batch-open.png")

	r.clickLabel(t, count)
	r.settle(t)
	if r.shows("Say why it shouts") {
		t.Error("a second click on the count left the comments open")
	}
}
