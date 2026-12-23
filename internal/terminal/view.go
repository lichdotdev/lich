package terminal

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/lichdotdev/lich/internal/sandbox"
)

// confinedView is what the sandbox hid from a session when it was started, by
// identity: the session can rename the folders above it later.
type confinedView struct {
	hidden []os.FileInfo
	// holdsHidden is whether its checkout is, or holds, one of those.
	holdsHidden bool
}

// newConfinedView reads the view of a session about to start in checkout, nil
// for one that could not be read.
func newConfinedView(checkout os.FileInfo) (*confinedView, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return &confinedView{
		hidden:      sandbox.HiddenIn(home),
		holdsHidden: checkout == nil || sandbox.HoldsHidden(home, checkout),
	}, nil
}

// errOtherCheckout is a checkout no live session was started in: gone, or its
// path came to name another directory.
var errOtherCheckout = errors.New("no session was started in the folder this path names now")

// ConfinedView opens the checkout at dir for a reader outside the sandbox, as
// the confined sessions running now see it, and ok is false when none is. It
// answers for any reader and not only for a confined one: the pages of a
// checkout are served on a loopback port, which the sandbox does not close.
func (s *Service) ConfinedView(dir string) (view *sandbox.View, ok bool, err error) {
	var hidden, born []os.FileInfo
	s.spawns.Range(func(_, v any) bool {
		started, _ := v.(spawn)
		if started.confined != nil {
			ok = true
			hidden = append(hidden, started.confined.hidden...)
		}
		if started.checkout != nil && filepath.Clean(started.cwd) == filepath.Clean(dir) {
			born = append(born, started.checkout)
		}
		return true
	})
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

// HoldsHidden is whether session id is confined in a checkout that held, when
// it started, a directory the sandbox hides from it.
func (s *Service) HoldsHidden(id string) bool {
	started := s.spawnOf(id)
	return started.confined != nil && started.confined.holdsHidden
}
