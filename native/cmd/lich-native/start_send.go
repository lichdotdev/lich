package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
)

// startKeptToast leads the id of the toast saying where an unsent message of a
// project's start screen is.
const startKeptToast = "start.kept:"

// startFailure is a message whose session the backend refused to open, with
// the id it was to have and why.
type startFailure struct {
	msg    chatMessage
	id     string
	reason string
}

// sendStart opens the session d's box asks for and sends it the box's message.
// One birth at a time: what is typed meanwhile is the new session's already,
// whose id is chosen here.
func (u *window) sendStart(p backend.Project, d *startDraft, from *chatPane, kind string) {
	if d.birth() != "" {
		return
	}
	m := from.composed()
	if m.empty() {
		return
	}
	l := launchRequest{kind: kind, id: newSessionID(p.ID), model: d.model, effort: d.effort}
	next := u.chats.pane(l.id)
	from.clearComposer()
	d.mu.Lock()
	d.born, d.reason = l.id, ""
	d.mu.Unlock()
	go u.startBirth(p, d, next, l, m)
}

func (u *window) startBirth(p backend.Project, d *startDraft, next *chatPane, l launchRequest, m chatMessage) {
	if _, err := u.bear(p, l); err != nil {
		log.Printf("new session: %v", err)
		d.mu.Lock()
		d.born, d.failed = "", &startFailure{m, l.id, backend.ErrorText(err)}
		d.mu.Unlock()
		u.model.invalidate()
		return
	}
	u.showBorn(p.ID, l.id, "")
	d.mu.Lock()
	d.born, d.taken = "", true
	d.mu.Unlock()
	u.sendFirst(next, l.id, m)
}

// sendFirst sends m as session id's first message, its files put where the
// session reads them. What does not go stays in that session's box.
func (u *window) sendFirst(next *chatPane, id string, m chatMessage) {
	files, ok := u.firstFiles(id, m.files)
	m.files = files
	if !ok {
		next.mu.Lock()
		next.unsent = m
		next.mu.Unlock()
		u.model.invalidate()
		return
	}
	u.holdChat(next, id, m)
}

// firstFiles resolves files as a drop on session id would, a pasted image
// always copied to it, and reports whether every one got there.
func (u *window) firstFiles(id string, files []backend.Attachment) ([]backend.Attachment, bool) {
	sv, ok := u.model.sessionViewOf(id)
	if !ok {
		return files, len(files) == 0
	}
	target := dropTarget{sessionID: id, checkout: sv.path, confined: sv.sandbox.Confined, host: u.model.hostOf(id)}
	var resolved []backend.Attachment
	all := true
	for _, f := range files {
		t, pasted := target, u.isPasted(f.Path)
		if pasted {
			// no checkout holds it, so a confined target uploads it
			t.confined, t.checkout = true, ""
		}
		r := u.resolved(t, []string{f.Path})
		resolved = append(resolved, r.files...)
		if len(r.files) == 0 {
			all = false
		} else if pasted {
			u.logErr("remove pasted image", os.Remove(f.Path))
		}
	}
	return resolved, all
}

// holdPasted keeps a pasted image in a folder of the window's until a session
// exists to copy it to.
func (u *window) holdPasted(img clipImage) (backend.Attachment, bool) {
	path, err := u.writePasted(img)
	if err != nil {
		u.toaster.Show(ui.Toast{Variant: ui.ToastError, Title: i18n.T("terminal.drop.notAttached", i18n.Args{"files": skippedDrop(pastedImageBase+img.ext, err.Error())})})
		return backend.Attachment{}, false
	}
	return backend.Attachment{Path: path}, true
}

func (u *window) writePasted(img clipImage) (string, error) {
	s := &u.start.pasted
	s.Lock()
	defer s.Unlock()
	if s.dir == "" {
		dir, err := os.MkdirTemp("", "lich-pasted-")
		if err != nil {
			return "", err
		}
		s.dir = dir
	}
	f, err := os.CreateTemp(s.dir, pastedImageBase+"-*"+img.ext)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(img.data); err != nil {
		return "", err
	}
	return f.Name(), f.Close()
}

func (u *window) isPasted(path string) bool {
	s := &u.start.pasted
	s.Lock()
	defer s.Unlock()
	return s.dir != "" && strings.HasPrefix(path, s.dir+string(filepath.Separator))
}

// takeStart takes what a birth left for the screen: a refused message back
// into from, ahead of what was typed since, or the picks a session took.
func (u *window) takeStart(d *startDraft, from *chatPane) {
	d.mu.Lock()
	failed, taken := d.failed, d.taken
	d.failed, d.taken = nil, false
	if failed != nil {
		// not in startBirth: it may end mid-frame, and the note would be drawn over a box still empty
		d.reason = failed.reason
	}
	d.mu.Unlock()
	if taken {
		d.kind, d.model, d.effort = "", "", ""
		d.asked = ""
	}
	if failed == nil {
		return
	}
	next := u.chats.pane(failed.id)
	from.editor.SetText(next.editor.Text())
	from.attached = next.attached
	next.clearComposer()
	from.restore(failed.msg)
}

// startWatch says where the unsent message of a project's start screen is once
// a session born elsewhere took that screen away.
func (u *window) startWatch() {
	for projectID, d := range u.start.drafts {
		n, name, ok := u.model.sessionCount(projectID)
		if !ok {
			continue
		}
		grew := n > d.sessions
		d.sessions = n
		if !grew || d.birth() != "" || u.chats.pane(startKey(projectID)).boxEmpty() {
			continue
		}
		u.toaster.Show(ui.Toast{ID: startKeptToast + projectID,
			Title:       i18n.T("chat.start.kept", i18n.Args{"project": name}),
			Description: i18n.T("chat.start.keptHint")})
	}
}

// sessionCount is how many sessions project id has open, and its name.
func (m *model) sessionCount(id string) (int, string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.projectByID(id)
	if p == nil {
		return 0, "", false
	}
	return len(p.Sessions), p.Name, true
}
