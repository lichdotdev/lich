package main

import (
	"context"
	"regexp"
	"strings"

	"github.com/lichdotdev/lich/native/backend"
	"github.com/lichdotdev/lich/native/i18n"
)

// attachFile is the footer's attach button. The
// picker runs on the backend: a confined session cannot open a file outside
// its checkout, so the call that chooses the file also copies it where the
// session can read it. checkout, not the shell's cwd, because the sandbox is
// built around the spawn directory. A cancelled dialog is no error; a failure
// carries the backend's sentence, which names why a file was refused. put
// puts the file at the prompt. A session on a server picks on this computer,
// the server having no display, and gets a copy there.
func attachFile(ctx context.Context, c *backend.Client, put func(ctx context.Context, id string, a backend.Attachment) error, sessionID, checkout string, sandboxed bool) error {
	var a backend.Attachment
	var err error
	if backend.ServerOf(sessionID) != "" {
		a, err = attachHere(ctx, c, sessionID)
	} else {
		a, err = c.For(sessionID).Attach(ctx, sessionID, checkout, sandboxed)
	}
	if err != nil || a.Path == "" {
		return err
	}
	return put(ctx, sessionID, a)
}

// attachHere picks a file on this computer and uploads it to session
// sessionID's server.
func attachHere(ctx context.Context, c *backend.Client, sessionID string) (backend.Attachment, error) {
	path, err := c.PickFile(ctx, i18n.T("footer.attach.pickTitle"))
	if err != nil || path == "" {
		return backend.Attachment{}, err
	}
	return uploadDropped(ctx, c, dropTarget{sessionID: sessionID}, path)
}

// composeDroppedPaths returns the paths quoted and space-separated as a
// terminal pastes a drop, with a trailing space so what is typed next
// does not run into the last path. Notices, the backend's lines about paths
// that are copies', go under the paths inside the same paste. "" for no paths.
// A server's path is quoted as that server reads it, without the window's
// mark.
func composeDroppedPaths(paths []string, windows bool, notices []string) string {
	if len(paths) == 0 {
		return ""
	}
	quoted := make([]string, len(paths))
	for i, p := range paths {
		quoted[i] = quotePath(backend.IDOf(p), windows)
	}
	line := strings.Join(quoted, " ")
	var lines []string
	for _, n := range notices {
		if n != "" {
			lines = append(lines, n)
		}
	}
	if len(lines) == 0 {
		return bracketedPaste(line + " ")
	}
	return bracketedPaste(line + "\n" + strings.Join(lines, "\n") + "\n")
}

var shellSafePath = regexp.MustCompile(`^[\w@%+=:,./\\-]+$`)

// quotePath keeps a path one argument in whatever shell reads the prompt.
// POSIX closes the quoting to escape a quote; PowerShell, what a Windows
// session runs, doubles it. Mirrors internal/shquote.
func quotePath(path string, windows bool) string {
	if shellSafePath.MatchString(path) {
		return path
	}
	if windows {
		return "'" + strings.ReplaceAll(path, "'", "''") + "'"
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// bracketedPaste wraps text as one paste, which leaves it unsent at the
// prompt. It is a trust boundary: a file name is written by strangers, and an
// ESC[201~ inside it would close the block early and run what follows as
// keys. So, as internal/relay/compose.go sanitize does, \n and \t stay and the
// rest of C0 and DEL go; \r goes too, being a submit in some readers.
func bracketedPaste(text string) string {
	clean := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || (r >= 0x20 && r != 0x7f) {
			return r
		}
		return -1
	}, text)
	return "\x1b[200~" + clean + "\x1b[201~"
}
