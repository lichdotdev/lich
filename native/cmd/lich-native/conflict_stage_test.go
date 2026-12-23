package main

import (
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/fonts"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// An open conflict has the whole screen; × and Esc both go back to Changes,
// and what was built is there when it is opened again.
func TestAnOpenConflictTakesTheScreenAndGivesItBack(t *testing.T) {
	leave := map[string]func(t *testing.T, r *frameRig){
		"the ×": func(t *testing.T, r *frameRig) {
			// The header's last button, in the screen's top right corner.
			r.click(t, r.smallestClickIn(t, image.Rect(r.size.X-40, 0, r.size.X, 48)))
		},
		"Esc": func(_ *testing.T, r *frameRig) {
			r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
		},
	}
	for name, leave := range leave {
		t.Run(name, func(t *testing.T) {
			resolver, err := newConflictResolver("f.txt", conflictFixture(), fonts.SystemMono, 13)
			if err != nil {
				t.Skipf("no editor font: %v", err)
			}
			u, r := gitFrames(t)
			review, err := newReviewPanel(u.client, &u.root, new(commentStore), fonts.SystemMono, 13, r.invalidate, func(ui.Toast) {})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(review.hidden)
			review.resolvers = map[string]*conflictResolver{"f.txt": resolver}
			review.resolving = "f.txt"
			u.git.review = review
			v := stageView{in: busySession()}
			v.in.git = backend.DiffStats{Branch: "main", Merging: "side", Files: 1, Conflicted: []string{"f.txt"}}
			r.draw = func(gtx C, th *ui.Theme) {
				u.theme = th
				u.root.Layout(gtx, func(gtx C) D {
					u.actGit(gtx, v)
					if u.gitShown(v) {
						u.layoutGit(gtx, v)
					}
					return D{Size: gtx.Constraints.Max}
				})
			}
			u.git.open = true
			r.frame()
			u.git.show(gitTabChanges)
			r.frame()
			r.frame()
			result := i18n.T("git.resolve.result")
			header := i18n.T("git.panel.history")
			if !r.shows(result) || r.shows(header) {
				t.Fatalf("the conflict does not have the screen:\n%s", r.drawn())
			}
			leave(t, r)
			r.frame()
			r.frame()
			if r.shows(result) || !r.shows(header) {
				t.Fatalf("Changes is not back:\n%s", r.drawn())
			}
			review.openResolver("f.txt")
			r.frame()
			r.frame()
			if !r.shows(result) || review.resolvers["f.txt"] != resolver {
				t.Fatalf("the conflict did not come back as it was:\n%s", r.drawn())
			}
		})
	}
}

// What a side is shows whole or not at all.
func TestAPaneTooNarrowForItsRoleLeavesItOut(t *testing.T) {
	const role = "this checkout"
	for _, c := range []struct {
		width int
		shown bool
	}{{400, true}, {110, false}} {
		r := newFrameRig(image.Pt(c.width, 60), func(gtx C, th *ui.Theme) {
			gtx.Constraints = layout.Constraints{Max: gtx.Constraints.Max}
			paneTitle(gtx, th, "fix/lsp", role, true, nil)
		})
		r.frame()
		if got := r.shows(role); got != c.shown {
			t.Errorf("width %d: role shown %v, want %v:\n%s", c.width, got, c.shown, r.drawn())
		}
	}
}

func TestTheTreeMarksTheFileTheDiffStandsIn(t *testing.T) {
	order := []string{"a", "b", "c"}
	for name, c := range map[string]struct {
		pos     layout.Position
		clicked string
		want    string
	}{
		"as it opens":                 {pos: layout.Position{BeforeEnd: true, Count: 2}, want: "a"},
		"scrolled":                    {pos: layout.Position{BeforeEnd: true, First: 1, Count: 2}, want: "b"},
		"a click the diff lifted":     {pos: layout.Position{BeforeEnd: true, First: 2, Count: 1}, clicked: "c", want: "c"},
		"a click at the diff's end":   {pos: layout.Position{First: 1, Count: 2}, clicked: "c", want: "c"},
		"a click scrolled away from":  {pos: layout.Position{BeforeEnd: true, Count: 2}, clicked: "c", want: "a"},
		"a click out of what is seen": {pos: layout.Position{First: 1, Count: 2}, clicked: "a", want: "b"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := markedFile(order, c.pos, c.clicked); got != c.want {
				t.Errorf("marked %q, want %q", got, c.want)
			}
		})
	}
}
