package main

import (
	"image"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

func TestAnEditorHangsUnderTheSessionThatHoldsIt(t *testing.T) {
	b := blockView{sessions: []sessionView{treeSession("a", "", "/repo"), treeSession("b", "", "/repo/wt/b")},
		editors: map[string][]editorNode{"a": {fileNode("src/total.ts")}}}
	rows := blockRows(b, b.sessions)
	want := []string{"0:a", "1:__editor__:a:/repo/src/total.ts.", "0:b."}
	if got := rowShape(rows); !slices.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	if rows[1].kind != rowEditor || rows[1].path != "/repo" || rows[1].editor.name() != "total.ts" {
		t.Fatalf("row %+v, want /repo's editor named total.ts", rows[1])
	}
}

func TestAnEditorFollowsItsSessionsBrowser(t *testing.T) {
	a := treeSession("a", "", "/repo")
	a.browser = true
	rows := sessionRows([]sessionView{a}, func(string) bool { return false }, map[string][]editorNode{"a": {fileNode("go.mod")}})
	if got, want := rowShape(rows), []string{"0:a.", "1:" + browserRowKey("a"), "1:__editor__:a:/repo/go.mod."}; !slices.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
}

func TestTheActiveSessionHoldsItsCheckoutsEditor(t *testing.T) {
	m := editorModel(t)
	m.openEditor("/repo", fileNode("a.go"))
	held := 0
	for _, b := range m.sidebarBlocks(sidebarFilter{}).blocks {
		for id := range b.editors {
			held++
			if id != "a2" {
				t.Errorf("block %s hangs the editor under %s, want the active a2", b.key, id)
			}
		}
	}
	if held != 1 {
		t.Errorf("the editor hangs under %d sessions, want one", held)
	}
}

// editorModel is one project at /repo: a1 pinned, a2 in the root checkout,
// so /repo is drawn by its own block and by the pinned block's group.
func editorModel(t *testing.T) *model {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("null")) }))
	t.Cleanup(srv.Close)
	m := newModel(clientOf(srv), func() {})
	m.projects = []backend.Project{{ID: "a", Name: "alpha", Path: "/repo", ActiveSessionID: "a2",
		Sessions: []backend.Session{{ID: "a1", Label: "A one", Pinned: true}, {ID: "a2", Label: "A two"}}}}
	m.setActiveProject("a")
	return m
}

func editorsOf(v sidebarView) map[string]int {
	count := map[string]int{}
	for _, b := range v.blocks {
		for _, r := range blockRows(b, b.sessions) {
			if r.kind == rowEditor {
				count[r.path+" "+r.editor.name()]++
			}
		}
	}
	return count
}

// fileNode is rel of /repo as the editor's row names it.
func fileNode(rel string) editorNode { return editorNode{path: "/repo/" + rel, rel: rel} }

// editorRowsOf is the editor rows of the sidebar in the order drawn, each
// as its name, then "*" when unsaved and "^" when on the stage.
func editorRowsOf(v sidebarView) []string {
	var out []string
	for _, b := range v.blocks {
		for _, r := range blockRows(b, b.sessions) {
			if r.kind != rowEditor {
				continue
			}
			s := r.editor.name()
			if r.editor.dirty {
				s += "*"
			}
			if r.editor.shown {
				s += "^"
			}
			out = append(out, s)
		}
	}
	return out
}

func TestEveryOpenedFileHangsItsOwnRowInTheOrderOpened(t *testing.T) {
	m := editorModel(t)
	for _, rel := range []string{"src/a.go", "README.md", "b.go"} {
		m.openEditor("/repo", fileNode(rel))
	}
	m.markEditorDirty("/repo", "/repo/README.md", true)
	view := func() []string { return editorRowsOf(m.sidebarBlocks(sidebarFilter{})) }
	if got, want := view(), []string{"a.go", "README.md*", "b.go^"}; !slices.Equal(got, want) {
		t.Fatalf("editor rows %v, want %v", got, want)
	}
	m.openEditor("/repo", fileNode("src/a.go"))
	if got, want := view(), []string{"a.go^", "README.md*", "b.go"}; !slices.Equal(got, want) {
		t.Fatalf("editor rows %v after a.go opened again, want %v: its row lit, no second one", got, want)
	}
}

func TestClosingTheFileOnTheStageShowsItsNeighbourAndTheLastLeavesTheStage(t *testing.T) {
	m := editorModel(t)
	for _, rel := range []string{"a.go", "b.go", "c.go"} {
		m.openEditor("/repo", fileNode(rel))
	}
	m.showEditor(editorRef{"/repo", "/repo/b.go"})
	view := func() []string { return editorRowsOf(m.sidebarBlocks(sidebarFilter{})) }
	m.closeEditor(editorRef{"/repo", "/repo/b.go"})
	if got, want := view(), []string{"a.go", "c.go^"}; !slices.Equal(got, want) {
		t.Fatalf("rows %v after closing b.go, want %v: the one after it on the stage", got, want)
	}
	m.closeEditor(editorRef{"/repo", "/repo/c.go"})
	if got, want := view(), []string{"a.go^"}; !slices.Equal(got, want) {
		t.Fatalf("rows %v after closing the last row's file, want %v: the one before it", got, want)
	}
	m.setActive(t.Context(), "a1")
	m.closeEditor(editorRef{"/repo", "/repo/a.go"})
	if got := m.editorShown(); got != "" {
		t.Fatalf("editor shown %q after its last file closed, want none", got)
	}
}

func TestClosingAFileOffTheStageLeavesTheStageAlone(t *testing.T) {
	m := editorModel(t)
	m.openEditor("/repo", fileNode("a.go"))
	m.openEditor("/repo", fileNode("b.go"))
	m.closeEditor(editorRef{"/repo", "/repo/a.go"})
	if got := m.editorFileShown(); got != (editorRef{"/repo", "/repo/b.go"}) {
		t.Fatalf("stage shows %+v, want b.go still", got)
	}
}

func TestPickingASessionTakesTheEditorOffTheStageAndTheNodeBringsItBack(t *testing.T) {
	m := editorModel(t)
	m.openEditor("/repo", fileNode("a.go"))
	m.setActive(t.Context(), "a1")
	if got := m.editorShown(); got != "" {
		t.Fatalf("editor shown %q after a session was picked, want none", got)
	}
	m.showEditor(editorRef{"/repo", "/repo/a.go"})
	if got := m.editorShown(); got != "/repo" {
		t.Fatalf("editor shown %q after its node was picked, want /repo", got)
	}
	m.closeEditor(editorRef{"/repo", "/repo/a.go"})
	if got, nodes := m.editorShown(), editorsOf(m.sidebarBlocks(sidebarFilter{})); got != "" || len(nodes) != 0 {
		t.Fatalf("after Close: shown %q, nodes %v; want neither", got, nodes)
	}
}

func TestTheRailDrawsTheEditorNode(t *testing.T) {
	b := blockView{sessions: []sessionView{treeSession("a", "", "/repo")}, editors: map[string][]editorNode{"a": {fileNode("a.go")}}}
	items := railRows(b)
	if len(items) != 2 || items[1].kind != railEditor || items[1].path != "/repo" {
		t.Fatalf("rail items %+v, want the session then /repo's editor", items)
	}
}

// editorFrames is the open sidebar over editorModel with /repo's editor
// holding a.go, and the action of the last frame.
func editorFrames(t *testing.T) (*model, *frameRig, *sidebarAction) {
	t.Helper()
	m := editorModel(t)
	m.openEditor("/repo", fileNode("src/a.go"))
	m.setActive(t.Context(), "a2")
	root := new(ui.Root)
	s := newSidebar(root)
	s.open = true
	act := new(sidebarAction)
	r := newFrameRig(image.Pt(400, 700), func(gtx C, th *ui.Theme) {
		root.Layout(gtx, func(gtx C) D {
			_, a := s.layout(gtx, th, m, active(m))
			if a.editor != (editorRef{}) || a.editorClose != (editorRef{}) || a.editorCloseOthers != (editorRef{}) || a.activate != "" {
				*act = a
			}
			return D{Size: gtx.Constraints.Max}
		})
	})
	return m, r, act
}

func TestTheEditorNodeOpensTheEditorInTheFrameThatTookTheClick(t *testing.T) {
	_, r, act := editorFrames(t)
	r.clickLabel(t, "a.go")
	if act.editor != (editorRef{"/repo", "/repo/src/a.go"}) {
		t.Fatalf("act %+v, want /repo's editor shown", *act)
	}
	*act = sidebarAction{}
	r.clickLabel(t, "A two")
	if act.activate != "a2" {
		t.Fatalf("act %+v, want the session picked", *act)
	}
}

func TestTheEditorNodesMenuClosesIt(t *testing.T) {
	_, r, act := editorFrames(t)
	r.settle(t)
	at := r.at(t, "a.go")
	r.hover(at)
	r.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	r.frame()
	clickEntry(r, t, i18n.T("sidebar.editorRow.close"))
	if act.editorClose != (editorRef{"/repo", "/repo/src/a.go"}) {
		t.Fatalf("act %+v, want a.go closed", *act)
	}
}

// clickEntry clicks the menu entry labelled label halfway down its label,
// clear of the row the menu opened over.
func clickEntry(r *frameRig, t *testing.T, label string) {
	t.Helper()
	r.settle(t)
	for _, n := range r.nodes() {
		if n.Desc.Label == label {
			b := n.Desc.Bounds
			r.click(t, f32.Pt(float32(b.Min.X+4), float32(b.Min.Y+b.Dy()/2)))
			return
		}
	}
	t.Fatalf("nothing drawn as %q:\n%s", label, r.drawn())
}

// openRowMenu opens the context menu of the row labelled name.
func openRowMenu(r *frameRig, t *testing.T, name string) {
	t.Helper()
	r.settle(t)
	at := r.at(t, name)
	r.hover(at)
	r.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	r.frame()
}

func TestTheEditorRowsMenuClosesTheOthers(t *testing.T) {
	_, r, act := editorFrames(t)
	openRowMenu(r, t, "a.go")
	clickEntry(r, t, i18n.T("sidebar.editorRow.closeOthers"))
	if act.editorCloseOthers != (editorRef{"/repo", "/repo/src/a.go"}) {
		t.Fatalf("act %+v, want every file but a.go closed", *act)
	}
}

func TestTheEditorRowsMenuCopiesThePath(t *testing.T) {
	_, r, _ := editorFrames(t)
	openRowMenu(r, t, "a.go")
	clickEntry(r, t, i18n.T("sidebar.editorRow.copyPath"))
	if got := clipboardText(t, r); got != "/repo/src/a.go" {
		t.Fatalf("copied %q, want a.go's path", got)
	}
}

func TestAMiddleClickOnAnEditorRowClosesItsFile(t *testing.T) {
	_, r, act := editorFrames(t)
	r.settle(t)
	at := r.at(t, "a.go")
	r.hover(at)
	r.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonTertiary, Position: at},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at},
	)
	r.frame()
	if act.editorClose != (editorRef{"/repo", "/repo/src/a.go"}) || act.editor != (editorRef{}) {
		t.Fatalf("act %+v, want a.go closed and not shown", *act)
	}
}

func TestAnEditorRowCarriesNoButton(t *testing.T) {
	_, r, _ := editorFrames(t)
	r.settle(t)
	r.hover(r.at(t, "a.go"))
	r.frame()
	row := r.boxAround(t, "a.go", image.Pt(r.size.X, 48))
	for _, n := range r.nodes() {
		if b := n.Desc.Bounds; n.Desc.Gestures != 0 && b.In(row) && b != row {
			t.Fatalf("a control at %v on the hovered row %v, want the row alone", b, row)
		}
	}
}

// active is the session the sidebar lights: none while the editor is on the
// stage, as sidebarActive has it.
func active(m *model) string {
	if m.editorShown() != "" {
		return ""
	}
	sv, _ := m.activeSession()
	return sv.ID
}

// An editor's node is its file's icon, as the Files tree draws it: a Go file
// paints its color where a file of no known language stays gray.
func TestAnEditorsNodeWearsItsFilesIcon(t *testing.T) {
	colored := func(rel string) bool {
		r := newFrameRig(image.Pt(40, 40), func(gtx C, th *ui.Theme) { editorFileNode(gtx, th, rel, 2*sessionTreeRingR, treeEntry{}) })
		r.frame()
		img := renderRig(t, r)
		for y := range img.Bounds().Dy() {
			for x := range img.Bounds().Dx() {
				p := img.RGBAAt(x, y)
				if int(max(p.R, p.G, p.B))-int(min(p.R, p.G, p.B)) > 60 {
					return true
				}
			}
		}
		return false
	}
	if !colored("cmd/preview.go") {
		t.Error("preview.go's node drew no colored icon")
	}
	if colored("notes.zzz") {
		t.Error("a file of no known language drew a colored node")
	}
}
