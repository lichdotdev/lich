package main

import (
	"path/filepath"
	"slices"
	"testing"

	"gioui.org/layout"

	"github.com/lichdotdev/godemirror"
)

// openFiles opens rels of /repo in the stage editor, one after the other.
func openFiles(u *window, rels ...string) {
	for _, rel := range rels {
		u.openInEditor("/repo", rel, 0, 0, agentNote{})
	}
}

func editorRows(m *model) []string { return editorRowsOf(m.sidebarBlocks(sidebarFilter{})) }

func TestEachOpenFileKeepsItsOwnEditorAcrossSwitches(t *testing.T) {
	u, m := artifactWindow(t)
	openFiles(u, "a.go")
	a := u.shownEditor()
	a.line = 7
	openFiles(u, "b.go")
	if b := u.shownEditor(); b == a || b.rel != "b.go" || a.rel != "a.go" {
		t.Fatalf("b.go opened in %p holding %q, a.go's editor %p holds %q; want two editors", b, b.rel, a, a.rel)
	}
	u.applyEditor(sidebarAction{editor: editorRef{"/repo", filepath.FromSlash("/repo/a.go")}})
	if got := u.shownEditor(); got != a || got.line != 7 {
		t.Fatalf("a.go's row brought back %p at line %d, want its own editor %p where it was", got, got.line, a)
	}
	if got, want := editorRows(m), []string{"a.go^", "b.go"}; !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
}

func TestCtrlWOnTheEditorClosesItsFileNotTheSession(t *testing.T) {
	u, m := artifactWindow(t)
	m.setActive(t.Context(), "a1")
	openFiles(u, "a.go", "b.go")
	if !u.canCloseActive() {
		t.Fatal("Ctrl+W is withheld over the editor because the session behind it is pinned")
	}
	u.hotkeyClose(layout.Context{})
	if got, want := editorRows(m), []string{"a.go^"}; !slices.Equal(got, want) {
		t.Fatalf("rows %v after Ctrl+W, want %v", got, want)
	}
	u.hotkeyClose(layout.Context{})
	if got := m.editorShown(); got != "" || len(m.projects[0].Sessions) != 2 {
		t.Fatalf("after the last file: stage %q, %d sessions; want the session back and none closed", got, len(m.projects[0].Sessions))
	}
}

func TestCloseOthersLeavesOnlyThatFile(t *testing.T) {
	u, m := artifactWindow(t)
	openFiles(u, "a.go", "b.go", "c.go")
	u.applyEditor(sidebarAction{editorCloseOthers: editorRef{"/repo", filepath.FromSlash("/repo/b.go")}})
	if got, want := editorRows(m), []string{"b.go^"}; !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
	if n := len(u.editors.byCheckout["/repo"]); n != 1 {
		t.Fatalf("%d editors left, want b.go's alone", n)
	}
}

func TestGoingToADefinitionOpensItsFileInARowOfItsOwn(t *testing.T) {
	u, m := artifactWindow(t)
	openFiles(u, "a.go")
	from := u.shownEditor()
	from.lspGoTo(godemirror.Location{URI: lspURI(osPath("/repo/pkg/b.go")), Start: godemirror.LineColumn{Line: 4}})
	to := u.shownEditor()
	if to == from || to.rel != "pkg/b.go" || to.line != 5 || from.rel != "a.go" {
		t.Fatalf("definition opened %q at %d in %p (from %p, now %q)", to.rel, to.line, to, from, from.rel)
	}
	from.lspGoTo(godemirror.Location{URI: lspURI(osPath("/usr/lib/go/src/fmt/print.go")), Start: godemirror.LineColumn{Line: 9}})
	if got := u.shownEditor(); !got.reference || got.rel != "print.go" || got.line != 10 {
		t.Fatalf("an outside definition opened %q at %d, reference %v", got.rel, got.line, got.reference)
	}
	if got, want := editorRows(m), []string{"a.go", "b.go", "print.go^"}; !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
}
