package main

import (
	"encoding/json"
	"github.com/lichdotdev/lich/api"
	"image"
	"net/http"
	"sync"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const pullsDiff = "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1,1 +1,1 @@\n-old\n+new\n" +
	"diff --git a/b.go b/b.go\n--- a/b.go\n+++ b/b.go\n@@ -1,1 +1,1 @@\n-old\n+new\n"

// pullsFrames is the Pulls screen on pull request 7 of /repo, framed the way
// the window frames it: its dialogs first, then the screen and its actions.
func pullsFrames(t *testing.T) (*window, *frameRig) {
	t.Helper()
	return pullsFramesHeld(t, nil)
}

// pullsFramesHeld is pullsFrames whose pull request detail answers only once
// hold is closed; nil answers at once.
func pullsFramesHeld(t *testing.T, hold chan struct{}) (*window, *frameRig) {
	t.Helper()
	r := newFrameRig(rigWindow, nil)
	conv := talkFixture()
	stub := &rpcStub{answer: func(method string, _ []json.RawMessage) (any, int) {
		switch method {
		case "project.ListPullRequests":
			return []backend.PRSummary{{Number: 7, Title: "Fix the thing", State: "OPEN"}, {Number: 8, Title: "Draft work", State: "OPEN", IsDraft: true}}, http.StatusOK
		case "project.PullRequestDetail":
			if hold != nil {
				<-hold
			}
			return backend.PRDetail{Number: 7, URL: "https://github.com/o/r/pull/7", Title: "Fix the thing", Body: "The body.", State: "OPEN", HeadRefName: "fix", BaseRefName: "main"}, http.StatusOK
		case "project.PullRequestConversation":
			return conv, http.StatusOK
		case "project.PullRequestDiff":
			return pullsDiff, http.StatusOK
		}
		return nil, http.StatusOK
	}}
	client := stub.client(t)
	u := &window{ctx: t.Context(), client: client, model: newModel(client, r.invalidate)}
	u.pulls = newPullsScreen(newPullsStore(t.Context(), client, newForgeStore(client, r.invalidate), r.invalidate), &u.root)
	u.pulls.sessionsIn = func(string, string) []string { return nil }
	u.pulls.files = filesInput{
		injector: func(string) func(string) bool { return func(string) bool { return false } },
		submitter: func(string) func(api.RequestOptions, func(error)) bool {
			return func(api.RequestOptions, func(error)) bool { return false }
		},
	}
	files, err := newReviewPanel(client, &u.root, new(commentStore), "monospace", 12, r.invalidate, func(ui.Toast) {})
	if err != nil {
		t.Fatal(err)
	}
	u.pulls.view.files = files
	u.pulls.view.files.pr = &prFiles{ticks: map[string]*ui.Bool{}}
	u.pulls.show(backend.Project{ID: "p", Path: "/repo"}, "main", 0)
	r.draw = func(gtx C, th *ui.Theme) {
		u.theme = th
		u.root.Layout(gtx, func(gtx C) D {
			u.layoutSubmitDialog(gtx, th)
			u.layoutMergeDialog(gtx, th)
			u.layoutDeleteCommentDialog(gtx, th)
			u.applyPulls(u.pulls.layout(gtx, th))
			return D{Size: gtx.Constraints.Max}
		})
	}
	return u, r
}

// onePane is a window too narrow for the list and the pull request at once.
var onePane = image.Pt(800, 800)

// pullsDetailShown opens pull request 7 from the list and waits for its
// conversation.
func pullsDetailShown(t *testing.T) (*window, *frameRig) {
	t.Helper()
	u, r := pullsFrames(t)
	r.waitFor(t, "Fix the thing")
	r.clickLabel(t, "Fix the thing")
	r.waitFor(t, "fix → main")
	return u, r
}

// pullsDetailUnderDialog is pullsDetailShown on a tab with no buttons of its
// own: the rig reads a dialog's buttons and the page's under it as one row.
func pullsDetailUnderDialog(t *testing.T) (*window, *frameRig) {
	t.Helper()
	u, r := pullsDetailShown(t)
	u.pulls.view.tabs.Selected = int(tabCommits)
	return u, r
}

func TestPullsSubmitCancelClosesInTheFrameAfterTheClick(t *testing.T) {
	u, r := pullsDetailUnderDialog(t)
	u.pulls.view.submit.verdict = "approve"
	r.clickLabel(t, i18n.T("common.action.cancel"))
	if u.pulls.view.submit.verdict != "" {
		t.Fatal("the click missed Cancel")
	}
}

func TestPullsMergeCancelClosesInTheFrameAfterTheClick(t *testing.T) {
	u, r := pullsDetailUnderDialog(t)
	u.pulls.view.mergeEdit.show("squash", false, *u.pulls.store.detail("/repo", 7).val)
	r.clickLabel(t, i18n.T("common.action.cancel"))
	if u.pulls.view.mergeEdit.open {
		t.Fatal("the click missed Cancel")
	}
}

// openPullsTab opens the detail's tab named label and waits for want.
func openPullsTab(t *testing.T, r *frameRig, label, want string) {
	t.Helper()
	r.pressLabel(t, label)
	r.waitFor(t, want)
}

func TestPullsResolvedThreadsUnfoldInTheFrameThatTookTheClick(t *testing.T) {
	u, r := pullsDetailShown(t)
	resolved := i18n.T("pulls.pullsConversation.resolved", i18n.Args{"count": 1})
	openPullsTab(t, r, tabConversation.label(), resolved)
	r.clickLabel(t, resolved)
	if !u.pulls.view.talk.showResolved.Value {
		t.Fatal("the click missed the resolved threads")
	}
}

func TestPullsPendingCommentDiscardsInTheFrameThatTookTheClick(t *testing.T) {
	u, r := pullsDetailShown(t)
	pending := u.pulls.view.pendingOf("https://github.com/o/r/pull/7")
	pending.add("a.go", "3-5", "Rename this.")
	discard := i18n.T("pulls.pullsConversation.discard")
	openPullsTab(t, r, tabConversation.label(), discard)
	r.clickLabel(t, discard)
	if len(pending.snapshot()) != 0 {
		t.Fatal("the click missed Discard")
	}
}

func TestPullsPendingCommentDiscardsFromUnderItsLineInFiles(t *testing.T) {
	u, r := pullsDetailShown(t)
	pending := u.pulls.view.pendingOf("https://github.com/o/r/pull/7")
	pending.add("a.go", "1", "Rename this.")
	discard := i18n.T("pulls.pullsConversation.discard")
	openPullsTab(t, r, tabFiles.label(), discard)
	r.clickLabel(t, discard)
	if len(pending.snapshot()) != 0 {
		t.Fatal("the click missed Discard")
	}
}

func TestPullsPendingCommentEditsFromUnderItsLineInFiles(t *testing.T) {
	u, r := pullsDetailShown(t)
	pending := u.pulls.view.pendingOf("https://github.com/o/r/pull/7")
	pending.add("a.go", "1", "Rename this.")
	edit := i18n.T("pulls.pullsConversation.edit")
	openPullsTab(t, r, tabFiles.label(), edit)
	r.clickLabel(t, edit)
	box := &u.pulls.view.talk.pendingEdit
	if !box.open || box.editor.Text() != "Rename this." {
		t.Fatalf("Edit left the box open=%v holding %q", box.open, box.editor.Text())
	}
	box.editor.SetText("Rename it.")
	r.clickLabel(t, i18n.T("pulls.pullsConversation.save"))
	if got := pending.snapshot(); len(got) != 1 || got[0].Body != "Rename it." {
		t.Fatalf("Save left %+v", got)
	}
}

func TestPullsOwnPullRequestReadsTheConversation(t *testing.T) {
	u, r := pullsDetailShown(t)
	openPullsTab(t, r, tabConversation.label(), i18n.T("pulls.reviewThread.reply"))
	p := u.pulls
	d := *p.store.detail("/repo", 7).val
	if p.view.ownPR(p, d) {
		t.Fatal("someone else's pull request read as the account's own")
	}
	p.store.conversation("/repo", 7).val.ViewerDidAuthor = true
	if !p.view.ownPR(p, d) {
		t.Fatal("the account's own pull request read as someone else's")
	}
}

func TestPullsReplyCancelClosesTheBoxInTheFrameThatTookTheClick(t *testing.T) {
	u, r := pullsDetailShown(t)
	reply := i18n.T("pulls.reviewThread.reply")
	openPullsTab(t, r, tabConversation.label(), reply)
	r.clickLabel(t, reply)
	r.clickLabel(t, i18n.T("common.action.cancel"))
	if u.pulls.view.talk.replying["T1"] {
		t.Fatal("the click missed Cancel")
	}
}

func TestPullsCommentEditTakesTheThreadsButtonsUntilCancel(t *testing.T) {
	u, r := pullsDetailShown(t)
	reply := i18n.T("pulls.reviewThread.reply")
	openPullsTab(t, r, tabConversation.label(), reply)
	conv := talkFixture()
	target := threadTarget(conv.Threads[0], conv.Threads[0].Comments[0])
	u.pulls.view.talk.startEdit(target)
	r.waitFor(t, i18n.T("pulls.reviewThread.save"))
	if got := u.pulls.view.talk.editorOf(target.key()).Text(); got != "Why not cap this?" {
		t.Errorf("edit box = %q, want the comment as it stands", got)
	}
	if r.shows(reply) {
		t.Error("Reply stayed under the comment being edited")
	}
	r.clickLabel(t, i18n.T("common.action.cancel"))
	if u.pulls.view.talk.editing[target.key()] {
		t.Fatal("the click missed Cancel")
	}
	r.waitFor(t, reply)
}

func TestPullsDeleteDialogWarnsTheThreadGoesAndCancelCloses(t *testing.T) {
	u, r := pullsDetailUnderDialog(t)
	conv := talkFixture()
	target := threadTarget(conv.Threads[0], conv.Threads[0].Comments[0])
	u.pulls.view.talk.deleting = &target
	r.waitFor(t, i18n.T("pulls.reviewThread.deleteLast"))
	r.clickLabel(t, i18n.T("common.action.cancel"))
	if u.pulls.view.talk.deleting != nil {
		t.Fatal("the click missed Cancel")
	}
}

func TestPullsPencilEditsTitleAndDescriptionAndCancelClosesBoth(t *testing.T) {
	u, r := pullsDetailShown(t)
	r.click(t, r.controlOf(t, "Fix the thing"))
	s := &u.pulls.view.edit
	if got := s.title.Text(); got != "Fix the thing" {
		t.Errorf("title field = %q, want the title as it stands", got)
	}
	if got := s.body.Text(); got != "The body." {
		t.Errorf("description field = %q, want the description as it stands", got)
	}
	if !r.shows(i18n.T("pulls.pullsOverview.save")) {
		t.Fatalf("no Save in the header:\n%s", r.drawn())
	}
	r.clickLabel(t, i18n.T("common.action.cancel"))
	if s.url != "" {
		t.Fatal("the click missed Cancel")
	}
}

func TestPullsEditEnterGoesToTheDescriptionAndEscapeStays(t *testing.T) {
	u, r := pullsDetailShown(t)
	r.click(t, r.controlOf(t, "Fix the thing"))
	s := &u.pulls.view.edit
	press := func(name key.Name) {
		r.router.Queue(key.Event{Name: name, State: key.Press}, key.Event{Name: name, State: key.Release})
		r.frame()
		r.frame()
	}
	press(key.NameReturn)
	if !r.router.Source().Focused(&s.body) {
		t.Fatal("Enter in the title left the description unfocused")
	}
	press(key.NameEscape)
	if s.url == "" || u.pulls.selected != 7 {
		t.Fatal("Escape closed the edit or left the pull request")
	}
}

// The skeleton's title row and tab strip take the loaded ones' height, so
// the tabs do not move down when the pull request arrives.
func TestPullsDetailSkeletonKeepsTheTabsWhereTheyLand(t *testing.T) {
	hold := make(chan struct{})
	_, r := pullsFramesHeld(t, hold)
	r.size = onePane
	// The stub's server waits on its handlers when the test ends.
	release := sync.OnceFunc(func() { close(hold) })
	t.Cleanup(release)
	r.waitFor(t, "Fix the thing")
	r.queueClick(r.at(t, "Fix the thing"))
	conversation := tabConversation.label()
	// The skeleton pulses, so it never settles: frame until its tabs show.
	for range maxSettleFrames {
		if r.frame(); r.shows(conversation) {
			break
		}
	}
	skeleton := r.at(t, conversation)
	release()
	r.waitFor(t, "fix → main")
	// Only the height: the tabs' widths follow counts the skeleton cannot know.
	if loaded := r.at(t, conversation); loaded.Y != skeleton.Y {
		t.Errorf("the Conversation tab sits at y=%v in the skeleton and y=%v loaded", skeleton.Y, loaded.Y)
	}
}

func TestPullsViewedTickCountsInTheFrameThatTookTheClick(t *testing.T) {
	u, r := pullsDetailShown(t)
	viewed := i18n.T("diff.fileDiff.viewed")
	openPullsTab(t, r, tabFiles.label(), viewed)
	var label image.Point
	for _, n := range r.nodes() {
		if n.Desc.Label == viewed {
			label = n.Desc.Bounds.Min
			break
		}
	}
	r.click(t, r.smallestClickIn(t, image.Rect(label.X-40, label.Y-12, label.X+8, label.Y+30)))
	if len(u.pulls.view.files.pr.viewed.files) != 1 {
		t.Fatal("the click missed the tick")
	}
}

// In a narrow window the list shows alone, a row opens its pull request, and
// the head's back button returns to the list with the cursor on that row.
func TestPullsBackReturnsToTheIndexOnTheRowItLeft(t *testing.T) {
	u, r := pullsFrames(t)
	r.size = onePane
	r.waitFor(t, "Fix the thing")
	r.clickLabel(t, "Fix the thing")
	r.waitFor(t, "fix → main")
	if u.pulls.selected != 7 {
		t.Fatalf("the click on the row opened #%d", u.pulls.selected)
	}
	r.click(t, f32.Pt(24, 24)) // an icon alone, at the island's corner
	if u.pulls.selected != 0 || u.pulls.cursor != 7 {
		t.Fatalf("back left #%d open, cursor on #%d", u.pulls.selected, u.pulls.cursor)
	}
}

// In a narrow window j moves the list's cursor, Enter opens its row and Escape
// on the pull request goes back with the cursor where it was. Enter waits for
// the pull request to arrive: its skeleton animates until it does.
func TestPullsKeysWalkTheIndexAndEscapeGoesBack(t *testing.T) {
	u, r := pullsFrames(t)
	r.size = onePane
	r.waitFor(t, "Fix the thing")
	press := func(name key.Name) {
		r.router.Queue(key.Event{Name: name, State: key.Press})
		r.settle(t)
	}
	if u.pulls.keyed {
		t.Fatal("the cursor's row is filled before any key moved it")
	}
	press("J")
	if u.pulls.cursor != 8 || !u.pulls.keyed {
		t.Fatalf("j left the cursor on #%d, keyed %v", u.pulls.cursor, u.pulls.keyed)
	}
	r.router.Queue(key.Event{Name: key.NameReturn, State: key.Press})
	r.waitFor(t, "fix → main")
	if u.pulls.selected != 8 {
		t.Fatalf("Enter opened #%d", u.pulls.selected)
	}
	press(key.NameEscape)
	if u.pulls.selected != 0 || u.pulls.cursor != 8 {
		t.Fatalf("Escape left #%d open, cursor on #%d", u.pulls.selected, u.pulls.cursor)
	}
}

// Wide enough for both, the screen opens on the first of the list beside it,
// with no way back to draw; filtering never closes the pull request being
// read, and Escape leaves the screen.
func TestPullsReadsOneBesideTheListAndEscapeLeaves(t *testing.T) {
	u, r := pullsFrames(t)
	r.waitFor(t, "fix → main")
	if u.pulls.selected != 7 || !r.shows("Draft work") {
		t.Fatalf("opened on #%d without the list beside it:\n%s", u.pulls.selected, r.drawn())
	}
	if r.shows(i18n.T("pulls.pullsNav.back")) {
		t.Error("a way back with the list in sight")
	}
	// The field's own × is inside it, not a button beside Open.
	r.allowMixed = true
	u.pulls.query.SetText("draft")
	r.settle(t)
	if u.pulls.selected != 7 {
		t.Errorf("the filter left #%d in view", u.pulls.selected)
	}
	u.pulls.openPR(8)
	u.pulls.hide()
	u.pulls.selected = 0
	u.pulls.show(u.pulls.project, "main", 0)
	r.settle(t)
	if u.pulls.selected != 7 {
		t.Errorf("reopened on #%d, want the one last drawn", u.pulls.selected)
	}
	r.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	r.frames(2)
	if u.pulls.open {
		t.Error("Escape left the screen up")
	}
}

// A held Escape closes one thing (native/DESIGN.md): its repeats neither leave
// the screen after the log, nor reach the chat under it.
func TestPullsHeldEscapeClosesOneThing(t *testing.T) {
	u, r := pullsFrames(t)
	r.theme.Overlays = new(ui.OverlayCount)
	r.waitFor(t, "fix → main")
	u.pulls.view.log.show("https://github.com/o/r/actions/runs/1/job/2")
	press := key.Event{Name: key.NameEscape, State: key.Press}
	r.router.Queue(press, press, press)
	r.frame()
	r.frame()
	if !u.pulls.open || u.pulls.view.log.url != "" {
		t.Errorf("held Escape left the screen open=%v, log %q", u.pulls.open, u.pulls.view.log.url)
	}
}

// pullsFilesShown is the Files tab of pull request 7 in a window width wide.
func pullsFilesShown(t *testing.T, width int) (*window, *frameRig) {
	t.Helper()
	u, r := pullsFrames(t)
	r.size.X = width
	r.waitFor(t, "fix → main")
	openPullsTab(t, r, tabFiles.label(), i18n.T("diff.fileDiff.viewed"))
	return u, r
}

// The list takes its width off the diff: the drawing's window still offers the
// split, and the tree at its drawn width leaves room for it.
func TestPullsFilesStillOfferTheSplitBesideTheList(t *testing.T) {
	const drawingIsland = 1390
	u, _ := pullsFilesShown(t, drawingIsland)
	if !u.pulls.view.files.splitOK {
		t.Error("no split beside the list in a 1440 window")
	}
}

// The tree starts hidden where it would leave the diff under 480, until the
// person says otherwise about the pull request in view.
func TestPullsFilesTreeStartsHiddenOnACrampedDiff(t *testing.T) {
	// list 320 + gutter 6 + tree 240 + rule 1 + diff 480 (contract changed:
	// the list and the page are two islands, no longer split by a 1px rule)
	const fits = 1047
	for width, hidden := range map[int]bool{fits: false, fits - 1: true} {
		u, _ := pullsFilesShown(t, width)
		if got := u.pulls.view.tree.hidden; got != hidden {
			t.Errorf("%d wide: tree hidden=%v, want %v", width, got, hidden)
		}
	}
	u, r := pullsFilesShown(t, fits-1)
	u.pulls.view.tree.toggle.Click.Click()
	r.settle(t)
	if u.pulls.view.tree.hidden {
		t.Fatal("the toggle did not show the tree")
	}
	r.size.X = fits - 100
	r.settle(t)
	if u.pulls.view.tree.hidden {
		t.Error("a narrower window undid the person's choice")
	}
	u.pulls.openPR(8)
	u.pulls.openPR(7)
	r.settle(t)
	if !u.pulls.view.tree.hidden {
		t.Error("the choice outlived the pull request it was made on")
	}
}

// Widening the tree is a choice about it: the drag must not take the diff under
// 480 and have the tree hide under the hand.
func TestPullsFilesTreeStaysWhileDragged(t *testing.T) {
	const width = 1100
	u, r := pullsFilesShown(t, width)
	tree := &u.pulls.view.tree
	// past the list, the gutter, the tree at 240 and its rule
	from := f32.Pt(320+6+240+1+3, 500)
	drag := func(k pointer.Kind, b pointer.Buttons, dx float32) {
		r.router.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: b, Position: from.Add(f32.Pt(dx, 0))})
		r.frame()
		r.frame()
	}
	drag(pointer.Press, pointer.ButtonPrimary, 0)
	for dx := float32(20); dx <= 120; dx += 20 {
		drag(pointer.Move, pointer.ButtonPrimary, dx)
	}
	drag(pointer.Release, 0, 120)
	if tree.hidden {
		t.Error("the tree hid under the drag")
	}
	if tree.width() <= treeDefaultRem {
		t.Errorf("tree width=%v rem, want it dragged past %v", tree.width(), treeDefaultRem)
	}
}

// The screen lands on another pull request without openPR too: by the session's
// branch and by another project.
func TestPullsTreeChoiceEndsWhenTheScreenShowsAnotherPR(t *testing.T) {
	u, r := pullsFilesShown(t, 1046)
	tree, project := &u.pulls.view.tree, u.pulls.project
	choose := func() {
		u.pulls.openPR(7)
		tree.toggle.Click.Click()
		r.settle(t)
		if !tree.chosen {
			t.Fatal("the toggle was not taken as a choice")
		}
	}
	choose()
	u.pulls.show(project, "b", 8)
	if tree.chosen {
		t.Error("the choice followed to the branch's pull request")
	}
	choose()
	u.pulls.show(backend.Project{ID: "q", Path: "/other"}, "b", 7)
	if tree.chosen {
		t.Error("the choice followed to another project's pull request")
	}
}
