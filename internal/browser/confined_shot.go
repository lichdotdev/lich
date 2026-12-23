package browser

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/lichdotdev/lich/internal/relpath"
)

// SetShotDirs sets the folders a confined session's screenshot may be saved in,
// its checkout first, which a relative path starts from. Startup wiring; unset,
// a confined session saves only where lich picks.
func (s *Service) SetShotDirs(dirs func(owner string) []string) { s.shotDirs = dirs }

func shotOutside(dest string) error {
	return fmt.Errorf(
		"a confined session may only save a screenshot in its checkout or its artifact folder "+
			"(LICH_ARTIFACT_DIR), and %q is in neither: name a path in one of them, or leave the "+
			"path out", dest,
	)
}

// confinedShot is Screenshot for a session in the sandbox, which this process
// is not in. The page is captured to lich's own file and copied to dest through
// an os.Root, which follows no link out of the folder even when the session
// swaps one in meanwhile. Nothing outside changes the answer.
func (s *Service) confinedShot(id, dest string, shoot func(id, dest string) (string, error)) (string, error) {
	dir, rel, ok := s.placeShot(id, dest)
	if !ok {
		return "", shotOutside(dest)
	}
	own, err := shoot(id, "")
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(own)
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", fmt.Errorf("open %s: %w", dir, err)
	}
	defer func() { _ = root.Close() }()
	err = root.WriteFile(rel, data, 0o600)
	switch {
	case err == nil:
		return filepath.Join(dir, rel), nil
	case errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("no such folder to save a screenshot in: %s", filepath.Dir(dest))
	case errors.Is(err, fs.ErrPermission):
		return "", fmt.Errorf("save the screenshot: %w", err)
	}
	return "", shotOutside(dest)
}

// placeShot is the folder of id's that dest is in and dest relative to it, by
// the spelling alone, from the folder's own path or the one its links resolve to.
func (s *Service) placeShot(id, dest string) (dir, rel string, ok bool) {
	if s.shotDirs == nil {
		return "", "", false
	}
	for _, dir := range s.shotDirs(id) {
		full := dest
		if !filepath.IsAbs(dest) {
			full = filepath.Join(dir, dest)
		}
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil {
			continue
		}
		for _, base := range []string{dir, resolved} {
			if rel, err := filepath.Rel(base, full); err == nil && !relpath.Escapes(rel) {
				return dir, rel, true
			}
		}
		if !filepath.IsAbs(dest) {
			break
		}
	}
	return "", "", false
}
