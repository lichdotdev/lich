package main

// The window's side of the stage editor: one editor per open file, what
// opens one (the Code tab, a path Ctrl+clicked in a terminal, an agent's
// show_code, a definition), a row's Show and Close, and the saves leaving an
// editor makes: another file, another session or row, Close, the window
// losing the focus. Only a save that failed, or a disk change nobody decided
// on, asks before a file is closed.

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"sync"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

type stageEditors struct {
	client     *backend.Client
	invalidate func()
	family     string
	size       unit.Sp
	// dirty hears an editor start or stop holding unsaved changes, and saved
	// a save that landed in a checkout.
	dirty func(checkout, path string, dirty bool)
	saved func(checkout string)
	// quit closes a file, dropping what it has not saved when discard.
	quit func(ref editorRef, discard bool)
	// goTo opens file rel of dir ("" for the checkout's) in checkout, and
	// points its editor with open.
	goTo func(checkout, dir, rel string, open func(*fileEditor))
	// byCheckout are the open files' editors by checkout, then by path.
	byCheckout map[string]map[string]*fileEditor
	ask        unsavedAsk
	// shown is the file on the stage last frame.
	shown editorRef
	// pending are the checkouts a session wrote to since the last frame,
	// heard off the UI goroutine.
	mu      sync.Mutex
	pending map[string]bool
}

// unsavedAsk is Save / Discard / Cancel over an editor's unsaved changes,
// with then what Save or Discard leads to.
type unsavedAsk struct {
	open                  bool
	editor                *fileEditor
	then                  func()
	state                 ui.DialogState
	save, discard, cancel ui.Clickable
}

// of is the editor of file rel of dir ("" for the checkout's) open in
// checkout, made the first time, and its path.
func (s *stageEditors) of(checkout, dir, rel string) (*fileEditor, string) {
	root := dir
	if root == "" {
		root = checkout
	}
	path := filepath.Join(root, filepath.FromSlash(rel))
	if f, ok := s.byCheckout[checkout][path]; ok {
		return f, path
	}
	if s.byCheckout == nil {
		s.byCheckout = map[string]map[string]*fileEditor{}
	}
	if s.byCheckout[checkout] == nil {
		s.byCheckout[checkout] = map[string]*fileEditor{}
	}
	f := newFileEditor(s.client, s.invalidate, s.family, s.size, checkout)
	f.onDirty = func() { s.dirty(checkout, path, f.dirty) }
	f.onSaved = func() { s.saved(checkout) }
	f.onQuit = func(discard bool) { s.quit(editorRef{checkout, path}, discard) }
	f.goTo = func(dir, rel string, open func(*fileEditor)) { s.goTo(checkout, dir, rel, open) }
	s.byCheckout[checkout][path] = f
	return f, path
}

// all runs do on every open file's editor.
func (s *stageEditors) all(do func(*fileEditor)) {
	for _, files := range s.byCheckout {
		for _, f := range files {
			do(f)
		}
	}
}

func (s *stageEditors) setFont(family string, size unit.Sp) {
	s.family, s.size = family, size
	s.all(func(f *fileEditor) { f.setFont(family, size) })
}

// touched hears a session write to checkout; the editor reads its file
// again on the next frame.
func (s *stageEditors) touched(checkout string) {
	s.mu.Lock()
	if s.pending == nil {
		s.pending = map[string]bool{}
	}
	s.pending[checkout] = true
	s.mu.Unlock()
	s.invalidate()
}

// takeTouched has every editor of a checkout touched since the last frame
// read its file again.
func (s *stageEditors) takeTouched() {
	s.mu.Lock()
	pending := s.pending
	s.pending = nil
	s.mu.Unlock()
	for checkout := range pending {
		for _, f := range s.byCheckout[checkout] {
			f.recheck()
		}
	}
}

// recheckAll has every editor read its file again: the window came back,
// and anything may have written meanwhile.
func (s *stageEditors) recheckAll() { s.all((*fileEditor).recheck) }

// saveThen saves f, then runs then; it asks first while f's text is one a
// save cannot simply write (mustAsk).
func (s *stageEditors) saveThen(f *fileEditor, then func()) {
	if f.mustAsk() {
		s.ask = unsavedAsk{open: true, editor: f, then: then}
		return
	}
	f.startSave(then, false)
}

// follow saves the file that left the stage since the last frame: another
// file, a session, another row or another project took its place.
func (s *stageEditors) follow(shown editorRef) {
	if shown == s.shown {
		return
	}
	if f, ok := s.byCheckout[s.shown.checkout][s.shown.path]; ok {
		f.flush(nil)
	}
	s.shown = shown
}

// leaveComments shuts the comment boxes pressed outside of, and those off the
// screen, which hear no press: another file, a session or a screen took the
// editor's place. It runs before anything drawn can send the batch.
func (s *stageEditors) leaveComments(gtx C) {
	s.all(func(f *fileEditor) {
		if f.comment != nil && (!f.laid || f.comment.pressedOutside(gtx)) {
			f.leaveComment()
		}
		f.laid = false
	})
}

// flushAll saves every editor: the window lost the focus.
func (s *stageEditors) flushAll() { s.all(func(f *fileEditor) { f.flush(nil) }) }

// layoutAsk draws the question while it is open and runs the answer.
func (s *stageEditors) layoutAsk(gtx C, th *ui.Theme, root *ui.Root) {
	s.takeTouched()
	// A save asked for from the question lands here when its editor is off
	// the stage, and what waited on it runs.
	s.all((*fileEditor).takeSave)
	a := &s.ask
	if !a.open && !a.state.Animating(gtx) {
		return
	}
	switch {
	case a.save.Clicked(gtx):
		a.open = false
		a.editor.startSave(a.then, true)
	case a.discard.Clicked(gtx):
		a.open = false
		a.then()
	case a.cancel.Clicked(gtx):
		a.open = false
	}
	pop := th.On(th.Popover)
	cancel := pop.Button(&a.cancel, i18n.T("common.action.cancel"))
	cancel.Variant = ui.VariantGhost
	discard := pop.Button(&a.discard, i18n.T("dock.editor.discard"))
	discard.Variant = ui.VariantDestructive
	save := pop.Button(&a.save, i18n.T("dock.editor.save"))
	name := ""
	if a.editor != nil {
		name = path.Base(a.editor.rel)
	}
	d := th.Dialog(&a.state, a.open, i18n.T("dock.editor.unsavedTitle", i18n.Args{"name": name}), i18n.T("dock.editor.unsavedDescription"))
	d.Actions, d.Root = []layout.Widget{cancel.Layout, discard.Layout, save.Layout}, root
	if d.Layout(gtx) {
		a.open = false
	}
}

// openInEditor puts rel of checkout on the stage, on lines line to end. A
// file in conflict goes to the Review's resolver instead, as from its card.
func (u *window) openInEditor(checkout, rel string, line, end int, note agentNote) {
	if slices.Contains(u.model.gitOf(checkout).Conflicted, rel) {
		u.git.reveal()
		u.review.resolveNext = rel
		u.model.invalidate()
		return
	}
	u.stageFile(checkout, "", rel, func(f *fileEditor) { f.open(rel, line, end, note) })
}

// openArtifactInEditor puts the agent's Markdown file f of session's folder
// on the stage in session's checkout editor, read only.
func (u *window) openArtifactInEditor(session string, f backend.Artifact) {
	view, ok := u.model.sessionViewOf(session)
	if !ok {
		return
	}
	dir, name := filepath.Dir(f.Path), filepath.Base(f.Path)
	u.stageFile(view.path, dir, name, func(e *fileEditor) { e.openArtifact(dir, name) })
}

// stageFile puts file rel on the stage in its own editor among checkout's
// open files: dir is where a file outside the checkout lives, "" for the
// checkout's own. open points the editor at it.
func (u *window) stageFile(checkout, dir, rel string, open func(*fileEditor)) {
	f, path := u.editors.of(checkout, dir, rel)
	open(f)
	u.model.openEditor(checkout, editorNode{path: path, rel: rel})
	u.uncoverStage()
	u.model.invalidate()
}

// applyEditor carries out what an editor row asked: show its file, close
// it, or close the others, asking first about unsaved changes.
func (u *window) applyEditor(act sidebarAction) {
	if ref := act.editor; ref != (editorRef{}) {
		u.uncoverStage()
		u.model.showEditor(ref)
		if f, ok := u.editors.byCheckout[ref.checkout][ref.path]; ok {
			f.focus = true
			f.recheck()
		}
		u.model.invalidate()
	}
	if ref := act.editorClose; ref != (editorRef{}) {
		u.closeEditor(ref, false)
	}
	if ref := act.editorCloseOthers; ref != (editorRef{}) {
		var others []editorRef
		for path := range u.editors.byCheckout[ref.checkout] {
			if path != ref.path {
				others = append(others, editorRef{ref.checkout, path})
			}
		}
		u.closeEditors(others)
	}
}

// closeEditors closes refs one after the other, so that each question about
// unsaved changes waits on the one before; Cancel stops the rest.
func (u *window) closeEditors(refs []editorRef) {
	if len(refs) > 0 {
		u.closeEditorThen(refs[0], false, func() { u.closeEditors(refs[1:]) })
	}
}

// closeEditor closes an open file, asking first about unsaved changes, or
// dropping them when discard.
func (u *window) closeEditor(ref editorRef, discard bool) { u.closeEditorThen(ref, discard, func() {}) }

func (u *window) closeEditorThen(ref editorRef, discard bool, then func()) {
	f, ok := u.editors.byCheckout[ref.checkout][ref.path]
	closeIt := func() {
		if ok {
			f.leaveComment()
			f.vimOff()
			f.lspOff()
		}
		delete(u.editors.byCheckout[ref.checkout], ref.path)
		u.model.closeEditor(ref)
		u.model.invalidate()
		then()
	}
	if !ok || discard {
		closeIt()
		return
	}
	u.editors.saveThen(f, closeIt)
}

// shownEditor is the editor of the file on the stage, nil for none.
func (u *window) shownEditor() *fileEditor {
	ref := u.model.editorFileShown()
	return u.editors.byCheckout[ref.checkout][ref.path]
}

// editorIsland draws the file on the stage over the island, its code in a
// well of its own.
func (u *window) editorIsland(gtx C, v stageView) error {
	f := u.shownEditor()
	if f == nil {
		return nil
	}
	fill := u.islandColor(v)
	th := u.theme.On(fill)
	code := u.code
	// The well paints its ground and the backdrop over it; the editor paints
	// its own in that color with no alpha, which lets the dots through, and
	// still mixes its selection and line tints over the color.
	ground := u.theme.Over(u.theme.Background)
	ground.A = 0
	code.Background, code.GutterBackground = ground, ground
	id := u.model.referenceTarget(v.editor)
	inject := func(string) bool { return false }
	if id != "" {
		inject = u.injector(id)
	}
	return f.layout(gtx, th, editorEnv{backdrop: u.editorBackdrop, root: &u.root, code: code, inject: inject, comments: &u.comments, batch: &u.dock.code.batch, submit: u.tellSent(id, u.terms.submitter(id)), steer: u.tellSent(id, u.terms.steerer(id)), notify: func(t ui.Toast) { u.toaster.Show(t) }, vim: u.vimHost(), lsp: u.lspHost(),
		relative: u.settings.editor.prefs.relative,
		end:      func(gtx C) D { return u.dockOffer(gtx, th, ui.Space(2)) }})
}

// tellSent is submit with a toast once session id took the comments: the file
// covers the session they went to.
func (u *window) tellSent(id string, submit func(api.RequestOptions, func(error)) bool) func(api.RequestOptions, func(error)) bool {
	return func(req api.RequestOptions, done func(error)) bool {
		return submit(req, func(err error) {
			if sv, ok := u.model.sessionViewOf(id); ok && err == nil {
				u.toaster.Show(ui.Toast{Variant: ui.ToastSuccess, Title: i18n.T("diff.commentBatch.sent", i18n.Args{"count": len(req.Items), "name": sv.Label}),
					Action: &ui.ToastButton{Label: i18n.T("dock.showCode.show"), OnClick: func() { u.focusSession(sv.projectID, id) }}})
			}
			done(err)
		})
	}
}

// vimHost is the Neovim behind the editors, nil while Vim is off.
func (u *window) vimHost() *vimHost {
	if !u.settings.editor.prefs.vim {
		return nil
	}
	if u.vim == nil {
		u.vim = newVimHost(u.editors.invalidate)
	}
	return u.vim
}

func (u *window) lspHost() *lspHost {
	if u.lsp == nil {
		u.lsp = newLspHost(u.editors.invalidate)
	}
	return u.lsp
}

// vimRunning is whether a Neovim runs behind the editors, which Restart
// Neovim restarts.
func (u *window) vimRunning() bool { return u.settings.editor.prefs.vim && u.vim != nil }

// editVimConfig opens the person's Neovim config in the editor of the
// active session's checkout, or of the shown project with none, writing an
// empty one first where there is none; saving it restarts Neovim.
func (u *window) editVimConfig(path string) {
	checkout := u.editorCheckout()
	if checkout == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("dock.editor.vimConfigFailed"), Description: err.Error()})
		return
	}
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644); err == nil {
		_ = f.Close()
	} else if !os.IsExist(err) {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("dock.editor.vimConfigFailed"), Description: err.Error()})
		return
	}
	dir, name := filepath.Dir(path), filepath.Base(path)
	u.stageFile(checkout, dir, name, func(e *fileEditor) { e.openOutside(dir, name) })
}

// editorCheckout is the checkout whose editor a file from outside opens in:
// the active session's, else the shown project's.
func (u *window) editorCheckout() string {
	if sv, ok := u.model.activeSession(); ok {
		return sv.path
	}
	u.model.mu.Lock()
	defer u.model.mu.Unlock()
	if p := u.model.shownProject(); p != nil {
		return p.Path
	}
	return ""
}
