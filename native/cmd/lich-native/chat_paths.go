package main

// The paths an agent writes in code in its answers, which read as files and
// open on a click: a file in the stage editor, a picture on the picture
// screen, a folder unfolded in the dock's Code tab.

import (
	"context"
	"image"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/gioterm"
	"github.com/lichdotdev/lich/native/i18n"
	"github.com/lichdotdev/lich/native/ui"
	"github.com/lichdotdev/lich/native/ui/markdown"
)

// chatFiles is a checkout's listing as an answer's paths are looked up in it.
type chatFiles struct {
	files []string
	// listed is each file, and dirs each folder over one.
	listed, dirs map[string]bool
	// tails is the files a path not listed as written is the tail of, by the
	// path as written: the match walks the whole listing.
	tails map[string][]string
}

func readChatFiles(ctx context.Context, client *backend.Client, checkout string) (*chatFiles, error) {
	l, err := client.For(checkout).Tree(ctx, checkout)
	if err != nil {
		return nil, err
	}
	return newChatFiles(l.Files), nil
}

func newChatFiles(files []string) *chatFiles {
	f := &chatFiles{files: files, listed: map[string]bool{}, dirs: map[string]bool{}, tails: map[string][]string{}}
	for _, file := range files {
		f.listed[file] = true
		for d := path.Dir(file); d != "." && !f.dirs[d]; d = path.Dir(d) {
			f.dirs[d] = true
		}
	}
	return f
}

// links says whether written names a file or a folder of checkout, the way a
// terminal's path:line is found: as a path from the checkout, or for a file
// as the tail of listed ones.
func (f *chatFiles) links(checkout, written string) bool {
	rel, ok := codeRefRel(checkout, written)
	if !ok {
		return false
	}
	if f.listed[rel] || f.dirs[rel] {
		return true
	}
	if strings.HasSuffix(written, "/") {
		return false
	}
	return len(f.matches(checkout, written)) > 0
}

func (f *chatFiles) matches(checkout, written string) []string {
	hits, seen := f.tails[written]
	if !seen {
		hits = codeRefMatches(f.files, checkout, gioterm.CodeRef{Path: written})
		f.tails[written] = hits
	}
	return hits
}

// resolve is what written, a path links takes, names in checkout: the path
// from it, and whether that is a folder. A tail several files end in stays as
// written.
func (f *chatFiles) resolve(checkout, written string) (rel string, dir bool) {
	rel, _ = codeRefRel(checkout, written)
	switch {
	case f.listed[rel]:
	case f.dirs[rel]:
		return rel, true
	default:
		if hits := f.matches(checkout, written); len(hits) == 1 {
			return hits[0], false
		}
	}
	return rel, false
}

// chatPaths is what makes the paths of sv's answers links this frame. The
// listing is read again as the conversation grows, since a turn writes the
// files its answer names.
func (u *window) chatPaths(p *chatPane, sv sessionView, items int) *markdown.Paths {
	if p.files.invalidate == nil {
		p.files.invalidate = u.model.invalidate
	}
	checkout := sv.path
	key := ""
	if checkout != "" {
		key = checkout + " " + strconv.Itoa(items)
	}
	p.files.want(key, checkout, func(ctx context.Context) (*chatFiles, error) { return readChatFiles(ctx, u.client, checkout) })
	files, _, _ := p.files.get()
	artifacts := func() string { return u.artifactFolder(p, sv.ID) }
	resolve := func(written string) (chatShot, bool) { return resolveShot(files, checkout, artifacts, written) }
	p.resolve, p.resolveAs = resolve, sv.ID
	find := func(written string) (string, bool) {
		file, _ := markdown.SplitLine(written)
		return files.resolve(checkout, file)
	}
	open := func(written string) {
		file, line := markdown.SplitLine(written)
		rel, dir := files.resolve(checkout, file)
		switch {
		case dir:
			u.unfoldFolder(sv, rel)
		case previewKindOf(rel) == blobImage && files.listed[rel]:
			u.openPicture(p, sv.ID, newChatShot(checkout, rel))
		default:
			u.followCodeRef(sv.ID, gioterm.CodeRef{Path: file, Line: line})
		}
	}
	return &markdown.Paths{
		Version: files,
		Link:    func(written string) bool { return files != nil && files.links(checkout, written) },
		Resolve: find,
		Open:    open,
		Menu: func(written string, at image.Rectangle) func() bool {
			rel, dir := find(written)
			var entries []ui.MenuEntry
			if !dir {
				entries = append(entries, ui.MenuEntry{Label: i18n.T("chat.links.open"), Icon: icToolRead, OnClick: func() { open(written) }})
			}
			// a tail several files end in names none of them
			if files.listed[rel] || dir {
				entries = append(entries,
					ui.MenuEntry{Label: i18n.T("chat.links.showInCode"), Icon: icDockCode, OnClick: func() { u.showInCode(sv, rel, dir) }},
					u.copyEntry(i18n.T("chat.links.copyPath"), ownPath(checkout, rel)))
			}
			return u.openLinkMenu(entries, at)
		},
		Shots: func(gtx C, th *ui.Theme, written []string) D { return u.chatShots(gtx, th, p, sv.ID, resolve, written) },
	}
}

// openPicture shows shot among the pictures of the message being drawn, or
// alone.
func (u *window) openPicture(p *chatPane, session string, shot chatShot) {
	list := p.pictures()
	if list.index(shot.key) < 0 {
		list = messagePictures{{chatShot: shot, session: session}}
	}
	u.viewer.show(list, shot.key)
	u.model.invalidate()
}

// showInCode brings up the dock's Code tab with rel unfolded to, a file marked.
func (u *window) showInCode(sv sessionView, rel string, dir bool) {
	if dir {
		u.unfoldFolder(sv, rel)
		return
	}
	u.unfoldFolder(sv, path.Dir(rel))
	u.dock.code.selected = rel
}

// ownPath is rel of checkout whole, as the checkout's own machine reads it.
func ownPath(checkout, rel string) string {
	if backend.ServerOf(checkout) != "" {
		return path.Join(backend.IDOf(checkout), rel)
	}
	return filepath.Join(checkout, filepath.FromSlash(rel))
}

// unfoldFolder brings sv up if it is not the active session, then the dock's
// Code tab on its checkout with rel and the folders over it unfolded.
func (u *window) unfoldFolder(sv sessionView, rel string) {
	if !u.model.sessionOnScreen(sv.ID) {
		u.focusSession(sv.projectID, sv.ID)
	}
	u.dock.code.unfold(sv.path, rel)
	u.dock.show(dockCode)
}
