package main

import (
	"context"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

func (u *window) newArtifactsTab() *artifactsTab {
	t := newArtifactsTab(&u.model.artifacts)
	t.peers = u.model.projectPeers
	t.load = u.loadArtifact
	t.open = u.openArtifact
	t.stage = u.openArtifactInEditor
	t.headed = func(session string) bool { st, _ := u.model.browserState(session); return st.Open && st.Headed }
	t.onStage = u.model.pageShown
	t.address = func(session string) string { st, _ := u.model.browserState(session); return pageURL(st) }
	t.back = func(session string) {
		u.sendBrowser(session, "back", func(ctx context.Context) error { return u.client.For(session).BrowserNav(ctx, session, "back", "") })
	}
	t.page = u.dockPage
	t.typing = func(gtx C, session string) bool {
		p, ok := u.browserPanes[session]
		return ok && p.holdsKeys(gtx)
	}
	t.newViewer = u.newArtifactViewer
	t.preview = u.previewArtifact
	t.attach = u.attachArtifact
	t.reveal = u.revealFolder
	return t
}

// loadArtifact loads artifact name of session from in session's browser,
// starting it when the session has none.
func (u *window) loadArtifact(session, from, name string) {
	u.sendBrowser(session, "open", func(ctx context.Context) error { return u.client.For(session).OpenArtifact(ctx, session, from, name) })
}

// openArtifact loads artifact name of session from in session's browser and
// puts the browser on the stage.
func (u *window) openArtifact(session, from, name string) {
	u.loadArtifact(session, from, name)
	u.openBrowser(session)
}

// newArtifactViewer is an editor of session's checkout for the dock.
func (u *window) newArtifactViewer(session string) *fileEditor {
	view, ok := u.model.sessionViewOf(session)
	if !ok {
		return nil
	}
	e := &u.editors
	f := newFileEditor(e.client, e.invalidate, e.family, e.size, view.path)
	f.edge = artifactEdge
	return f
}

// previewArtifact draws what e holds: a Markdown file rendered, or an image.
func (u *window) previewArtifact(gtx C, th *ui.Theme, root *ui.Root, e *fileEditor) error {
	e.th, e.env = th, editorEnv{root: root, code: u.code, notify: func(t ui.Toast) { u.toaster.Show(t) }}
	e.read()
	if err := e.take(); err != nil {
		return err
	}
	e.watchDisk(gtx)
	e.exits.update(gtx, e.client, e.env.notify, e.root(), e.rel)
	_, err := e.body(gtx, th)
	return err
}

// attachArtifact puts at target's prompt, unsent, its terminal's or its
// chat's composer, the file the backend readies for artifact name of session
// from, as the footer's attach does.
func (u *window) attachArtifact(target, from, name string) {
	go func() {
		a, err := u.client.For(target).AttachArtifact(u.ctx, target, from, name)
		if err == nil && a.Path != "" {
			err = u.attachAtPrompt(u.ctx, target, a)
		}
		if err != nil {
			u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: backend.ErrorText(err)})
		}
	}()
}

// revealFolder opens dir in the system's file manager, as the card's
// Open in › File manager does.
func (u *window) revealFolder(dir string) {
	go func() {
		if err := u.client.OpenFolder(u.ctx, dir); err != nil {
			u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("sidebar.sessionCard.openFolderFailed", i18n.Args{"error": backend.ErrorText(err)})})
		}
	}()
}
