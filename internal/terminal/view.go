package terminal

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/lichdotdev/lich/internal/sandbox"
)

// viewRecord is what ConfinedView answers from. It only grows, until lich
// exits: a page outlives the process of its session, a chat's restart leaves a
// moment with none, and what a session started may outlive it.
type viewRecord struct {
	mu sync.Mutex
	// confined is whether any session ran in the sandbox.
	confined bool
	// hidden is what the sandbox hid from them, by identity: a session can
	// rename the folders above it.
	hidden []os.FileInfo
	// born is the directories sessions were started in, by path.
	born map[string][]os.FileInfo
}

// start records a session about to start in checkout, which dir names, nil for
// one that could not be read.
func (r *viewRecord) start(dir string, checkout os.FileInfo, confined bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if checkout != nil {
		if r.born == nil {
			r.born = map[string][]os.FileInfo{}
		}
		dir = filepath.Clean(dir)
		r.born[dir] = addDir(r.born[dir], checkout)
	}
	if !confined {
		return nil
	}
	r.confined = true
	return r.hideLocked()
}

// hideLocked adds what the sandbox hides now: a folder made after a session
// started is not among what was hidden from it.
func (r *viewRecord) hideLocked() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	now, err := sandbox.HiddenIn(home)
	for _, dir := range now {
		r.hidden = addDir(r.hidden, dir)
	}
	return err
}

// in is what is hidden and the directories dir named when a session started in
// it, and ok is false when no session ran in the sandbox.
func (r *viewRecord) in(dir string) (hidden, born []os.FileInfo, ok bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.confined {
		return nil, nil, false, nil
	}
	if err := r.hideLocked(); err != nil {
		return nil, nil, true, err
	}
	return slices.Clone(r.hidden), slices.Clone(r.born[filepath.Clean(dir)]), true, nil
}

func addDir(dirs []os.FileInfo, dir os.FileInfo) []os.FileInfo {
	if slices.ContainsFunc(dirs, func(known os.FileInfo) bool { return os.SameFile(known, dir) }) {
		return dirs
	}
	return append(dirs, dir)
}

// errOtherCheckout is a path no session was started in, or one that came to
// name another directory since.
var errOtherCheckout = errors.New("no session was started in the folder this path names now")

// ConfinedView opens the checkout at dir for a reader outside the sandbox,
// without what the sandbox hides, and ok is false when no session ran in it
// since lich started. It answers for any reader and not only for a confined one:
// the pages of a checkout are served on a loopback port, which the sandbox does
// not close. It fails when it cannot tell what is hidden.
func (s *Service) ConfinedView(dir string) (view *sandbox.View, ok bool, err error) {
	hidden, born, ok, err := s.views.in(dir)
	if err != nil {
		slog.Warn("terminal: read what the sandbox hides", "err", err)
		return nil, true, err
	}
	if !ok {
		return nil, false, nil
	}
	for _, checkout := range born {
		root, err := sandbox.OpenSame(dir, checkout)
		if err == nil {
			return sandbox.NewView(root, hidden), true, nil
		}
		slog.Warn("terminal: open a checkout for a page", "dir", dir, "err", err)
	}
	return nil, true, errOtherCheckout
}

// holdsHidden is whether checkout is, or holds, a directory the sandbox hides,
// and true when that cannot be told.
func holdsHidden(checkout os.FileInfo) bool {
	home, err := os.UserHomeDir()
	return err != nil || checkout == nil || sandbox.HoldsHidden(home, checkout)
}

// HoldsHidden is whether session id is set to run confined in a checkout that
// holds a directory the sandbox hides, or held one when it started.
func (s *Service) HoldsHidden(id string) bool {
	started := s.spawnOf(id)
	return started.confined && (started.holdsHidden || holdsHidden(started.checkout))
}
