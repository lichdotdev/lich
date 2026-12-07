package main

import (
	"path"
	"slices"

	"github.com/lichdotdev/lich/native/backend"
)

// The files open in the stage editor: each checkout's, in the order
// opened, each the row its tree hangs under the checkout, and which of them
// is what the stage shows in place of a session.

// editorNode is what an open file's row shows.
type editorNode struct {
	// path is where the file lies, which names it among the checkout's open
	// files; rel is its path under the folder it was opened from.
	path, rel string
	dirty     bool
	// shown is the file on the stage, which lights its row.
	shown bool
}

func (n editorNode) name() string { return path.Base(n.rel) }

// editorRef is one open file: its checkout and its path.
type editorRef struct{ checkout, path string }

// editorFiles are a checkout's open files, in the order opened, and on the
// one its editor shows.
type editorFiles struct {
	nodes []editorNode
	on    string
}

func (e editorFiles) index(path string) int {
	return slices.IndexFunc(e.nodes, func(n editorNode) bool { return n.path == path })
}

// openEditor puts n on the stage in checkout's editor, adding its row after
// the others unless it is open already.
func (m *model) openEditor(checkout string, n editorNode) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.editors == nil {
		m.editors = map[string]editorFiles{}
	}
	e := m.editors[checkout]
	if e.index(n.path) < 0 {
		e.nodes = append(e.nodes, editorNode{path: n.path, rel: n.rel})
	}
	e.on = n.path
	m.editors[checkout] = e
	m.showEditorLocked(checkout)
}

// showEditor brings an open file back to the stage.
func (m *model) showEditor(ref editorRef) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.editors[ref.checkout]
	if e.index(ref.path) < 0 {
		return
	}
	e.on = ref.path
	m.editors[ref.checkout] = e
	m.showEditorLocked(ref.checkout)
}

func (m *model) showEditorLocked(checkout string) {
	m.editorOn, m.servicesOn, m.shownLayout = checkout, false, ""
}

// markEditorDirty records whether the open file path of checkout holds
// unsaved changes.
func (m *model) markEditorDirty(checkout, path string, dirty bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := m.editors[checkout].index(path); i >= 0 {
		m.editors[checkout].nodes[i].dirty = dirty
	}
}

// closeEditor takes an open file's row out of the tree. The file after it,
// else the one before, takes its place on the stage; the checkout's last
// takes the editor off the stage.
func (m *model) closeEditor(ref editorRef) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.editors[ref.checkout]
	i := e.index(ref.path)
	if i < 0 {
		return
	}
	e.nodes = slices.Delete(e.nodes, i, i+1)
	if len(e.nodes) == 0 {
		delete(m.editors, ref.checkout)
		if m.editorOn == ref.checkout {
			m.editorOn = ""
		}
		return
	}
	if e.on == ref.path {
		e.on = e.nodes[min(i, len(e.nodes)-1)].path
	}
	m.editors[ref.checkout] = e
}

// editorShown is the checkout whose editor is on the stage, "" for none.
func (m *model) editorShown() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.editorOn
}

// editorFileShown is the file on the stage, the zero editorRef for none.
func (m *model) editorFileShown() editorRef {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.editorOn == "" {
		return editorRef{}
	}
	return editorRef{m.editorOn, m.editors[m.editorOn].on}
}

// editorsOf is checkout's open files, the one on the stage shown. Callers
// hold m.mu.
func (m *model) editorsOf(checkout string) []editorNode {
	e := m.editors[checkout]
	nodes := slices.Clone(e.nodes)
	for i := range nodes {
		nodes[i].shown = m.editorOn == checkout && nodes[i].path == e.on
	}
	return nodes
}

// gitOf is the git state of checkout.
func (m *model) gitOf(checkout string) backend.DiffStats {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.git[checkout]
}

// referenceTarget is the session of the shown project a reference to a file of
// checkout goes to: the active one when it runs there, else the first that
// does, "" for none.
func (m *model) referenceTarget(checkout string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.shownProject()
	if p == nil {
		return ""
	}
	in := func(s backend.Session) bool { return sessionPath(*p, s) == checkout }
	if i := slices.IndexFunc(p.Sessions, func(s backend.Session) bool { return s.ID == m.active }); i >= 0 && in(p.Sessions[i]) {
		return m.active
	}
	if i := slices.IndexFunc(p.Sessions, in); i >= 0 {
		return p.Sessions[i].ID
	}
	return ""
}

// isFocused is whether the window has the user's focus.
func (m *model) isFocused() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.focused
}
