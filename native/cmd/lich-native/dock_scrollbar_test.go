package main

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/filetree"
)

// The dock's bar: a 6px thumb in the 8px margin, a pixel clear on each side.
const (
	barMargin = 8
	barClear  = 1
	barThumb  = 6
)

// dockBar is the thumb of the bar standing in the margin that ends at end: the
// shortest thin gesture there, upright or, with flat, lying along the bottom.
func dockBar(t *testing.T, r *frameRig, end int, flat bool) image.Rectangle {
	t.Helper()
	var best image.Rectangle
	length := func(b image.Rectangle) int {
		if flat {
			return b.Dx()
		}
		return b.Dy()
	}
	for _, n := range r.nodes() {
		b := n.Desc.Bounds
		thick, far := b.Dx(), b.Max.X
		if flat {
			thick, far = b.Dy(), b.Max.Y
		}
		if n.Desc.Gestures == 0 || thick > 2*barThumb || far > end || far <= end-barMargin {
			continue
		}
		if best.Empty() || length(b) < length(best) {
			best = b
		}
	}
	if best.Empty() {
		t.Fatalf("no scrollbar in the margin ending at %d:\n%s", end, r.drawn())
	}
	return best
}

// checkDockBar holds the thumb to the margin ending at end and drags it, which
// has to move the list.
func checkDockBar(t *testing.T, r *frameRig, end int, state *widget.List) {
	t.Helper()
	bar := dockBar(t, r, end, false)
	if bar.Min.X != end-barClear-barThumb || bar.Max.X != end-barClear {
		t.Errorf("the thumb spans %d..%d, want %d..%d", bar.Min.X, bar.Max.X, end-barClear-barThumb, end-barClear)
	}
	before := state.Position
	r.dragAcross(centre(bar), centre(bar).Add(f32.Pt(0, 40)))
	if state.Position.First == before.First && state.Position.Offset == before.Offset {
		t.Errorf("dragging the thumb left the list at %+v", before)
	}
}

// isRow is whether n is a row's clickable: wider than half of width, as tall as a
// row, so never a bar's track.
func isRow(n input.SemanticNode, width int) bool {
	b := n.Desc.Bounds
	return n.Desc.Gestures&input.ClickGesture != 0 && b.Dx() > width/2 && b.Dy() > 2*barThumb && b.Dy() <= 2*int(ui.RowHeight)
}

// rowsEnd is where the rows standing under top end.
func rowsEnd(t *testing.T, r *frameRig, width, top int) int {
	t.Helper()
	end := 0
	for _, n := range r.nodes() {
		if isRow(n, width) && n.Desc.Bounds.Min.Y >= top {
			end = max(end, n.Desc.Bounds.Max.X)
		}
	}
	if end == 0 {
		t.Fatalf("no row drawn:\n%s", r.drawn())
	}
	return end
}

const dockWide, dockTall = 400, 300

func TestTheArtifactListsBarStandsInTheMargin(t *testing.T) {
	store := new(artifactStore)
	var files []backend.Artifact
	for i := range 40 {
		files = append(files, backend.Artifact{Name: "file" + strconv.Itoa(i) + ".md", Path: "/art/s/file.md"})
	}
	store.apply(backend.SessionArtifacts{SessionID: "s", Files: files})
	tab := newArtifactsTab(store)
	tab.peers = func(string) []backend.Session { return []backend.Session{{ID: "s"}} }
	root := new(ui.Root)
	r := newFrameRig(image.Pt(dockWide, dockTall), func(gtx C, th *ui.Theme) { tab.layout(gtx, th, root, "s") })
	r.settle(t)
	if got := rowsEnd(t, r, dockWide, 0); got != dockWide-barMargin {
		t.Errorf("the rows end at %d, want %d", got, dockWide-barMargin)
	}
	checkDockBar(t, r, dockWide, &tab.list)
}

// wideTable is a table that only scrolls sideways, so its own bar spans the
// column the Markdown is read in.
var wideTable = "| a |\n| - |\n| " + strings.Repeat("x", 300) + " |\n\n"

// An open file's bar stands where the list's does, at the island's edge, and
// what is read stays in the well.
func TestTheOpenFilesBarStandsWhereTheListsDoes(t *testing.T) {
	srv, d := diskBackend(t)
	f := loadedEditor(t, srv, d, "one\n")
	f.edge = artifactEdge
	store := new(artifactStore)
	var files []backend.Artifact
	for i := range 40 {
		files = append(files, backend.Artifact{Name: "n" + strconv.Itoa(i) + ".md", Path: "/art/s/n.md"})
	}
	store.apply(backend.SessionArtifacts{SessionID: "s", Files: files})
	tab := newArtifactsTab(store)
	tab.peers = func(string) []backend.Session { return []backend.Session{{ID: "s"}} }
	tab.newViewer = func(string) *fileEditor { return f }
	tab.preview = func(gtx C, th *ui.Theme, root *ui.Root, e *fileEditor) error {
		e.env.root = root
		_, err := e.body(gtx, th)
		return err
	}
	root := new(ui.Root)
	r := newFrameRig(image.Pt(dockWide, dockTall), func(gtx C, th *ui.Theme) { tab.layout(gtx, th, root, "s") })
	r.settle(t)
	list := dockBar(t, r, dockWide, false)

	tab.show("s", "s", files[0])
	f.loaded = f.opens
	if err := f.setText(wideTable + linkedAnswer(20)); err != nil {
		t.Fatal(err)
	}
	r.settle(t)
	// The wide table's own area spans the column read: in the well's edge,
	// as far from the island's on both sides.
	column := int(artifactWell + artifactEdge)
	if !slices.ContainsFunc(r.nodes(), func(n input.SemanticNode) bool {
		b := n.Desc.Bounds
		return n.Desc.Gestures != 0 && b.Min.X == column && b.Max.X == dockWide-column
	}) {
		t.Errorf("nothing read spans %d..%d:\n%s", column, dockWide-column, r.drawn())
	}
	if bar := dockBar(t, r, dockWide, false); bar.Min.X != list.Min.X || bar.Max.X != list.Max.X {
		t.Errorf("the open file's thumb spans %d..%d, the list's %d..%d", bar.Min.X, bar.Max.X, list.Min.X, list.Max.X)
	}
	checkDockBar(t, r, dockWide, &f.md.scroll)
}

// longTree is a checkout with more files than the tab shows, named long
// enough to scroll it sideways too.
func longTree(name string) []string {
	var files []string
	for i := range 60 {
		files = append(files, name+strconv.Itoa(i)+".go")
	}
	return files
}

func TestTheTreesBarStandsInTheMargin(t *testing.T) {
	c, r, _, _ := codeMemoFrames(t, longTree("file")...)
	r.waitFor(t, "file0.go")
	if got := rowsEnd(t, r, r.size.X, 0); got != r.size.X-barMargin {
		t.Errorf("the rows end at %d, want %d", got, r.size.X-barMargin)
	}
	checkDockBar(t, r, r.size.X, &c.rows.List)
}

// A tree that fits keeps the margin, so nothing moves when the bar comes.
func TestAShortTreeKeepsTheBarsMargin(t *testing.T) {
	_, r, _, _ := codeMemoFrames(t, "a.go")
	r.waitFor(t, "a.go")
	if got := rowsEnd(t, r, r.size.X, 0); got != r.size.X-barMargin {
		t.Errorf("the rows end at %d, want %d", got, r.size.X-barMargin)
	}
}

func TestTheTreesSidewaysBarStandsUnderTheRows(t *testing.T) {
	c, r, _, _ := codeMemoFrames(t, longTree(strings.Repeat("long-name-", 12))...)
	r.waitFor(t, strings.Repeat("long-name-", 12)+"0.go")
	bar := dockBar(t, r, r.size.Y, true)
	if bar.Min.Y != r.size.Y-barClear-barThumb || bar.Max.Y != r.size.Y-barClear {
		t.Errorf("the thumb spans %d..%d, want %d..%d", bar.Min.Y, bar.Max.Y, r.size.Y-barClear-barThumb, r.size.Y-barClear)
	}
	// At its end the last row stands over the bar, not under it.
	wheel(t, r, 100000)
	last := 0
	for _, n := range r.nodes() {
		if isRow(n, r.size.X) {
			last = max(last, n.Desc.Bounds.Max.Y)
		}
	}
	if last > r.size.Y-barMargin {
		t.Errorf("the last row runs to %d, under the bar", last)
	}
	before := c.rows.List.Position
	r.dragAcross(centre(bar), centre(bar).Add(f32.Pt(60, 0)))
	if dockBar(t, r, r.size.Y, true).Min.X <= bar.Min.X {
		t.Errorf("dragging the thumb left it at %d", bar.Min.X)
	}
	if c.rows.List.Position != before {
		t.Errorf("dragging sideways scrolled the list to %+v", c.rows.List.Position)
	}
}

// The Code tab replays the last frame it laid out until something asks for
// another, so the frame that first draws a tree has to draw its bars, or ask.
func TestTheTreesBarsComeWithoutAnyInput(t *testing.T) {
	rows := filetree.Rows{BarMargin: botMargin}
	rows.List.Axis = layout.Vertical
	rows.Tree = filetree.Build(longTree(strings.Repeat("long-name-", 12)))
	visible := filetree.VisibleRows(rows.Tree, func(string) bool { return false })
	r := newFrameRig(image.Pt(dockWide, dockTall), func(gtx C, th *ui.Theme) { rows.Layout(gtx, th, visible, "") })
	_, redraw := r.frame()
	dockBar(t, r, dockWide, false)
	if !redraw {
		t.Fatal("the first frame measured the rows and asked for no other")
	}
	r.frame()
	dockBar(t, r, dockTall, true)
}

// A caller that replays its frame, as the Code tab does, only lays the tree
// out again when the tree asks: a listing that starts or stops overflowing,
// its widest row unchanged, has to ask, and then go still.
func TestAReplayedTreeAsksForItsBarAndThenGoesStill(t *testing.T) {
	for name, margin := range map[string]unit.Dp{"a margin": botMargin, "a lane": 0} {
		t.Run(name, func(t *testing.T) {
			rows := filetree.Rows{BarMargin: margin}
			rows.List.Axis = layout.Vertical
			long := strings.Repeat("long-name-", 12)
			var visible []filetree.Row
			var memo ui.Memo
			var version uint64
			r := newFrameRig(image.Pt(dockWide, dockTall), func(gtx C, th *ui.Theme) {
				memo.Layout(gtx, ui.MemoKey{Constraints: gtx.Constraints, Version: version}, func(gtx C) D {
					return rows.Layout(gtx, th, visible, "")
				})
			})
			list := func(files []string) {
				rows.Tree = filetree.Build(files)
				visible = filetree.VisibleRows(rows.Tree, func(string) bool { return false })
				version++
			}
			one := []string{long + "10.go"}
			list(one)
			r.settle(t)
			list(longTree(long))
			if _, redraw := r.frame(); !redraw {
				t.Fatal("the rows overflow and no other frame was asked for")
			}
			r.settle(t)
			dockBar(t, r, dockWide, false)
			dockBar(t, r, dockTall, true)
			list(one)
			if _, redraw := r.frame(); !redraw {
				t.Fatal("the rows fit again and no other frame was asked for")
			}
			r.settle(t)
		})
	}
}

func TestTheSearchResultsBarStandsInTheMargin(t *testing.T) {
	c, r, _, _ := codeMemoFrames(t, longTree("file")...)
	r.waitFor(t, "file0.go")
	c.openSearch()
	c.query.SetText("file")
	r.waitFor(t, "file1.go")
	// The field over the list is as wide as a row.
	field := int(ui.Space(7) + 2*ui.Space(1.5))
	if got := rowsEnd(t, r, r.size.X, field); got != r.size.X-barMargin {
		t.Errorf("the rows end at %d, want %d", got, r.size.X-barMargin)
	}
}

func TestASearchPastTheViewDragsByItsBar(t *testing.T) {
	c, r, _, _ := codeMemoFrames(t, longTree("file")...)
	r.size = image.Pt(dockWide, 200)
	r.waitFor(t, "file0.go")
	c.openSearch()
	c.query.SetText("file")
	r.waitFor(t, "file1.go")
	checkDockBar(t, r, dockWide, &c.hits.list)
}

func TestTheCommentBatchsBarStandsInTheCardsMargin(t *testing.T) {
	store := new(commentStore)
	for i := range 30 {
		store.add("/repo", "a.go", strconv.Itoa(i), "comment "+strconv.Itoa(i))
	}
	var batch commentBatch
	batch.open = true
	submit := func(api.RequestOptions, func(error)) bool { return true }
	r := newFrameRig(image.Pt(dockWide, 500), func(gtx C, th *ui.Theme) {
		gtx.Constraints.Min.Y = 0
		batch.layout(gtx, th, store, "/repo", submit, func(ui.Toast) {})
	})
	r.settle(t)
	card := dockWide - int(batchInset)
	// The row's × comes under the pointer and ends the row.
	at := r.glyphAt(t, "comment 0")
	r.hover(at)
	r.settle(t)
	end := 0
	for _, n := range r.nodes() {
		b := n.Desc.Bounds
		if n.Desc.Gestures&input.ClickGesture != 0 && at.Y >= float32(b.Min.Y) && at.Y < float32(b.Max.Y) &&
			b.Dx() > barThumb*2 && b.Dx() < dockWide/4 {
			end = max(end, b.Max.X)
		}
	}
	if end != card-barMargin {
		t.Errorf("the row ends at %d, want %d", end, card-barMargin)
	}
	checkDockBar(t, r, card, &batch.list)
}
