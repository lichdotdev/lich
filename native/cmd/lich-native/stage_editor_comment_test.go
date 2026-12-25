package main

import (
	"errors"
	"image"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/godemirror"
	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

const commentedFile = "one\ntwo words\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\neleven\ntwelve\n"

// commentRig is checkout /c's editor on a.go, with the session its comments go
// to: what was sent, and the answer it gives each.
type commentRig struct {
	*frameRig
	f      *fileEditor
	store  *commentStore
	toasts []ui.Toast
	// steered went alone, batched by the bar's Send; answers are their
	// outcomes to give, and gone has no session take any.
	steered, batched []api.RequestOptions
	answers          []func(error)
	gone             bool
}

func commentFrames(t *testing.T, size image.Point, text string) *commentRig {
	t.Helper()
	srv, d := diskBackend(t)
	return commentFramesOn(t, size, loadedEditor(t, srv, d, text))
}

func commentFramesOn(t *testing.T, size image.Point, f *fileEditor) *commentRig {
	t.Helper()
	c := &commentRig{f: f, store: new(commentStore)}
	vim := f.env.vim
	send := func(into *[]api.RequestOptions) func(api.RequestOptions, func(error)) bool {
		return func(req api.RequestOptions, done func(error)) bool {
			if c.gone {
				return false
			}
			*into = append(*into, req)
			c.answers = append(c.answers, done)
			return true
		}
	}
	root, batch := new(ui.Root), new(commentBatch)
	c.frameRig = newFrameRig(size, func(gtx C, th *ui.Theme) {
		c.store.settle()
		root.Layout(gtx, func(gtx C) D {
			if err := c.f.layout(gtx, th, editorEnv{root: root, code: godemirror.DarkTheme, inject: func(string) bool { return true },
				vim: vim, comments: c.store, batch: batch, submit: send(&c.batched), steer: send(&c.steered),
				notify: func(n ui.Toast) { c.toasts = append(c.toasts, n) }}); err != nil {
				t.Fatal(err)
			}
			return D{Size: gtx.Constraints.Max}
		})
	})
	c.frames(3)
	return c
}

// lineAt is where line n's text starts in the window, and its foot.
func (c *commentRig) lineAt(t *testing.T, n int) image.Rectangle {
	t.Helper()
	at, ok := c.f.ed.CoordsAtPos(c.f.ed.State().Line(n).From, 1)
	origin, drawn := c.router.Source().Origin(&c.f.markTap)
	if !ok || !drawn {
		t.Fatalf("line %d is not laid out", n)
	}
	return at.Add(origin.Round())
}

func (c *commentRig) selectLines(from, to int) {
	st := c.f.ed.State()
	c.f.selectText(st.Line(from).From, st.Line(to).To)
	c.frame()
}

// comment opens the box on lines from to to by the lines' menu, as the person
// does.
func (c *commentRig) comment(t *testing.T, from, to int) {
	t.Helper()
	c.selectLines(from, to)
	at := c.lineAt(t, from)
	c.rightClick(f32.Pt(float32(at.Min.X+4), float32(at.Min.Y+4)))
	c.frames(2)
	c.clickMenu(t, i18n.T("diff.injectMenu.sessionCommentRange", i18n.Args{"lines": formatLineRef(from, to)}))
	c.frames(4)
	if c.f.comment == nil || !c.router.Source().Focused(&c.f.comment.editor) {
		t.Fatalf("the menu opened no box with the keyboard:\n%s", c.drawn())
	}
}

func (c *commentRig) write(text string) {
	end := c.f.comment.editor.Len()
	c.router.Queue(key.EditEvent{Range: key.Range{Start: end, End: end}, Text: text})
	c.frames(2)
}

func (c *commentRig) box(t *testing.T) image.Rectangle {
	t.Helper()
	at, ok := c.router.Source().Origin(&c.f.comment.ground)
	foot, footed := c.router.Source().Origin(&c.f.comment.sendTip)
	if !ok || !footed {
		t.Fatal("no box drawn")
	}
	return image.Rectangle{Min: at.Round(), Max: foot.Round().Add(image.Pt(28+8, 28+8))}
}

func (c *commentRig) clickLine(t *testing.T, n, right int) {
	t.Helper()
	at := c.lineAt(t, n)
	c.queueClick(f32.Pt(float32(at.Min.X+right), float32(at.Min.Y+4)))
	c.frames(4)
}

func (c *commentRig) barShown(count int) bool {
	return c.shows(i18n.T("diff.commentBatch.count", i18n.Args{"count": count}))
}

func (c *commentRig) selected() string {
	main := c.f.ed.State().Selection().Main()
	return c.f.ed.State().Doc()[main.From():main.To()]
}

// The box stands 3 under the last line, its left edge on the code's first
// column, and 3 over the first with no room under; the code does not move.
func TestTheEditorsBoxStandsByItsLines(t *testing.T) {
	for name, c := range map[string]struct {
		size     image.Point
		from, to int
		under    bool
		width    int
	}{
		"room under":    {image.Pt(900, 700), 2, 3, true, 480},
		"no room under": {image.Pt(900, 280), 10, 11, false, 480},
		"a narrow pane": {image.Pt(360, 700), 2, 3, true, 0},
	} {
		t.Run(name, func(t *testing.T) {
			r := commentFrames(t, c.size, commentedFile)
			before := r.lineAt(t, c.from)
			r.comment(t, c.from, c.to)
			box, first, last := r.box(t), r.lineAt(t, c.from), r.lineAt(t, c.to)
			if first != before {
				t.Errorf("the code moved from %v to %v", before, first)
			}
			if box.Min.X != first.Min.X {
				t.Errorf("the box starts at %d, the code at %d", box.Min.X, first.Min.X)
			}
			if c.under && box.Min.Y != last.Max.Y+3 || !c.under && box.Max.Y != first.Min.Y-3 {
				t.Errorf("the box is %v by lines %v to %v", box, first, last)
			}
			if c.width != 0 && box.Dx() != c.width || box.Max.X > c.size.X-int(editorStripEdge) {
				t.Errorf("the box is %d wide, ending at %d of %d", box.Dx(), box.Max.X, c.size.X)
			}
			if got := r.selected(); got == "" {
				t.Error("the lines are no longer lit")
			}
			writeShot(t, r.frameRig, "shot-editor-comment-"+strings.ReplaceAll(name, " ", "-")+".png")
		})
	}
}

// The box scrolls with its lines, and stays in the code's room once they are
// out of it.
func TestTheEditorsBoxScrollsWithItsLines(t *testing.T) {
	c := commentFrames(t, image.Pt(900, 500), commentedFile+strings.Repeat("more\n", 100))
	c.comment(t, 5, 6)
	c.write("kept")
	for _, dy := range []float32{30, 1000} {
		c.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(700, 450), Scroll: f32.Pt(0, dy)})
		c.frames(2)
		box, last := c.box(t), c.lineAt(t, 6)
		if last.Max.Y > 60 && box.Min.Y != last.Max.Y+3 {
			t.Errorf("scrolled by %v: box %v, line %v", dy, box, last)
		}
		if box.Min.Y < 0 || box.Max.Y > 500 {
			t.Errorf("scrolled by %v the box is %v", dy, box)
		}
	}
	if c.f.comment.words() != "kept" {
		t.Errorf("the box holds %q", c.f.comment.words())
	}
}

// With no words neither Enter nor Ctrl+Enter does anything, and Escape gives
// the keyboard back to the code.
func TestTheEditorsEmptyBoxAddsAndSendsNothing(t *testing.T) {
	c := commentFrames(t, image.Pt(900, 700), commentedFile)
	c.comment(t, 2, 3)
	c.press(key.NameReturn)
	c.pressWith(key.NameReturn, key.ModShortcut)
	if c.f.comment == nil || len(c.store.list("/c")) != 0 || len(c.steered) != 0 {
		t.Fatalf("box %v, batch %v, sent %v; want the box open and nothing filed", c.f.comment != nil, c.store.list("/c"), c.steered)
	}
	c.press(key.NameEscape)
	c.frames(2)
	if c.f.comment != nil || !c.f.ed.HasFocus(c.gtx()) {
		t.Error("Escape left the box open, or the code without the keyboard")
	}
}

func (c *commentRig) gtx() C { return C{Source: c.router.Source()} }

// Enter files the comment in the checkout's batch: its bar comes up at the
// editor's foot, nothing stays selected, and a click on its lines opens it
// again to reword.
func TestAddedTheCommentStaysMarkedAndOpensAgain(t *testing.T) {
	c := commentFrames(t, image.Pt(900, 700), commentedFile)
	c.comment(t, 2, 3)
	c.write("Say why")
	c.press(key.NameReturn)
	c.frames(3)
	want := reviewComment{id: 1, path: "a.go", lines: "2-3", txt: "Say why"}
	if got := c.store.list("/c"); !slices.Equal(got, []reviewComment{want}) || !c.barShown(1) {
		t.Fatalf("batch %+v, bar %v; want %+v", got, c.barShown(1), want)
	}
	if got := c.selected(); got != "" || c.f.comment != nil {
		t.Fatalf("still selected %q, box open %v", got, c.f.comment != nil)
	}
	writeShot(t, c.frameRig, "shot-editor-comment-added.png")
	if deco := c.f.ed.State().Decorations().Lines; len(deco) != 2 || deco[1].Pos != c.f.ed.State().Line(3).From {
		t.Errorf("marks %+v, want lines 2 and 3", deco)
	}
	c.clickLine(t, 5, 4)
	c.clickLine(t, 2, 600)
	if c.f.comment != nil {
		t.Fatal("a click off the mark opened the box")
	}
	c.clickLine(t, 2, 10)
	if c.f.comment == nil || c.f.comment.words() != "Say why" || c.selected() != "two words\nthree" {
		t.Fatalf("a click on the mark opened %v with %q lit", c.f.comment != nil, c.selected())
	}
	c.write(", twice")
	c.press(key.NameReturn)
	c.frames(2)
	want.txt = "Say why, twice"
	if got := c.store.list("/c"); !slices.Equal(got, []reviewComment{want}) {
		t.Errorf("reworded %+v, want %+v", got, want)
	}
}

// A drag that starts on a mark selects code, and opens nothing.
func TestSelectingInsideAMarkOpensNothing(t *testing.T) {
	c := commentFrames(t, image.Pt(900, 700), commentedFile)
	c.store.add("/c", "a.go", "2", "x")
	c.frames(2)
	at := c.lineAt(t, 2)
	from := f32.Pt(float32(at.Min.X+2), float32(at.Min.Y+4))
	c.dragAcross(from, from.Add(f32.Pt(40, 0)))
	if c.f.comment != nil || c.selected() == "" {
		t.Errorf("box %v, selected %q", c.f.comment != nil, c.selected())
	}
}

// The arrow sends the one comment with its file and lines and leaves the batch
// as it is; refused, it joins the batch, whether or not its file is still open.
func TestTheArrowSendsTheEditorsCommentAlone(t *testing.T) {
	for name, c := range map[string]struct {
		reopened bool
		answer   error
		left     []string
	}{
		"a new one, taken":         {false, nil, []string{"waits"}},
		"a new one, refused":       {false, errors.New("stopped"), []string{"waits", "Say why"}},
		"one of the batch, taken":  {true, nil, nil},
		"one of the batch, stayed": {true, errors.New("stopped"), []string{"waits: Say why"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := commentFrames(t, image.Pt(900, 700), commentedFile)
			r.store.add("/c", "a.go", "5", "waits")
			lines, text := "2-3", "Say why"
			if c.reopened {
				r.frames(2)
				r.clickLine(t, 5, 4)
				r.write(": Say why")
				lines, text = "5", "waits: Say why"
			} else {
				r.comment(t, 2, 3)
				r.write("Say why")
			}
			r.pressWith(key.NameReturn, key.ModShortcut)
			want := api.RequestOptions{Topic: api.RequestReviewComments, Items: []api.RequestItem{{Path: "a.go", Lines: lines, Text: text}}}
			if len(r.steered) != 1 || len(r.batched) != 0 || !reflect.DeepEqual(r.steered[0], want) || r.f.comment != nil {
				t.Fatalf("sent %+v and %+v, box open %v; want %+v alone", r.steered, r.batched, r.f.comment != nil, want)
			}
			if n := len(r.store.list("/c")); n != 1 {
				t.Errorf("%d comments wait while it is on its way, want the batch as it was", n)
			}
			r.answers[0](c.answer)
			r.store.settle()
			var left []string
			for _, m := range r.store.list("/c") {
				left = append(left, m.txt)
			}
			if !slices.Equal(left, c.left) {
				t.Errorf("batch %q, want %q", left, c.left)
			}
		})
	}
}

// A dialog opened from the keyboard is not under the box, which comes back with
// its words and the keyboard once the dialog is gone.
func TestTheEditorsBoxGivesWayToADialog(t *testing.T) {
	c := commentFrames(t, image.Pt(900, 700), commentedFile)
	c.theme.Overlays = &ui.OverlayCount{}
	var state ui.DialogState
	open, draw := false, c.draw
	c.draw = func(gtx C, th *ui.Theme) {
		th.Overlays.Frame()
		th.Dialog(&state, open, "Over it", "").Layout(gtx)
		draw(gtx, th)
	}
	c.comment(t, 2, 3)
	c.write("kept")
	drawn := func() bool {
		_, ok := c.router.Source().Origin(&c.f.comment.ground)
		return ok
	}
	open = true
	c.frames(3)
	if !c.shows("Over it") || drawn() {
		t.Fatalf("dialog %v, box %v; want the dialog alone", c.shows("Over it"), drawn())
	}
	open = false
	c.settle(t)
	if !drawn() || c.f.comment.words() != "kept" || !c.router.Source().Focused(&c.f.comment.editor) {
		t.Errorf("box %v holding %q; want it back with the keyboard", drawn(), c.f.comment.words())
	}
}

// The first comment written can go alone, with no batch ever started.
func TestTheArrowSendsWithNoBatch(t *testing.T) {
	c := commentFrames(t, image.Pt(900, 700), commentedFile)
	c.comment(t, 2, 3)
	c.write("Say why")
	c.pressWith(key.NameReturn, key.ModShortcut)
	c.answers[0](nil)
	c.frames(2)
	if n := len(c.store.list("/c")); n != 0 || len(c.store.sending) != 0 {
		t.Errorf("%d comments wait and %d are on their way, want none", n, len(c.store.sending))
	}
}

// With no session to take it the box stays, holding the words.
func TestTheArrowWithNoSessionKeepsTheBox(t *testing.T) {
	c := commentFrames(t, image.Pt(900, 700), commentedFile)
	c.gone = true
	c.comment(t, 2, 3)
	c.write("Say why")
	c.pressWith(key.NameReturn, key.ModShortcut)
	if c.f.comment == nil || c.f.comment.words() != "Say why" || len(c.toasts) != 1 {
		t.Errorf("box open %v, %d toasts; want the words kept and one toast", c.f.comment != nil, len(c.toasts))
	}
}

// The bar's Send takes the marks of what went once the session took it, and
// leaves them all when it refused.
func TestTheEditorsBarSendsTheBatch(t *testing.T) {
	for _, refused := range []bool{false, true} {
		c := commentFrames(t, image.Pt(900, 700), commentedFile)
		c.store.add("/c", "a.go", "2", "one")
		c.store.add("/c", "b.go", "9", "two")
		c.frames(2)
		if !c.barShown(2) {
			t.Fatalf("no bar:\n%s", c.drawn())
		}
		c.pressLabel(t, i18n.T("diff.commentBatch.count", i18n.Args{"count": 2}))
		c.settle(t)
		if !c.shows("b.go:9") {
			t.Fatalf("the count unfolded no comments:\n%s", c.drawn())
		}
		c.pressLabel(t, i18n.T("diff.commentBatch.send"))
		if len(c.batched) != 1 || len(c.batched[0].Items) != 2 {
			t.Fatalf("sent %+v, want the batch", c.batched)
		}
		var err error
		if refused {
			err = errors.New("stopped")
		}
		c.answers[0](err)
		c.frames(2)
		if marks := len(c.f.ed.State().Decorations().Lines); (marks == 1) != refused || c.barShown(2) != refused {
			t.Errorf("refused %v: %d marks, bar %v", refused, marks, c.barShown(2))
		}
	}
}

// The bar sends a comment as it was just reworded: the press on Send leaves the
// box, and leaving saves the new words in the comment.
func TestTheEditorsBarSendsTheWordsJustEdited(t *testing.T) {
	for name, others := range map[string][]string{"alone": nil, "with another": {"waits"}} {
		t.Run(name, func(t *testing.T) {
			c := commentFrames(t, image.Pt(900, 700), commentedFile)
			c.store.add("/c", "a.go", "2", "Say why")
			for _, txt := range others {
				c.store.add("/c", "b.go", "9", txt)
			}
			c.frames(2)
			c.clickLine(t, 2, 10)
			c.write(", twice")
			c.pressLabel(t, i18n.T("diff.commentBatch.send"))
			if len(c.batched) != 1 {
				t.Fatalf("sent %+v, want the batch", c.batched)
			}
			var sent []string
			for _, it := range c.batched[0].Items {
				sent = append(sent, it.Text)
			}
			if want := append([]string{"Say why, twice"}, others...); !slices.Equal(sent, want) {
				t.Errorf("sent %q, want %q", sent, want)
			}
			c.answers[0](nil)
			c.frames(2)
			if len(c.f.unfiled) != 0 || c.f.comment != nil || len(c.store.list("/c")) != 0 {
				t.Errorf("left %d unfiled, box %v, batch %+v; want nothing", len(c.f.unfiled), c.f.comment != nil, c.store.list("/c"))
			}
		})
	}
}

// Escape saves nothing and keeps the edit for the next time; a press elsewhere
// saves it, unless it left no words. A new comment is never filed by leaving.
func TestLeavingTheEditorsBox(t *testing.T) {
	escape := func(t *testing.T, c *commentRig) { c.press(key.NameEscape); c.frames(2) }
	elsewhere := func(t *testing.T, c *commentRig) { c.clickLine(t, 1, 4) }
	for name, c := range map[string]struct {
		leave         func(*testing.T, *commentRig)
		text          string
		batch, reopen string
	}{
		"Escape":              {escape, "Say how", "Say why", "Say how"},
		"elsewhere":           {elsewhere, "Say how", "Say how", "Say how"},
		"elsewhere, no words": {elsewhere, " ", "Say why", "Say why"},
	} {
		t.Run(name, func(t *testing.T) {
			r := commentFrames(t, image.Pt(900, 700), commentedFile)
			r.store.add("/c", "a.go", "2", "Say why")
			r.frames(2)
			r.clickLine(t, 2, 10)
			r.f.comment.editor.SetText(c.text)
			c.leave(t, r)
			if got := r.store.list("/c"); r.f.comment != nil || len(got) != 1 || got[0].txt != c.batch {
				t.Fatalf("box %v, batch %+v; want it shut and %q", r.f.comment != nil, got, c.batch)
			}
			r.clickLine(t, 2, 10)
			if got := r.f.comment.words(); got != c.reopen {
				t.Errorf("opened again with %q, want %q", got, c.reopen)
			}
		})
	}
	t.Run("a new one", func(t *testing.T) {
		r := commentFrames(t, image.Pt(900, 700), commentedFile)
		r.comment(t, 2, 3)
		r.write("half a thought")
		elsewhere(t, r)
		if got := r.store.list("/c"); len(got) != 0 || len(r.f.unfiled) != 1 {
			t.Errorf("batch %+v, %d unfiled; want the words kept out of the batch", got, len(r.f.unfiled))
		}
	})
}

// An editor that leaves the screen from the keyboard, with no press to hear,
// saves the edit in its box all the same.
func TestAnEditOutlivesItsEditorLeavingTheScreen(t *testing.T) {
	a := editorRef{"/c", "/c/a.go"}
	for name, leave := range map[string]func(u *window, covered *bool){
		"another file":   func(u *window, _ *bool) { u.model.openEditor("/c", editorNode{path: "/c/b.go", rel: "b.go"}) },
		"file closed":    func(u *window, _ *bool) { u.closeEditor(a, false) },
		"file quit":      func(u *window, _ *bool) { u.closeEditor(a, true) },
		"a session":      func(u *window, _ *bool) { u.model.setActive(u.ctx, "a1") },
		"screen over it": func(_ *window, covered *bool) { *covered = true },
	} {
		t.Run(name, func(t *testing.T) {
			c := commentFrames(t, image.Pt(900, 700), commentedFile)
			u, m := artifactWindow(t)
			u.ctx = t.Context()
			u.editors.byCheckout = map[string]map[string]*fileEditor{"/c": {"/c/a.go": c.f}}
			m.openEditor("/c", editorNode{path: "/c/a.go", rel: "a.go"})
			covered, draw := false, c.draw
			c.draw = func(gtx C, th *ui.Theme) {
				u.editors.leaveComments(gtx)
				if u.shownEditor() == c.f && !covered {
					draw(gtx, th)
				}
			}
			c.store.add("/c", "a.go", "2", "Say why")
			c.frames(2)
			c.clickLine(t, 2, 10)
			c.write(", twice")
			leave(u, &covered)
			c.until(t, "the editor off the stage", func() bool { return covered || u.shownEditor() != c.f })
			c.frames(2)
			if got := c.store.list("/c"); len(got) != 1 || got[0].txt != "Say why, twice" || c.f.comment != nil {
				t.Errorf("batch %+v, box %v; want the edit saved and the box shut", got, c.f.comment != nil)
			}
		})
	}
}

// Changes, drawn before the editor, sends the edit too when the press and its
// release land in one frame.
func TestAPressLeavesTheBoxBeforeAnythingIsDrawn(t *testing.T) {
	c := commentFrames(t, image.Pt(900, 700), commentedFile)
	s := &stageEditors{byCheckout: map[string]map[string]*fileEditor{"/c": {"/c/a.go": c.f}}}
	c.store.add("/c", "a.go", "2", "Say why")
	c.frames(2)
	c.clickLine(t, 2, 10)
	c.write(", twice")
	draw, first := c.draw, ""
	c.draw = func(gtx C, th *ui.Theme) {
		s.leaveComments(gtx)
		first = c.store.list("/c")[0].txt
		draw(gtx, th)
	}
	c.frames(2)
	if first != "Say why" {
		t.Fatalf("saved %q with nothing pressed", first)
	}
	at := c.lineAt(t, 1)
	c.queueClick(f32.Pt(float32(at.Min.X+4), float32(at.Min.Y+4)))
	c.frame()
	if first != "Say why, twice" {
		t.Errorf("the frame of the press was drawn over %q", first)
	}
}

// An edit saved between a send and the session's answer was not sent: it stays
// in the batch, taken or refused, while a comment nobody touched goes.
func TestAnEditMadeWhileItsCommentIsSentStays(t *testing.T) {
	refused := errors.New("stopped")
	for name, c := range map[string]struct {
		alone, edited bool
		answer        error
		left          []string
	}{
		"batch, taken":              {false, true, nil, []string{"Say why, twice"}},
		"batch, refused":            {false, true, refused, []string{"Say why, twice", "waits"}},
		"batch, untouched":          {false, false, nil, nil},
		"alone, taken":              {true, true, nil, []string{"Say why, now, twice", "waits"}},
		"alone, refused":            {true, true, refused, []string{"Say why, now, twice", "waits"}},
		"alone, untouched":          {true, false, nil, []string{"waits"}},
		"alone, untouched, refused": {true, false, refused, []string{"Say why, now", "waits"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := commentFrames(t, image.Pt(900, 700), commentedFile)
			r.store.add("/c", "a.go", "2", "Say why")
			r.store.add("/c", "b.go", "9", "waits")
			r.frames(2)
			if c.alone {
				r.clickLine(t, 2, 10)
				r.write(", now")
				r.pressWith(key.NameReturn, key.ModShortcut)
				r.frames(2)
			} else {
				r.pressLabel(t, i18n.T("diff.commentBatch.send"))
			}
			if len(r.answers) != 1 {
				t.Fatalf("%d sends, want one", len(r.answers))
			}
			if c.edited {
				r.clickLine(t, 2, 10)
				text := "Say why, twice"
				if c.alone {
					text = "Say why, now, twice"
				}
				r.f.comment.editor.SetText(text)
				r.clickLine(t, 1, 4)
			}
			r.answers[0](c.answer)
			r.frames(2)
			var left []string
			for _, m := range r.store.list("/c") {
				left = append(left, m.txt)
			}
			if !slices.Equal(left, c.left) {
				t.Errorf("batch %q, want %q", left, c.left)
			}
		})
	}
}

// An edit of a comment that was sent meanwhile is a comment of its own.
func TestAnEditOutlivesItsComment(t *testing.T) {
	c := commentFrames(t, image.Pt(900, 700), commentedFile)
	c.store.add("/c", "a.go", "2", "Say why")
	c.frames(2)
	for _, more := range []string{", twice", ""} {
		c.clickLine(t, 2, 10)
		c.write(more)
		c.store.remove("/c", c.f.comment.id)
		c.clickLine(t, 1, 4)
		var got []string
		for _, m := range c.store.list("/c") {
			got = append(got, m.txt)
		}
		if want := map[bool][]string{true: {"Say why, twice"}}[more != ""]; !slices.Equal(got, want) {
			t.Fatalf("with %q added, batch %q, want %q", more, got, want)
		}
	}
}

// Words left unfiled come back on the same lines.
func TestTheEditorsBoxKeepsWhatWasNotFiled(t *testing.T) {
	c := commentFrames(t, image.Pt(900, 700), commentedFile)
	c.comment(t, 2, 3)
	c.write("half a thought")
	c.press(key.NameEscape)
	c.comment(t, 5, 5)
	if got := c.f.comment.words(); got != "" {
		t.Errorf("other lines opened with %q", got)
	}
	c.clickLine(t, 1, 4)
	if c.f.comment != nil {
		t.Fatal("a press on the code left the box open")
	}
	c.comment(t, 2, 3)
	if got := c.f.comment.words(); got != "half a thought" {
		t.Errorf("the lines opened with %q", got)
	}
}

// A comment keeps to its lines as the text around them changes, by the
// person's hand or by the agent's on the disk.
func TestACommentFollowsItsLines(t *testing.T) {
	const was = "a\nb\nc\nd\ne\nf\n"
	for name, c := range map[string]struct{ lines, doc, want string }{
		"nothing moved":           {"3-4", was, "3-4"},
		"lines added over it":     {"3-4", "x\ny\n" + was, "5-6"},
		"a line removed over it":  {"3-4", "a\nc\nd\ne\nf\n", "2-3"},
		"lines added under it":    {"3-4", was + "x\n", "3-4"},
		"its own line edited":     {"3", "a\nb\nC\nd\ne\nf\n", "3"},
		"its first line edited":   {"3-4", "a\nb\nC\nd\ne\nf\n", "3-4"},
		"its last line edited":    {"3-4", "a\nb\nc\nD\ne\nf\n", "3-4"},
		"a line added inside it":  {"3-4", "a\nb\nc\nx\nd\ne\nf\n", "3-5"},
		"its lines gone":          {"3-4", "a\nb\ne\nf\n", "3"},
		"the last lines all gone": {"5-6", "a", "1"},
	} {
		for who, change := range map[string]func(*fileEditor){
			"typed": func(f *fileEditor) {
				st := f.ed.State()
				_ = f.ed.Dispatch(godemirror.TransactionSpec{Changes: []godemirror.ChangeSpec{{From: 0, To: len(st.Doc()), Insert: c.doc}}, UserEvent: "input"})
				layOut(t, f)
			},
			"from the disk": func(f *fileEditor) { f.reloadFrom(c.doc) },
		} {
			srv, d := diskBackend(t)
			f := loadedEditor(t, srv, d, was)
			f.env.comments = new(commentStore)
			f.env.comments.add("/c", "a.go", c.lines, "x")
			f.env.comments.add("/c", "b.go", c.lines, "x")
			layOut(t, f)
			change(f)
			got := f.env.comments.list("/c")
			if got[0].lines != c.want || got[1].lines != c.lines {
				t.Errorf("%s, %s: at %s, want %s; the other file's at %s", name, who, got[0].lines, c.want, got[1].lines)
			}
		}
	}
}

// One bar at a time: the dock's shows only with no file open.
func TestTheDocksBarGivesWayToTheOpenFiles(t *testing.T) {
	c, r, _ := codeFrames(t)
	root, open := new(ui.Root), true
	r.draw = func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			c.layout(gtx, th, dockInput{checkout: "/repo", fileOpen: open})
			return D{Size: gtx.Constraints.Max}
		})
	}
	r.waitFor(t, "a.go")
	c.comments.add("/repo", "a.go", "2", "x")
	bar := i18n.T("diff.commentBatch.count", i18n.Args{"count": 1})
	if r.settle(t); r.shows(bar) {
		t.Error("the dock drew the bar with a file open")
	}
	open = false
	if r.settle(t); !r.shows(bar) {
		t.Error("the dock drew no bar once the file was closed")
	}
}

// With Vim on the box opens over the lines selected there, takes the keys, and
// gives them back to a Neovim in normal mode, with nothing selected.
func TestCommentingWithVimOn(t *testing.T) {
	f, _ := vimEditor(t, commentedFile)
	c := commentFramesOn(t, image.Pt(900, 700), f)
	mode := func(want string) {
		t.Helper()
		c.until(t, "mode "+want, func() bool { return f.vim.state != nil && strings.HasPrefix(f.vim.state.mode, want) })
	}
	f.focus = true
	c.frames(2)
	mode("n")
	c.selectLines(2, 3)
	mode("v")
	c.comment(t, 2, 3)
	c.write("Say why")
	c.press(key.NameReturn)
	mode("n")
	if got := c.store.list("/c"); len(got) != 1 || got[0].lines != "2-3" || got[0].txt != "Say why" || f.ed.State().Doc() != commentedFile {
		t.Fatalf("batch %+v over %q", got, f.ed.State().Doc())
	}
	if !f.ed.HasFocus(c.gtx()) || c.selected() != "" {
		t.Errorf("focus %v, selected %q; want the code's keys back and nothing selected", f.ed.HasFocus(c.gtx()), c.selected())
	}
	c.clickLine(t, 2, 10)
	if f.comment == nil || f.comment.words() != "Say why" {
		t.Fatal("a click on the mark opened no box")
	}
	mode("v")
}

// Sent from the editor, a toast says to which session; a refusal says nothing
// of it.
func TestTheEditorSaysWhereTheCommentsWent(t *testing.T) {
	u, _ := gitFrames(t)
	u.model = newModel(u.client, func() {})
	u.model.projects = []backend.Project{{ID: "p", Path: "/repo", Sessions: []backend.Session{{ID: "s1", Label: "Fix the hover"}}}}
	for _, refused := range []error{errors.New("stopped"), nil} {
		root, r := new(ui.Root), newFrameRig(image.Pt(900, 700), nil)
		u.toaster = ui.Toaster{}
		r.draw = func(gtx C, th *ui.Theme) {
			root.Layout(gtx, func(gtx C) D {
				th.Toaster(&u.toaster).Layout(gtx)
				return D{Size: gtx.Constraints.Max}
			})
		}
		heard := errors.New("nothing")
		u.tellSent("s1", func(_ api.RequestOptions, done func(error)) bool { done(refused); return true })(
			reviewCommentsRequest([]reviewComment{{id: 1, path: "a.go", lines: "2", txt: "x"}}, ""), func(err error) { heard = err })
		r.frames(3)
		if got := r.shows("Sent 1 comment to Fix the hover"); got != (refused == nil) || heard != refused {
			t.Errorf("answered %v: toast %v, passed on %v", refused, got, heard)
		}
	}
}
