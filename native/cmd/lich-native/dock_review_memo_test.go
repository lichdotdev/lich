package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// reviewRig is the Review on its own under a header with its actions, as the
// Changes screen holds it, over a checkout in, keeping the backend so a test
// can change the diff it answers.
func reviewRig(t *testing.T, in footerInput) (*reviewPanel, *frameRig, *sidebarBackend) {
	t.Helper()
	r := newFrameRig(rigWindow, nil)
	var root ui.Root
	f, client := newSidebarBackend(t)
	review, err := newReviewPanel(client, &root, new(commentStore), "monospace", 12, r.invalidate, func(ui.Toast) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(review.hidden)
	read := dockInput{sessionID: in.sessionID, checkout: in.path, git: in.git, isGit: in.isGit}
	r.draw = func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(dockHeaderHeight)))
					if !in.isGit || in.git.Files == 0 {
						return D{Size: gtx.Constraints.Max}
					}
					layout.E.Layout(gtx, func(gtx C) D { return review.layoutActions(gtx, th) })
					return D{Size: gtx.Constraints.Max}
				}),
				layout.Rigid(func(gtx C) D { return review.layoutStrip(gtx, th, read) }),
				layout.Flexed(1, func(gtx C) D {
					gtx.Constraints.Min = gtx.Constraints.Max
					if err := review.layoutBody(gtx, th, read); err != nil {
						t.Fatal(err)
					}
					return D{Size: gtx.Constraints.Max}
				}),
			)
		})
	}
	return review, r, f
}

func (f *sidebarBackend) setDiff(text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.diff = text
}

var repoInput = footerInput{path: "/repo", checkout: "/repo", isGit: true}

// A feed left polling outlives its server, and the port it asks goes to a
// later test's fake, which refuses the call.
func TestTheReviewRigStopsReadingTheDiffWithItsTest(t *testing.T) {
	var p *reviewPanel
	t.Run("rig", func(t *testing.T) { p, _ = diffRig(t, repoInput) })
	if p.feed.stop != nil {
		t.Error("the diff is still polled after the rig's test ended")
	}
}

// The review body replays while nothing changes; a diff read off the UI
// goroutine meanwhile still reaches the screen.
func TestReviewDrawsADiffThatArrivesWhileItsBodyReplays(t *testing.T) {
	p, r, f := reviewRig(t, repoInput)
	r.waitFor(t, i18n.T("diff.reviewPanel.noChanges"))
	r.frames(3)
	f.setDiff(twoHunks)
	p.feed.refresh()
	r.waitFor(t, "a.go")
}

func diffRig(t *testing.T, in footerInput) (*reviewPanel, *frameRig) {
	t.Helper()
	p, r, f := reviewRig(t, in)
	f.setDiff(twoHunks)
	r.waitFor(t, "a.go")
	r.frames(3)
	return p, r
}

func TestReviewCardTakesAClickAfterReplayedFrames(t *testing.T) {
	p, r := diffRig(t, repoInput)
	open := p.cards["a.go"].open
	r.clickLabel(t, "a.go")
	if p.cards["a.go"].open == open {
		t.Fatal("a click on a replayed card's title did not fold it")
	}
}

func TestReviewCardSeesAHoverAfterReplayedFrames(t *testing.T) {
	p, r := diffRig(t, repoInput)
	r.hover(r.at(t, "a.go"))
	if !p.cards["a.go"].toggle.Hovered() {
		t.Fatal("the pointer is on a replayed card's title, which does not see it hovered")
	}
}

// The commit button's tooltip waits out a delay: the frame it asked for
// comes while the body replays, and the tooltip shows.
func TestReviewTooltipShowsAfterItsDelayWhileTheBodyReplays(t *testing.T) {
	in := repoInput
	in.git = backend.DiffStats{Files: 1, Merging: "side", Conflicted: []string{"a.go"}}
	_, r := diffRig(t, in)
	blocked := i18n.T("git.merge.commitBlocked")
	r.hover(r.at(t, i18n.T("git.merge.commit")))
	for end := r.now.Add(time.Second); r.now.Before(end) && !r.shows(blocked); {
		r.now = r.now.Add(frameStep)
		r.frame()
	}
	if !r.shows(blocked) {
		t.Fatalf("the commit button's tooltip never showed:\n%s", r.drawn())
	}
}

// A file picked in the list is shown, whatever "collapse all" or an open
// resolver would have kept over it.
func TestAPickedFileShowsItsCard(t *testing.T) {
	p, r, _ := reviewRig(t, changedInput)
	r.settle(t)
	card := &fileCard{}
	p.cards, p.order = map[string]*fileCard{"b": card}, []string{"b"}
	p.bulkOpen, p.bulk = false, p.bulk+1
	p.resolving = "a"
	p.reveal("b")
	if p.resolving != "" {
		t.Error("the resolver of another file stays over the picked one")
	}
	if !card.open || card.bulkSeen != p.bulk {
		t.Error("collapse all shuts the picked card again")
	}
	p.resolving = "b"
	p.reveal("b")
	if p.resolving != "b" {
		t.Error("picking the file being resolved left its resolver")
	}
}
