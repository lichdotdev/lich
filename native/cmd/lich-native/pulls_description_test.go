package main

import (
	"cmp"
	"encoding/json"
	"image"
	"net/http"
	"strings"
	"sync"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// conversationRig is pull request 7 on screen in a window wide enough for the
// facts beside it; answer stands for the backend past the detail.
func conversationRig(t *testing.T, d backend.PRDetail, answer func(method string) (any, int)) (*pullsScreen, *frameRig) {
	t.Helper()
	d.Number, d.URL, d.State, d.Author = 7, "https://github.com/o/r/pull/7", "OPEN", cmp.Or(d.Author, "ana")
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

// longTalk stands for the backend of a conversation taller than the window.
func longTalk(method string) (any, int) {
	if method != "project.PullRequestConversation" {
		return nil, http.StatusOK
	}
	conv := talkFixture()
	for range 40 {
		conv.Comments = append(conv.Comments, conv.Comments[0])
	}
	return conv, http.StatusOK
}

func TestThePencilBringsTheEditorIntoView(t *testing.T) {
	p, r := conversationRig(t, backend.PRDetail{Body: "The body."}, longTalk)
	// Facts on top, so the description has a row over it to be scrolled past.
	r.size = image.Pt(narrowHeadIsland, 700)
	r.waitFor(t, "octo")
	p.view.panel.Position.First, p.view.panel.Position.BeforeEnd = 3, true
	r.settle(t)
	if p.view.panel.Position.First == 0 {
		t.Fatal("the conversation is not scrolled")
	}
	r.click(t, r.controlOf(t, "Fix the thing"))
	if !p.view.edit.editing(*p.store.detail("/repo", 7).val) {
		t.Fatal("the click missed the pencil")
	}
	if at := p.view.panel.Position; at.First != 0 || at.Offset != 0 {
		t.Errorf("the editor opened scrolled to row %d, %dpx in", at.First, at.Offset)
	}
}

func TestTheWheelKeepsTheDescriptionEditorInHand(t *testing.T) {
	p, r := conversationRig(t, backend.PRDetail{Body: "The body."}, longTalk)
	r.waitFor(t, "octo")
	r.click(t, r.controlOf(t, "Fix the thing"))
	r.router.Queue(key.Event{Name: key.NameReturn, State: key.Press})
	r.frames(3)
	at := r.glyph(t, "ana").Add(image.Pt(0, 100))
	r.hover(f32.Pt(float32(at.X), float32(at.Y)))
	for range 6 {
		r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(float32(at.X), float32(at.Y)), Scroll: f32.Pt(0, 200)})
		r.frames(2)
	}
	end := p.view.edit.body.Len()
	r.router.Queue(key.EditEvent{Range: key.Range{Start: end, End: end}, Text: " Typed."})
	r.frames(2)
	if got := p.view.edit.body.Text(); got != "The body. Typed." {
		t.Errorf("after the wheel the description is %q", got)
	}
}

func TestABotIsNamedWithoutItsAppPrefix(t *testing.T) {
	const login = "app/dependabot"
	p, r := conversationRig(t, backend.PRDetail{Author: login}, func(method string) (any, int) {
		switch method {
		case "project.ListPullRequests":
			return []backend.PRSummary{{Number: 7, Title: "Bump a thing", State: "OPEN", Author: login}}, http.StatusOK
		case "project.PullRequestConversation":
			return talkFixture(), http.StatusOK
		}
		return nil, http.StatusOK
	})
	named := func(where string) {
		t.Helper()
		if strings.Contains(r.drawn(), "app/") {
			t.Errorf("%s names the bot with its prefix:\n%s", where, r.drawn())
		}
	}
	p.selected = 0
	r.waitFor(t, "dependabot")
	named("the list")
	p.selected = 7
	r.waitFor(t, "octo")
	named("the description")
	at := r.glyph(t, "fix → main")
	r.hover(f32.Pt(float32(at.X), float32(at.Y)))
	r.frames(2)
	if by := i18n.T("pulls.pullsOverview.openedBy", i18n.Args{"author": "dependabot"}); !r.shows(by) {
		t.Errorf("no %q over the branches:\n%s", by, r.drawn())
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
