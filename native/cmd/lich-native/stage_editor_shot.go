package main

import (
	"flag"
	"path/filepath"
	"strings"
)

var flagEditorFiles = flag.String("editor-files", "", "open files of a session's checkout in the editor at start as <session id>:<file>,<file>…, the last on the stage, for -shot; a trailing * marks one unsaved")

// openShotFiles opens the files -editor-files names, once its session is
// loaded.
func (u *window) openShotFiles() {
	id, files, _ := strings.Cut(*flagEditorFiles, ":")
	u.model.mu.Lock()
	p, _ := u.model.sessionAt(id)
	u.model.mu.Unlock()
	if p == nil || !u.model.setActiveProject(p.ID) {
		return
	}
	u.model.setActive(u.ctx, id)
	sv, ok := u.model.sessionViewOf(id)
	if !ok {
		return
	}
	for raw := range strings.SplitSeq(files, ",") {
		rel, unsaved := strings.CutSuffix(raw, "*")
		u.openInEditor(sv.path, rel, 0, 0, agentNote{})
		if unsaved {
			// shortcut: only the row's dot, the editor holds no edit; type into it when the shot needs its header.
			u.model.markEditorDirty(sv.path, filepath.Join(sv.path, filepath.FromSlash(rel)), true)
		}
	}
	*flagEditorFiles = ""
}
