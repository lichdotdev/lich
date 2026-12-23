package main

import (
	"encoding/json"
	"image"
	"net/http"
	"sync"
	"testing"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// conversationRig is pull request 7 on screen in a window wide enough for the
// facts beside it; answer stands for the backend past the detail.
func conversationRig(t *testing.T, d backend.PRDetail, answer func(method string) (any, int)) (*pullsScreen, *frameRig) {
	t.Helper()
	d.Number, d.URL, d.State, d.Author = 7, "https://github.com/o/r/pull/7", "OPEN", "ana"
	d.Title, d.HeadRefName, d.BaseRefName = "Fix the thing", "fix", "main"
	stub := &rpcStub{answer: func(method string, _ []json.RawMessage) (any, int) {
		if method == "project.PullRequestDetail" {
			// Asked first, so a test can hold the detail back.
			answer(method)
			return d, http.StatusOK
		}
		return answer(method)
	}}
	r := newFrameRig(rigWindow, nil)
	client := stub.client(t)
	p := newPullsScreen(newPullsStore(t.Context(), client, newForgeStore(client, r.invalidate), r.invalidate), new(ui.Root))
	p.sessionsIn = func(string, string) []string { return nil }
	p.show(backend.Project{ID: "p", Path: "/repo"}, "main", 0)
	p.selected = 7
	r.draw = func(gtx C, th *ui.Theme) {
		p.root.Layout(gtx, func(gtx C) D {
			p.layout(gtx, th)
			return D{Size: gtx.Constraints.Max}
		})
	}
	return p, r
}

func TestTheDescriptionIsTheAuthorsFirstMessage(t *testing.T) {
	_, r := conversationRig(t, backend.PRDetail{}, func(method string) (any, int) {
		if method == "project.PullRequestConversation" {
			return talkFixture(), http.StatusOK
		}
		return nil, http.StatusOK
	})
	none := i18n.T("pulls.pullsOverview.noDescription")
	r.waitFor(t, "octo")
	for _, want := range []string{"ana", none, i18n.T("pulls.pullsConversation.commentOn")} {
		if !r.shows(want) {
			t.Fatalf("no %q in:\n%s", want, r.drawn())
		}
	}
	if opened, said := r.glyph(t, "ana"), r.glyph(t, "octo"); opened.Y >= said.Y {
		t.Errorf("the description's author stands at %v, under the first comment at %v", opened.Y, said.Y)
	}
}

// The description and the facts are on screen before the comments are, and the
// comments arriving, or failing, move neither.
func TestCommentsLoadOrFailUnderADescriptionThatStays(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			hold := make(chan struct{})
			_, r := conversationRig(t, backend.PRDetail{}, func(method string) (any, int) {
				if method != "project.PullRequestConversation" {
					return nil, http.StatusOK
				}
				<-hold
				if status != http.StatusOK {
					return "gh is not signed in to GitHub.", status
				}
				return talkFixture(), status
			})
			release := sync.OnceFunc(func() { close(hold) })
			t.Cleanup(release)
			// The skeleton pulses, so it never settles: frame until the message shows.
			for range maxSettleFrames {
				if r.frame(); r.shows("fix → main") {
					break
				}
			}
			author, fact := r.glyph(t, "ana"), r.glyph(t, "fix → main")
			release()
			if status == http.StatusOK {
				r.waitFor(t, "octo")
			} else {
				r.settle(t)
			}
			if got := r.glyph(t, "ana"); got != author {
				t.Errorf("the description moved from %v to %v", author, got)
			}
			if got := r.glyph(t, "fix → main"); got != fact {
				t.Errorf("the facts moved from %v to %v", fact, got)
			}
		})
	}
}

func TestAMergeRequestSaysNothingAfterItsDescription(t *testing.T) {
	p, r := conversationRig(t, backend.PRDetail{Body: "The body."}, func(method string) (any, int) {
		if method == "project.Forge" {
			return "gitlab", http.StatusOK
		}
		return nil, http.StatusOK
	})
	r.waitFor(t, "fix → main")
	r.settle(t)
	if p.view.forge != "gitlab" {
		t.Fatalf("forge = %q", p.view.forge)
	}
	if !r.shows(tabConversation.label()) || !r.shows("ana") {
		t.Fatalf("no Conversation tab with the description:\n%s", r.drawn())
	}
	if r.shows(i18n.T("pulls.pullsConversation.commentOn")) {
		t.Errorf("a comment box on a merge request:\n%s", r.drawn())
	}
}

func TestThePencilBringsTheEditorIntoView(t *testing.T) {
	p, r := conversationRig(t, backend.PRDetail{Body: "The body."}, func(method string) (any, int) {
		if method == "project.PullRequestConversation" {
			return talkFixture(), http.StatusOK
		}
		return nil, http.StatusOK
	})
	r.waitFor(t, "octo")
	p.view.panel.Position.First, p.view.panel.Position.BeforeEnd = 3, true
	r.settle(t)
	r.click(t, r.controlOf(t, "Fix the thing"))
	if !p.view.edit.editing(*p.store.detail("/repo", 7).val) {
		t.Fatal("the click missed the pencil")
	}
	if first := p.view.panel.Position.First; first != 0 {
		t.Errorf("the editor opened with the conversation scrolled to row %d", first)
	}
}

// narrowHeadIsland is a narrow island whole, its toolbar's inset included.
const narrowHeadIsland = 604

// Nothing under a narrow head moves when the pull request arrives, however
// many buttons it turns out to have.
func TestANarrowHeadKeepsTheContentWhereItLands(t *testing.T) {
	failing := backend.ChecksRollup{Total: 1, Failed: 1}
	for name, c := range map[string]struct {
		checks backend.ChecksRollup
		conv   *backend.PRConversation
	}{
		"two buttons":  {conv: &backend.PRConversation{}},
		"four buttons": {checks: failing, conv: talkFixture()},
	} {
		t.Run(name, func(t *testing.T) {
			hold := make(chan struct{})
			_, r := conversationRig(t, backend.PRDetail{Checks: c.checks}, func(method string) (any, int) {
				switch method {
				case "project.PullRequestDetail":
					<-hold
				case "project.PullRequestConversation":
					return c.conv, http.StatusOK
				}
				return nil, http.StatusOK
			})
			r.size = image.Pt(narrowHeadIsland, 700)
			release := sync.OnceFunc(func() { close(hold) })
			t.Cleanup(release)
			// The skeleton pulses, so it never settles: frame until its tabs show.
			for range maxSettleFrames {
				if r.frame(); r.shows(tabConversation.label()) {
					break
				}
			}
			skeleton := r.glyph(t, tabConversation.label()).Y
			release()
			r.waitFor(t, "fix → main")
			r.settle(t)
			if loaded := r.glyph(t, tabConversation.label()).Y; loaded != skeleton {
				t.Errorf("the tabs sit at y=%d while loading and y=%d loaded", skeleton, loaded)
			}
		})
	}
}
