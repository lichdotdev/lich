package main

import (
	"context"
	"image"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"gioui.org/app"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/gioterm"
	"github.com/lichdotdev/lich/native/i18n"
)

// Files dropped on the terminal land at its prompt as paths. The window gets the files' own
// paths (text/uri-list), so there is no lookup by name, size and mtime: an
// unconfined session takes the paths as they are. A confined one reads only
// its checkout, so anything outside it is uploaded to /drop and pasted as the
// copy's path with the backend's notice under it. /drop takes bytes, not a
// path, so the confined agent holding LICH_TOKEN cannot use it to copy a file
// it names (internal/drop Attach says why that matters).

// uriListMIME is the type a file manager offers a drag of files as.
const uriListMIME = "text/uri-list"

// maxDropUpload matches internal/drop's maxUpload, past which the backend
// refuses the copy anyway.
const maxDropUpload = 32 << 20

// parseURIList reads an RFC 2483 text/uri-list into local paths: one URI per
// CRLF line, # lines are comments, and only file:// URIs name something a
// session can open. A file URI with a host other than localhost is another
// machine's file and is skipped with the rest.
func parseURIList(data string) []string {
	var paths []string
	for line := range strings.SplitSeq(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		u, err := url.Parse(line)
		if err != nil || u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") || u.Path == "" {
			continue
		}
		paths = append(paths, filepath.FromSlash(windowsDrive(u.Path)))
	}
	return paths
}

// windowsDrive drops the slash file:///C:/x leaves before a drive letter.
func windowsDrive(p string) string {
	if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		return p[1:]
	}
	return p
}

// dropTarget is the session a drop lands on: whether it is confined, the
// checkout that bounds what a confined one reads, the id its copies are
// kept under, and the name of the server it runs on, "" on this computer.
// upload is where a copy goes, the session's /drop when nil; a channel's
// drop has the channel's id and uploadToChannel, every file a copy.
type dropTarget struct {
	sessionID string
	checkout  string
	confined  bool
	host      string
	upload    dropUpload
}

// dropUpload stores one file's bytes under id: (*backend.Client).UploadDrop
// or UploadChannelDrop.
type dropUpload func(c *backend.Client, ctx context.Context, id, name string, body io.Reader) (backend.Attachment, error)

// uploadToChannel puts a file in a channel's own folder.
var uploadToChannel dropUpload = (*backend.Client).UploadChannelDrop

// dropResult is a resolved drop: the paths to paste, in drop order, the
// backend's notices for the ones that are copies, and what yielded no path.
// files are the paths with their notices, as a chat attaches them.
type dropResult struct {
	paths, notices, skipped []string
	files                   []backend.Attachment
}

// resolveDrop turns dropped paths into what the session can open. A session
// on a server reads none of this computer's paths, so every file is copied
// there.
func resolveDrop(ctx context.Context, up *backend.Client, target dropTarget, dropped []string) dropResult {
	var r dropResult
	remote := backend.ServerOf(target.sessionID) != ""
	for _, path := range dropped {
		name := filepath.Base(path)
		info, err := os.Stat(path)
		switch {
		case err != nil:
			r.skipped = append(r.skipped, skippedDrop(name, err.Error()))
		case remote && info.IsDir():
			r.skipped = append(r.skipped, skippedDrop(name, i18n.T("terminal.dropFiles.folderRemote", i18n.Args{"name": target.host})))
		case !remote && (!target.confined || under(target.checkout, path)):
			r.paths = append(r.paths, path)
			r.files = append(r.files, backend.Attachment{Path: path})
		case info.IsDir():
			// The confined half of a folder refusal: the other half, a folder
			// not found, cannot happen with a real path.
			r.skipped = append(r.skipped, skippedDrop(name, i18n.T("terminal.dropFiles.folderConfined")))
		case info.Size() > maxDropUpload:
			r.skipped = append(r.skipped, i18n.T("terminal.terminalDrop.tooLarge", i18n.Args{"name": name, "size": maxDropUpload >> 20}))
		default:
			a, err := uploadDropped(ctx, up, target, path)
			if err != nil {
				r.skipped = append(r.skipped, skippedDrop(name, err.Error()))
				continue
			}
			r.paths, r.notices = append(r.paths, a.Path), append(r.notices, a.Notice)
			r.files = append(r.files, a)
		}
	}
	return r
}

// skippedDrop is a dropped file that yielded no path, with why.
func skippedDrop(name, reason string) string {
	return i18n.T("terminal.terminalDrop.skipped", i18n.Args{"name": name, "reason": reason})
}

func uploadDropped(ctx context.Context, up *backend.Client, target dropTarget, path string) (backend.Attachment, error) {
	f, err := os.Open(path)
	if err != nil {
		return backend.Attachment{}, err
	}
	defer f.Close()
	upload := target.upload
	if upload == nil {
		upload = (*backend.Client).UploadDrop
	}
	return upload(up.For(target.sessionID), ctx, target.sessionID, filepath.Base(path), f)
}

// under reports whether path is inside root, as internal/drop under does:
// cleaned, not resolved through symlinks.
func under(root, path string) bool {
	if root == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// terminalDrop follows a file drag across the window. rects are the
// terminals' last drawn bounds in window pixels, one per session on screen,
// so a drag over the sidebar or the footer neither lights nor lands.
type terminalDrop struct {
	mu    sync.Mutex
	rects map[string]image.Rectangle
	// files is whether the drag in progress offers text/uri-list: text
	// dragged from another app carries none and the terminal leaves it
	// alone. Only DropEnter lists the types, so it is kept for the moves.
	files bool
	// over is the session whose terminal the drag is over, "" for none.
	over string
}

// reset forgets the terminals drawn last frame, before this one adds its own.
func (d *terminalDrop) reset() {
	d.mu.Lock()
	clear(d.rects)
	d.mu.Unlock()
}

// add records where session's terminal was drawn this frame.
func (d *terminalDrop) add(session string, r image.Rectangle) {
	d.mu.Lock()
	if d.rects == nil {
		d.rects = map[string]image.Rectangle{}
	}
	d.rects[session] = r
	d.mu.Unlock()
}

// hinting reports whether a file drag is over session's terminal.
func (d *terminalDrop) hinting(session string) bool {
	over := d.overSession()
	return over != "" && over == session
}

func (d *terminalDrop) overSession() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.over
}

// handle follows one drag event and answers the session and paths of a drop
// that landed on a terminal, nil paths for anything else.
func (d *terminalDrop) handle(e app.DropEvent) (string, []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch e.Kind {
	case app.DropEnter:
		d.files = slices.Contains(e.Types, uriListMIME)
		d.over = d.under(e)
	case app.DropMove:
		d.over = d.under(e)
	case app.DropLeave:
		d.files, d.over = false, ""
	case app.DropDrop:
		d.files, d.over = false, ""
		if session := d.at(e); e.Type == uriListMIME && session != "" {
			return session, parseURIList(string(e.Data))
		}
	}
	return "", nil
}

// under is the session a drag offering files is over.
func (d *terminalDrop) under(e app.DropEvent) string {
	if !d.files {
		return ""
	}
	return d.at(e)
}

func (d *terminalDrop) at(e app.DropEvent) string {
	p := e.Position.Round()
	for session, r := range d.rects {
		if p.In(r) {
			return session
		}
	}
	return ""
}

// serverFileLink is the path a file:// link names, for a server's terminal.
// Tools there print their own hostname in it (ls --hyperlink, rustc, gcc), so
// whatever host it names, the path is the server's.
func serverFileLink(link string) (gioterm.CodeRef, bool) {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "file" || u.Path == "" {
		return gioterm.CodeRef{}, false
	}
	return gioterm.CodeRef{Path: u.Path}, true
}
